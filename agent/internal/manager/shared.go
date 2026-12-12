package manager

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

// With a shared install, SteamCMD downloads CS2 once per machine root and each
// instance's server directory is rebuilt from hardlinks to that copy. Hardlinks,
// not symlinks: CS2 resolves its own executable path to find game/csgo, so a
// symlinked binary would load the shared, unconfigured game directory.

// privatePaths are copied into an instance instead of linked: they hold
// per-server config, plugins, logs and Workshop downloads. A private file is
// replaced on relink only while it still matches the shipped copy it came from
// (recorded in shippedManifest), so Valve's updates reach unedited files and
// local edits are never overwritten.
var privatePaths = []string{
	"game/csgo/cfg",
	"game/csgo/addons",
	"game/csgo/logs",
	"game/csgo/maps/workshop",
	"game/bin/linuxsteamrt64/steamapps",
	"steamapps/workshop",
}

// gameinfoPath is rebuilt from the shared copy on every link so CS2 updates
// apply, keeping an instance's Metamod search path when it had one.
const gameinfoPath = "game/csgo/gameinfo.gi"

// shippedManifest maps each private file's relative path to the hash of the
// shared copy it was last taken from.
const shippedManifest = "shared-private.json"

// linkedManifest lists the files last linked from the shared copy, so a relink
// can remove the ones a CS2 update deleted. Nothing else is ever removed.
const linkedManifest = "shared-linked.json"

func readLinked(dir string) []string {
	var linked []string
	if data, err := os.ReadFile(filepath.Join(dir, linkedManifest)); err == nil {
		_ = json.Unmarshal(data, &linked)
	}
	return linked
}

// pruneLinked removes previously linked files that the shared copy no longer has.
func pruneLinked(serverDir string, previous []string, current map[string]bool) error {
	for _, rel := range previous {
		if current[rel] || isPrivate(rel) || rel == gameinfoPath || !filepath.IsLocal(filepath.FromSlash(rel)) {
			continue
		}
		path := filepath.Join(serverDir, filepath.FromSlash(rel))
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}

func fileHash(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func readShipped(dir string) map[string]string {
	shipped := map[string]string{}
	if data, err := os.ReadFile(filepath.Join(dir, shippedManifest)); err == nil {
		_ = json.Unmarshal(data, &shipped)
	}
	return shipped
}

// syncPrivate copies a shipped private file when the instance lacks it or still
// holds the previously shipped version, and records what it now matches.
func syncPrivate(src, dest, rel string, before, after map[string]string) error {
	sum, err := fileHash(src)
	if err != nil {
		return err
	}
	current, err := fileHash(dest)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	case current == sum:
		after[rel] = sum
		return nil
	case before[rel] == "" || current != before[rel]:
		// Edited locally, or present before tracking began: leave it alone.
		if before[rel] != "" {
			after[rel] = before[rel]
		}
		return nil
	}
	if err := copyFile(src, dest); err != nil {
		return err
	}
	after[rel] = sum
	return nil
}

func (m *Manager) sharedDir() string { return filepath.Join(m.Root, "shared", "cs2") }

func isPrivate(rel string) bool {
	rel = filepath.ToSlash(rel)
	for _, prefix := range privatePaths {
		if rel == prefix || strings.HasPrefix(rel, prefix+"/") {
			return true
		}
	}
	return false
}

// runSteamCMD installs or updates app 730 into dir, serialized per machine root.
func (m *Manager) runSteamCMD(ctx context.Context, dir string, validate bool, log io.Writer) error {
	if _, err := exec.LookPath(m.SteamCMD); err != nil {
		return errors.New("SteamCMD not found; install it on the host or set --steamcmd")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	args := []string{"+force_install_dir", dir, "+login", "anonymous", "+app_update", "730"}
	if validate {
		args = append(args, "validate")
	}
	args = append(args, "+quit")
	job, cancel := context.WithTimeout(ctx, 4*time.Hour)
	defer cancel()
	// SteamCMD also updates its own runtime; serialize its processes within a root.
	unlockSteam, err := waitLock(job, filepath.Join(m.Root, "steamcmd.lock"))
	if err != nil {
		return err
	}
	defer unlockSteam()
	cmd := exec.CommandContext(job, m.SteamCMD, args...)
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 5 * time.Second
	if err = cmd.Run(); err != nil {
		if job.Err() != nil {
			return job.Err()
		}
		return errors.New("SteamCMD failed; inspect the instance install.log")
	}
	if !gameFilesPresent(dir) {
		return errors.New("SteamCMD did not produce the CS2 launcher and server binary; inspect install.log")
	}
	return nil
}

// installShared makes sure the machine-wide copy exists, and updates it when
// asked. Updating rewrites files every instance links to, so every instance on
// this root must be stopped first.
func (m *Manager) installShared(ctx context.Context, update bool, log io.Writer) error {
	shared := m.sharedDir()
	if err := os.MkdirAll(filepath.Dir(shared), 0700); err != nil {
		return err
	}
	unlock, err := waitLock(ctx, filepath.Join(filepath.Dir(shared), "shared.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	marker := filepath.Join(filepath.Dir(shared), "installed")
	if _, err := os.Stat(marker); err == nil && !update && gameFilesPresent(shared) {
		return nil
	}
	if update {
		if err := m.requireAllStopped(ctx); err != nil {
			return err
		}
	}
	if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := m.runSteamCMD(ctx, shared, !update, log); err != nil {
		return err
	}
	return atomicWrite(marker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"))
}

func (m *Manager) requireAllStopped(ctx context.Context) error {
	entries, err := os.ReadDir(filepath.Join(m.Root, "instances"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		state, err := serviceState(ctx, unit(entry.Name()))
		if err != nil {
			return err
		}
		if state != "stopped" && state != "error" {
			return errors.New("stop every server on this machine before updating the shared CS2 install")
		}
	}
	return nil
}

// sharedVersion identifies the shared copy an instance was linked from.
func (m *Manager) sharedVersion() string {
	data, err := os.ReadFile(filepath.Join(m.sharedDir(), "steamapps", "appmanifest_730.acf"))
	if err != nil {
		data = nil
	}
	launcher, _ := os.Stat(filepath.Join(m.sharedDir(), "game", "bin", "linuxsteamrt64", "cs2"))
	if launcher != nil {
		data = append(data, []byte(launcher.ModTime().UTC().String())...)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// relinkIfChanged relinks a stopped instance when the shared copy changed since its last link.
func (m *Manager) relinkIfChanged(name string) error {
	dir, _ := m.Dir(name)
	current, _ := os.ReadFile(filepath.Join(dir, "shared-version"))
	if string(current) == m.sharedVersion() {
		return nil
	}
	return m.linkShared(name)
}

// linkShared rebuilds an instance's server directory from the shared copy.
func (m *Manager) linkShared(name string) error {
	dir, _ := m.Dir(name)
	shared, serverDir := m.sharedDir(), filepath.Join(dir, "server")
	if !gameFilesPresent(shared) {
		return errors.New("the shared CS2 install is missing; reinstall the server")
	}
	before, after := readShipped(dir), map[string]string{}
	linked := map[string]bool{}
	err := filepath.WalkDir(shared, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(shared, path)
		if err != nil || rel == "." {
			return err
		}
		dest := filepath.Join(serverDir, rel)
		switch {
		case entry.IsDir():
			return os.MkdirAll(dest, 0700)
		case entry.Type()&fs.ModeSymlink != 0:
			if _, err := os.Lstat(dest); err == nil {
				return nil
			}
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(target, dest)
		case !entry.Type().IsRegular() || filepath.ToSlash(rel) == gameinfoPath:
			return nil
		case isPrivate(rel):
			return syncPrivate(path, dest, filepath.ToSlash(rel), before, after)
		}
		linked[filepath.ToSlash(rel)] = true
		return linkFile(path, dest)
	})
	if err != nil {
		return err
	}
	if err = m.mergeGameinfo(shared, serverDir); err != nil {
		return err
	}
	manifest, err := json.Marshal(after)
	if err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(dir, shippedManifest), manifest); err != nil {
		return err
	}
	if err = pruneLinked(serverDir, readLinked(dir), linked); err != nil {
		return err
	}
	paths := make([]string, 0, len(linked))
	for rel := range linked {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	if manifest, err = json.Marshal(paths); err != nil {
		return err
	}
	if err = atomicWrite(filepath.Join(dir, linkedManifest), manifest); err != nil {
		return err
	}
	if !gameFilesPresent(serverDir) {
		return errors.New("linking the shared CS2 install did not produce a launcher")
	}
	return atomicWrite(filepath.Join(dir, "shared-version"), []byte(m.sharedVersion()))
}

// linkFile replaces dest with a hardlink to src, copying when the filesystem cannot link.
func linkFile(src, dest string) error {
	if info, err := os.Lstat(dest); err == nil {
		srcInfo, statErr := os.Stat(src)
		if statErr == nil && os.SameFile(info, srcInfo) {
			return nil
		}
		if info.IsDir() {
			return errors.New("a directory blocks a shared CS2 file: " + dest)
		}
		if err := os.Remove(dest); err != nil {
			return err
		}
	}
	err := os.Link(src, dest)
	if errors.Is(err, syscall.EXDEV) || errors.Is(err, syscall.EPERM) {
		return copyFile(src, dest)
	}
	return err
}

func copyFile(src, dest string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dest + ".clutchbase-tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm()&0755|0600)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err = out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}

// mergeGameinfo writes the shared gameinfo.gi into the instance as its own
// file, re-adding the Metamod search path when the instance had it.
func (m *Manager) mergeGameinfo(shared, serverDir string) error {
	base, err := os.ReadFile(filepath.Join(shared, filepath.FromSlash(gameinfoPath)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	dest := filepath.Join(serverDir, filepath.FromSlash(gameinfoPath))
	old, err := os.ReadFile(dest)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	merged := base
	if hasMetamod(old) && !hasMetamod(base) {
		merged = addMetamod(base)
	}
	// Write a fresh inode so an earlier hardlink to the shared file is never modified.
	tmp := dest + ".clutchbase-tmp"
	if err := os.WriteFile(tmp, merged, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func hasMetamod(data []byte) bool {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "Game" && fields[1] == "csgo/addons/metamod" {
			return true
		}
	}
	return false
}

// addMetamod inserts the Metamod search path before the first "Game csgo" entry.
func addMetamod(data []byte) []byte {
	lines := bytes.Split(data, []byte("\n"))
	for i, line := range lines {
		fields := strings.Fields(string(line))
		if len(fields) >= 2 && fields[0] == "Game" && fields[1] == "csgo" {
			indent := line[:len(line)-len(bytes.TrimLeft(line, " \t"))]
			entry := append(append([]byte{}, indent...), []byte("Game\tcsgo/addons/metamod")...)
			out := append([][]byte{}, lines[:i]...)
			out = append(out, entry)
			out = append(out, lines[i:]...)
			return bytes.Join(out, []byte("\n"))
		}
	}
	return data
}

// linkedShared reports whether an instance was built from the shared copy.
func (m *Manager) linkedShared(name string) bool {
	dir, _ := m.Dir(name)
	_, err := os.Stat(filepath.Join(dir, "shared-version"))
	return err == nil
}

// requireNoPrivateInstall refuses to mix an existing per-instance download
// into the shared layout; linking over it would silently discard local edits.
func (m *Manager) requireNoPrivateInstall(name string) error {
	dir, _ := m.Dir(name)
	if m.linkedShared(name) || !gameFilesPresent(filepath.Join(dir, "server")) {
		return nil
	}
	return errors.New("this server has its own CS2 download; remove and recreate it to use the shared install")
}
