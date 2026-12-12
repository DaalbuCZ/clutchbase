package manager

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"clutchbase/internal/protocol"
)

func TestSyncConfigAppliesOnlyWhileStopped(t *testing.T) {
	m := fixture(t)
	create(t, m, "friends", 27015)
	ctx := context.Background()
	if err := m.Install(ctx, "friends", false); err != nil {
		t.Fatal(err)
	}
	if got := m.Status(ctx, "friends").SettingsHash; got != protocol.DefaultSettings.Hash() {
		t.Fatalf("legacy instance must report default settings, got %s", got)
	}
	wingman := protocol.ServerSettings{GameMode: "wingman", MaxPlayers: 4}
	password := "friday-night"
	stored, err := m.SyncConfig(ctx, "friends", wingman, &password)
	if err != nil || !stored {
		t.Fatalf("stopped instance did not store settings: %v %v", stored, err)
	}
	if got := m.Status(ctx, "friends"); got.SettingsHash != wingman.Hash() || got.JoinPassword != password {
		t.Fatalf("status does not reflect stored settings: %+v", got)
	}
	if err := m.Start(ctx, "friends", "de_nuke"); err != nil {
		t.Fatal(err)
	}
	service, _ := os.ReadFile(filepath.Join(m.UnitDir, unit("friends")))
	if !strings.Contains(string(service), " -maxplayers 4 +game_type 0 +game_mode 2 +exec clutchbase.cfg") {
		t.Fatalf("launch command does not use stored settings: %s", service)
	}
	dir, _ := m.Dir("friends")
	config, _ := os.ReadFile(filepath.Join(dir, "server", "game", "csgo", "cfg", "server.cfg"))
	if !strings.Contains(string(config), `sv_password "friday-night"`) {
		t.Fatalf("server.cfg does not use the new password: %s", config)
	}
	deathmatch := protocol.ServerSettings{GameMode: "deathmatch", MaxPlayers: 16}
	if stored, err := m.SyncConfig(ctx, "friends", deathmatch, nil); err != nil || stored {
		t.Fatalf("running instance must defer changes: %v %v", stored, err)
	}
	if got := m.Status(ctx, "friends").SettingsHash; got != wingman.Hash() {
		t.Fatal("settings changed while the server was running")
	}
	bad := `x"; rcon_password "y`
	if _, err := m.SyncConfig(ctx, "friends", wingman, &bad); err == nil {
		t.Fatal("accepted a password that escapes the cfg value")
	}
}

func TestWorkshopMapReplacesStartupMap(t *testing.T) {
	m := fixture(t)
	create(t, m, "aim", 27015)
	ctx := context.Background()
	if err := m.Install(ctx, "aim", false); err != nil {
		t.Fatal(err)
	}
	settings := protocol.ServerSettings{GameMode: "deathmatch", MaxPlayers: 16, WorkshopMap: "3070284539"}
	if _, err := m.SyncConfig(ctx, "aim", settings, nil); err != nil {
		t.Fatal(err)
	}
	if got := m.Status(ctx, "aim").SettingsHash; got != settings.Hash() {
		t.Fatal("status does not confirm the Workshop settings")
	}
	if err := m.Start(ctx, "aim", "de_mirage"); err != nil {
		t.Fatal(err)
	}
	dir, _ := m.Dir("aim")
	startup, _ := os.ReadFile(filepath.Join(dir, "server", "game", "csgo", "cfg", "clutchbase.cfg"))
	if !strings.Contains(string(startup), "host_workshop_map 3070284539\n") || strings.Contains(string(startup), "\nmap ") {
		t.Fatalf("startup config does not load the Workshop map: %s", startup)
	}
	if _, err := m.SyncConfig(ctx, "aim", protocol.ServerSettings{GameMode: "casual", MaxPlayers: 20, WorkshopMap: "1;quit"}, nil); err == nil {
		t.Fatal("accepted a Workshop ID that could inject a command")
	}
}

func TestHostnameIsWrittenOnStart(t *testing.T) {
	m := fixture(t)
	create(t, m, "friends", 27015)
	ctx := context.Background()
	if err := m.Install(ctx, "friends", false); err != nil {
		t.Fatal(err)
	}
	dir, _ := m.Dir("friends")
	config := func() string {
		data, _ := os.ReadFile(filepath.Join(dir, "server", "game", "csgo", "cfg", "server.cfg"))
		return string(data)
	}
	if err := m.Start(ctx, "friends", "de_nuke"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(config(), "hostname \"friends\"\n") {
		t.Fatalf("an instance without a hostname must keep its local name: %s", config())
	}
	if err := m.SyncHostname("friends", "Friday night crew"); err != nil {
		t.Fatal(err)
	}
	if err := m.SyncHostname("friends", `x"; rcon_password "y`); err == nil {
		t.Fatal("accepted a hostname that escapes the cfg value")
	}
	if err := m.Stop(ctx, "friends"); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx, "friends", "de_nuke"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(config(), "hostname \"Friday night crew\"\n") {
		t.Fatalf("server.cfg does not use the dashboard name: %s", config())
	}
	if got, _ := m.Load("friends"); got.Name != "friends" {
		t.Fatalf("renaming changed the local instance name: %+v", got)
	}
}
