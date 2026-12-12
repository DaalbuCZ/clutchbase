package manager

import (
	"os"
	"path/filepath"
	"testing"

	"clutchbase/agent/internal/access"
	"clutchbase/internal/protocol"
)

func TestSkinsAreWrittenForThePluginAndRemovedWhenOff(t *testing.T) {
	m, err := New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	dir := m.accessDir("server")
	path := filepath.Join(dir, "skins.json")
	set := &protocol.SkinSet{Players: []protocol.PlayerSkins{{SteamID: "76561198154367261", CT: []protocol.SkinPaint{{DefIndex: 9, Paint: 838, Seed: 412, Wear: 0}}}}}
	// Without installed game files there is nowhere to write yet.
	if err := m.SyncSkins("server", set); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("wrote skins before the game was installed")
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := m.SyncSkins("server", set); err != nil {
		t.Fatal(err)
	}
	written, err := readSkinsFile(path)
	if err != nil || written.Hash != set.Hash() || len(written.Players) != 1 || written.Players[0].CT[0].Paint != 838 {
		t.Fatalf("written: %+v %v", written, err)
	}
	// A new drop rewrites the file under the same loadout hash.
	set.Drops = []protocol.SkinDrop{{ID: 1, At: 1765530000, SteamID: "76561198154367261", Name: "AWP | Dragon Lore", Rarity: "covert"}}
	if err := m.SyncSkins("server", set); err != nil {
		t.Fatal(err)
	}
	if written, err = readSkinsFile(path); err != nil || written.Hash != set.Hash() || len(written.Drops) != 1 || written.Drops[0].Name != "AWP | Dragon Lore" {
		t.Fatalf("written: %+v %v", written, err)
	}
	set.Drops = nil
	if m.SyncSkins("server", &protocol.SkinSet{Players: []protocol.PlayerSkins{{SteamID: "bad"}}}) == nil {
		t.Fatal("accepted an invalid skin set")
	}
	if err := access.Write(filepath.Join(dir, "skins-status.json"), map[string]string{"hash": set.Hash(), "error": "blocked\nby guidelines"}); err != nil {
		t.Fatal(err)
	}
	if hash, text := m.SkinsStatus("server"); hash != set.Hash() || text != "blocked by guidelines" {
		t.Fatalf("status: %q %q", hash, text)
	}
	if err := access.Write(filepath.Join(dir, "skins-status.json"), map[string]string{"hash": "../../etc"}); err != nil {
		t.Fatal(err)
	}
	if hash, _ := m.SkinsStatus("server"); hash != "" {
		t.Fatal("accepted an invalid status hash")
	}
	if err := m.SyncSkins("server", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("skins file kept after turning skins off")
	}
	if err := m.SyncSkins("../bad", set); err == nil {
		t.Fatal("accepted an invalid instance")
	}
}
