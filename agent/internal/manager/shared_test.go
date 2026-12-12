package manager

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sharedSteam installs a fake CS2 tree and counts downloads; CB_TEST_BUILD changes its content.
func sharedSteam(t *testing.T, m *Manager) string {
	t.Helper()
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	script := filepath.Join(dir, "steamcmd")
	body := `#!/bin/sh
echo x >> "` + count + `"
build="${CB_TEST_BUILD:-1}"
mkdir -p "$2/game/bin/linuxsteamrt64" "$2/game/csgo/cfg" "$2/steamapps"
printf '#!/bin/sh\nexit 0\n' > "$2/game/cs2.sh"; chmod +x "$2/game/cs2.sh"
rm -f "$2/game/bin/linuxsteamrt64/cs2"
printf '#!/bin/sh\n# build %s\n' "$build" > "$2/game/bin/linuxsteamrt64/cs2"; chmod +x "$2/game/bin/linuxsteamrt64/cs2"
printf 'shipped %s\n' "$build" > "$2/game/csgo/cfg/gamemode_casual.cfg"
rm -f "$2/game/csgo/pak01_old.vpk"; [ "$build" = 1 ] && printf 'old\n' > "$2/game/csgo/pak01_old.vpk"
printf '"GameInfo"\n{\n\tSearchPaths\n\t{\n\t\tGame_LowViolence\tcsgo_lv // build %s\n\t\tGame\tcsgo\n\t}\n}\n' "$build" > "$2/game/csgo/gameinfo.gi"
printf '"AppState" { "buildid" "%s" }\n' "$build" > "$2/steamapps/appmanifest_730.acf"
`
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	m.SteamCMD = script
	return count
}

func sameInode(t *testing.T, a, b string) bool {
	t.Helper()
	ia, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	ib, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	return os.SameFile(ia, ib)
}

func TestSharedInstallLinksOneDownload(t *testing.T) {
	m := fixture(t)
	m.Shared = true
	count := sharedSteam(t, m)
	ctx := context.Background()
	for i, name := range []string{"alpha", "bravo"} {
		if _, err := m.Create(Instance{Name: name, Port: 27015 + 10*i, Map: "de_mirage", GSLT: strings.Repeat(string(rune('a'+i)), 32)}); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"alpha", "bravo"} {
		if err := m.Install(ctx, name, false); err != nil {
			t.Fatal(name, err)
		}
	}
	if data, _ := os.ReadFile(count); strings.Count(string(data), "x") != 1 {
		t.Fatalf("CS2 must download once per machine, got %q", data)
	}
	alpha, _ := m.Dir("alpha")
	bravo, _ := m.Dir("bravo")
	binary := filepath.Join("server", "game", "bin", "linuxsteamrt64", "cs2")
	if !sameInode(t, filepath.Join(alpha, binary), filepath.Join(bravo, binary)) || !sameInode(t, filepath.Join(alpha, binary), filepath.Join(m.sharedDir(), "game", "bin", "linuxsteamrt64", "cs2")) {
		t.Fatal("game files must be hardlinks to the shared copy")
	}
	casual := filepath.Join("server", "game", "csgo", "cfg", "gamemode_casual.cfg")
	if sameInode(t, filepath.Join(alpha, casual), filepath.Join(bravo, casual)) {
		t.Fatal("config files must be private copies")
	}
	gameinfo := filepath.Join(alpha, "server", "game", "csgo", "gameinfo.gi")
	if sameInode(t, gameinfo, filepath.Join(m.sharedDir(), "game", "csgo", "gameinfo.gi")) {
		t.Fatal("gameinfo.gi must be a private file")
	}
	// The operator installs Metamod into alpha and edits its config.
	data, _ := os.ReadFile(gameinfo)
	if err := os.WriteFile(gameinfo, addMetamod(data), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alpha, casual), []byte("mp_roundtime 2\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(ctx, "bravo", "de_mirage"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CB_TEST_BUILD", "2")
	if err := m.Install(ctx, "alpha", true); err == nil || !strings.Contains(err.Error(), "stop every server") {
		t.Fatalf("shared update must wait for every server to stop: %v", err)
	}
	if err := m.Stop(ctx, "bravo"); err != nil {
		t.Fatal(err)
	}
	if err := m.Install(ctx, "alpha", true); err != nil {
		t.Fatal(err)
	}
	shipped, _ := os.ReadFile(filepath.Join(m.sharedDir(), "game", "bin", "linuxsteamrt64", "cs2"))
	if !strings.Contains(string(shipped), "build 2") || !sameInode(t, filepath.Join(alpha, binary), filepath.Join(m.sharedDir(), "game", "bin", "linuxsteamrt64", "cs2")) {
		t.Fatal("updated instance must link the new build")
	}
	if got, _ := os.ReadFile(filepath.Join(alpha, casual)); string(got) != "mp_roundtime 2\n" {
		t.Fatalf("an update replaced private config: %q", got)
	}
	merged, _ := os.ReadFile(gameinfo)
	if !hasMetamod(merged) || !strings.Contains(string(merged), "build 2") {
		t.Fatalf("gameinfo.gi must take the new build and keep Metamod: %s", merged)
	}
	if strings.Index(string(merged), "csgo/addons/metamod") > strings.Index(string(merged), "Game\tcsgo\n") {
		t.Fatal("Metamod must come before the csgo search path")
	}
	// bravo was stopped during the update and relinks on its next start.
	if sameInode(t, filepath.Join(bravo, binary), filepath.Join(m.sharedDir(), "game", "bin", "linuxsteamrt64", "cs2")) {
		t.Fatal("bravo should still hold the old build until it starts")
	}
	if err := m.Start(ctx, "bravo", "de_mirage"); err != nil {
		t.Fatal(err)
	}
	if !sameInode(t, filepath.Join(bravo, binary), filepath.Join(m.sharedDir(), "game", "bin", "linuxsteamrt64", "cs2")) {
		t.Fatal("start must relink a changed shared install")
	}
	if _, err := os.Stat(filepath.Join(bravo, "server", "game", "csgo", "pak01_old.vpk")); !os.IsNotExist(err) {
		t.Fatalf("a file the update deleted must not stay linked: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bravo, "server", "game", "csgo", "operator_note.txt"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(ctx, "bravo"); err != nil {
		t.Fatal(err)
	}
	if err := m.linkShared("bravo"); err != nil {
		t.Fatal(err)
	}
	if string(mustRead(t, filepath.Join(bravo, "server", "game", "csgo", "operator_note.txt"))) != "keep" {
		t.Fatal("relinking removed a file that never came from the shared copy")
	}
	if got := string(mustRead(t, filepath.Join(bravo, casual))); got != "shipped 2\n" {
		t.Fatalf("an unedited shipped config must follow the update, got %q", got)
	}
	if got := string(mustRead(t, filepath.Join(alpha, casual))); got != "mp_roundtime 2\n" {
		t.Fatalf("relinking replaced an edited config: %q", got)
	}
	if hasMetamod(mustRead(t, filepath.Join(bravo, "server", "game", "csgo", "gameinfo.gi"))) {
		t.Fatal("Metamod must not spread to instances that never had it")
	}
}

func TestSharedInstallRefusesExistingDownload(t *testing.T) {
	m := fixture(t)
	create(t, m, "legacy", 27015)
	ctx := context.Background()
	if err := m.Install(ctx, "legacy", false); err != nil {
		t.Fatal(err)
	}
	m.Shared = true
	sharedSteam(t, m)
	if err := m.Install(ctx, "legacy", true); err == nil || !strings.Contains(err.Error(), "own CS2 download") {
		t.Fatalf("an existing private download must not be replaced: %v", err)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
