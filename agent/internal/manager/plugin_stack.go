package manager

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// pluginArchive is a pinned, hash-checked download of part of the plugin
// stack. It is extracted only while one of its marker files is missing.
type pluginArchive struct {
	Name, URL, SHA256 string
	Markers           []string
}

// PluginStack is Metamod, CounterStrikeSharp with its .NET runtime and MatchZy,
// pinned in docs/ACCESS.md and extracted in this order into game/csgo.
var PluginStack = []pluginArchive{
	{Name: "Metamod 2.0 build 1494", URL: "https://github.com/alliedmodders/metamod-source/releases/download/2.0.0.1494/mmsource-2.0.0-git1494-linux.tar.gz",
		SHA256:  "5f9bd83abd8a3188e048c1c6ff6c4e8fee50ec2e982f6dd277262c3e8c5b7881",
		Markers: []string{"addons/metamod/bin/linuxsteamrt64/libserver.so", "addons/metamod/bin/linuxsteamrt64/metamod.2.cs2.so"}},
	{Name: "CounterStrikeSharp 1.0.381", URL: "https://github.com/roflmuffin/CounterStrikeSharp/releases/download/v1.0.381/counterstrikesharp-with-runtime-linux-1.0.381.zip",
		SHA256:  "3de07c58ebc152dc4121e45c6cd58622566df2146ae6ccf134f6b44aa339782a",
		Markers: []string{"addons/metamod/counterstrikesharp.vdf", "addons/counterstrikesharp/bin/linuxsteamrt64/counterstrikesharp.so"}},
	{Name: "MatchZy 0.9.2", URL: "https://github.com/shobhit-pathak/MatchZy/releases/download/0.9.2/MatchZy-0.9.2.zip",
		SHA256:  "8618294d1cfd1f951eeedc2e0b97b0780435cc62df9f9b0afe6738900ea71d88",
		Markers: []string{"addons/counterstrikesharp/plugins/MatchZy/MatchZy.dll"}},
}

const (
	maxPluginArchive = 256 << 20
	maxPluginFiles   = 4096
	maxPluginBytes   = 512 << 20
)

var pluginClient = &http.Client{Timeout: 15 * time.Minute}

func (m *Manager) plugins() []pluginArchive {
	if m.pluginStack != nil {
		return m.pluginStack
	}
	return PluginStack
}

func pluginPresent(csgo string, markers []string) bool {
	for _, marker := range markers {
		info, err := os.Stat(filepath.Join(csgo, filepath.FromSlash(marker)))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	return true
}

// installPluginStack installs each missing part of the plugin stack, adds the
// Metamod search path to gameinfo.gi and creates CounterStrikeSharp's
// core.json. The caller holds the operation lock of a stopped, installed server.
func (m *Manager) installPluginStack(ctx context.Context, name string) error {
	dir, err := m.Dir(name)
	if err != nil {
		return errors.New("invalid server")
	}
	csgo := filepath.Join(dir, "server", "game", "csgo")
	if info, err := os.Stat(csgo); err != nil || !info.IsDir() {
		return errors.New("install the server before its plugins")
	}
	for _, archive := range m.plugins() {
		if pluginPresent(csgo, archive.Markers) {
			continue
		}
		file, err := downloadPlugin(ctx, dir, archive)
		if err != nil {
			return fmt.Errorf("could not download %s: %w", archive.Name, err)
		}
		err = extractPlugin(file, csgo, strings.HasSuffix(archive.URL, ".zip"))
		os.Remove(file)
		if err != nil {
			return fmt.Errorf("could not install %s: %w", archive.Name, err)
		}
		if !pluginPresent(csgo, archive.Markers) {
			return fmt.Errorf("%s did not install its files", archive.Name)
		}
	}
	if err = repairGameinfo(csgo); err != nil {
		return err
	}
	return m.writeCoreConfig(name, csgo)
}

// downloadPlugin saves an archive beside the instance and checks its hash.
func downloadPlugin(ctx context.Context, dir string, archive pluginArchive) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, archive.URL, nil)
	if err != nil {
		return "", errors.New("invalid download")
	}
	resp, err := pluginClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("the download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the server answered %d", resp.StatusCode)
	}
	f, err := os.CreateTemp(dir, ".plugin-download-*")
	if err != nil {
		return "", errors.New("cannot store the download")
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, maxPluginArchive+1))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	switch {
	case err != nil:
		err = errors.New("the download failed")
	case n > maxPluginArchive:
		err = errors.New("the archive is too large")
	case hex.EncodeToString(hash.Sum(nil)) != archive.SHA256:
		err = errors.New("the archive does not match its pinned SHA-256")
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// keepExisting are configuration files an administrator may have changed.
func keepExisting(name string) bool {
	return strings.HasPrefix(name, "cfg/") || strings.Contains(name, "/configs/") || name == "addons/metamod/metaplugins.ini"
}

// extractPlugin writes regular files and directories inside csgo only. Files
// are replaced through a new inode, so a hardlinked shared file is never
// modified; links and other entry types are refused.
func extractPlugin(file, csgo string, isZip bool) error {
	root, err := os.OpenRoot(csgo)
	if err != nil {
		return errors.New("cannot open the game directory")
	}
	defer root.Close()
	files, written := 0, int64(0)
	write := func(name string, mode fs.FileMode, size int64, open func() (io.ReadCloser, error)) error {
		clean := path.Clean(name)
		if clean == "." && mode.IsDir() {
			return nil
		}
		if !fs.ValidPath(clean) || strings.Contains(clean, "\\") || clean == "." {
			return errors.New("the archive contains an unsafe path")
		}
		if mode.IsDir() {
			return root.MkdirAll(clean, 0o755)
		}
		if !mode.IsRegular() {
			return errors.New("the archive contains a link or special file")
		}
		if files++; files > maxPluginFiles {
			return errors.New("the archive has too many files")
		}
		if keepExisting(clean) {
			if _, err := root.Lstat(clean); err == nil {
				return nil
			}
		}
		if written += max(size, 0); written > maxPluginBytes {
			return errors.New("the archive is too large")
		}
		if parent := path.Dir(clean); parent != "." {
			if err := root.MkdirAll(parent, 0o755); err != nil {
				return errors.New("cannot create a plugin directory")
			}
		}
		src, err := open()
		if err != nil {
			return errors.New("the archive is damaged")
		}
		defer src.Close()
		tmp := clean + ".clutchbase-tmp"
		out, err := root.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return errors.New("cannot write a plugin file")
		}
		n, err := io.Copy(out, io.LimitReader(src, size+1))
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		if err == nil && n != size {
			err = errors.New("size mismatch")
		}
		if err == nil {
			err = root.Chmod(tmp, mode.Perm()&0o755|0o600)
		}
		if err == nil {
			err = root.Rename(tmp, clean)
		}
		if err != nil {
			root.Remove(tmp)
			return errors.New("cannot write a plugin file")
		}
		return nil
	}
	if isZip {
		z, err := zip.OpenReader(file)
		if err != nil {
			return errors.New("the archive is damaged")
		}
		defer z.Close()
		for _, f := range z.File {
			if err := write(f.Name, f.Mode(), int64(f.UncompressedSize64), f.Open); err != nil {
				return err
			}
		}
		return nil
	}
	in, err := os.Open(file)
	if err != nil {
		return errors.New("cannot read the download")
	}
	defer in.Close()
	gz, err := gzip.NewReader(in)
	if err != nil {
		return errors.New("the archive is damaged")
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return errors.New("the archive is damaged")
		}
		if err = write(h.Name, h.FileInfo().Mode(), h.Size, func() (io.ReadCloser, error) { return io.NopCloser(tr), nil }); err != nil {
			return err
		}
	}
}

// repairGameinfo adds the Metamod search path, which CS2 updates remove.
func repairGameinfo(csgo string) error {
	file := filepath.Join(csgo, "gameinfo.gi")
	data, err := os.ReadFile(file)
	if err != nil {
		return errors.New("gameinfo.gi is missing; reinstall the server")
	}
	if hasMetamod(data) {
		return nil
	}
	if data = addMetamod(data); !hasMetamod(data) {
		return errors.New("gameinfo.gi has no csgo search path to load Metamod before")
	}
	return replaceFile(file, data)
}

// replaceFile writes a new inode, leaving any hardlinked original untouched.
func replaceFile(file string, data []byte) error {
	tmp := file + ".clutchbase-tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return errors.New("cannot write " + filepath.Base(file))
	}
	if err := os.Rename(tmp, file); err != nil {
		os.Remove(tmp)
		return errors.New("cannot write " + filepath.Base(file))
	}
	return nil
}

var guidelinesSetting = regexp.MustCompile(`("FollowCS2ServerGuidelines"\s*:\s*)(true|false)`)

// writeCoreConfig creates core.json from CounterStrikeSharp's example. Valve's
// server guidelines are followed unless the server applies player skins.
func (m *Manager) writeCoreConfig(name, csgo string) error {
	configs := filepath.Join(csgo, "addons", "counterstrikesharp", "configs")
	if _, err := os.Lstat(filepath.Join(configs, "core.json")); err == nil {
		return nil
	}
	example, err := os.ReadFile(filepath.Join(configs, "core.example.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil // A stack installed by hand without the example.
	}
	if err != nil || !guidelinesSetting.Match(example) {
		return errors.New("CounterStrikeSharp's core.example.json is unreadable")
	}
	follow := "true"
	if _, err := os.Stat(filepath.Join(m.accessDir(name), "skins.json")); err == nil {
		follow = "false"
	}
	core := guidelinesSetting.ReplaceAll(example, []byte("${1}"+follow))
	if !bytes.Contains(core, []byte(follow)) {
		return errors.New("cannot configure CounterStrikeSharp")
	}
	return replaceFile(filepath.Join(configs, "core.json"), core)
}
