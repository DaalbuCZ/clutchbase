package manager

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"clutchbase/agent/internal/access"
	"clutchbase/internal/protocol"
)

// skinsFile is what the ClutchbaseAccess plugin reads; Hash identifies the set.
// Drops are recent drops it announces in chat.
type skinsFile struct {
	Hash    string                 `json:"hash"`
	Players []protocol.PlayerSkins `json:"players"`
	Drops   []protocol.SkinDrop    `json:"drops,omitempty"`
}

const maxSkinsFile = 4 << 20

// SyncSkins writes the server's skin set for the plugin, or removes it when
// skins are off. An instance whose game files are not installed is skipped.
func (m *Manager) SyncSkins(name string, set *protocol.SkinSet) error {
	if _, err := m.Dir(name); err != nil {
		return err
	}
	dir := m.accessDir(name)
	path := filepath.Join(dir, "skins.json")
	if set == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if !set.Valid() {
		return errors.New("backend returned invalid skins")
	}
	if info, err := os.Stat(filepath.Dir(dir)); err != nil || !info.IsDir() {
		return nil
	}
	want := skinsFile{Hash: set.Hash(), Players: set.Players, Drops: set.Drops}
	if want.Players == nil {
		want.Players = []protocol.PlayerSkins{}
	}
	if current, err := readSkinsFile(path); err == nil && current.Hash == want.Hash && slices.Equal(current.Drops, want.Drops) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return access.Write(path, want)
}

func readSkinsFile(path string) (skinsFile, error) {
	var file skinsFile
	f, err := os.Open(path)
	if err != nil {
		return file, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxSkinsFile+1))
	if err != nil || len(data) > maxSkinsFile {
		return file, errors.New("skins file unreadable")
	}
	return file, json.Unmarshal(data, &file)
}

// SkinsStatus is the hash of the skin set the plugin loaded and its last error.
func (m *Manager) SkinsStatus(name string) (string, string) {
	if _, err := m.Dir(name); err != nil {
		return "", ""
	}
	var status struct {
		Hash  string `json:"hash"`
		Error string `json:"error"`
	}
	if access.Read(filepath.Join(m.accessDir(name), "skins-status.json"), &status) != nil || (status.Hash != "" && !protocol.ValidSkinsHash(status.Hash)) {
		return "", ""
	}
	text := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, status.Error)
	for len(text) > 200 || !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text[:min(len(text), 200)], "")
	}
	return status.Hash, text
}
