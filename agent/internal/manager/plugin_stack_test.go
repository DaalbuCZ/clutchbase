package manager

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

type archiveFile struct {
	name, body string
	mode       int64
	link       bool
}

func tarGz(t *testing.T, files []archiveFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Mode: f.mode, Size: int64(len(f.body)), Typeflag: tar.TypeReg}
		if f.link {
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, "/etc/passwd", 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if !f.link {
			tw.Write([]byte(f.body))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func zipFile(t *testing.T, files []archiveFile) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.Create(f.name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(f.body))
	}
	zw.Close()
	return buf.Bytes()
}

func sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func TestPluginStackInstallsPinnedArchivesOnce(t *testing.T) {
	ctx := context.Background()
	m := fixture(t)
	in := create(t, m, "friends", 27015)
	if err := m.Install(ctx, in.Name, false); err != nil {
		t.Fatal(err)
	}
	dir, _ := m.Dir(in.Name)
	csgo := filepath.Join(dir, "server", "game", "csgo")
	if err := os.MkdirAll(filepath.Join(csgo, "cfg", "MatchZy"), 0o700); err != nil {
		t.Fatal(err)
	}
	// The instance's gameinfo.gi is a hardlink to a shared copy that must not change.
	shared := filepath.Join(t.TempDir(), "gameinfo.gi")
	gameinfo := "\tSearchPaths\n\t{\n\t\tGame_LowViolence\tcsgo_lv\n\t\tGame\tcsgo\n\t}\n"
	if err := os.WriteFile(shared, []byte(gameinfo), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(csgo, "gameinfo.gi"))
	if err := os.Link(shared, filepath.Join(csgo, "gameinfo.gi")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(csgo, "cfg", "MatchZy", "config.cfg"), []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(m.accessDir(in.Name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(m.accessDir(in.Name), "skins.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	archives := map[string][]byte{
		"/mm.tar.gz": tarGz(t, []archiveFile{{name: "addons/metamod/bin/linuxsteamrt64/libserver.so", body: "mm", mode: 0o755}, {name: "addons/metamod/bin/linuxsteamrt64/metamod.2.cs2.so", body: "mm", mode: 0o4755}}),
		"/css.zip": zipFile(t, []archiveFile{{name: "addons/metamod/counterstrikesharp.vdf", body: "vdf"}, {name: "addons/counterstrikesharp/bin/linuxsteamrt64/counterstrikesharp.so", body: "css"},
			{name: "addons/counterstrikesharp/configs/core.example.json", body: "{\n    \"FollowCS2ServerGuidelines\": true,\n    \"ServerLanguage\": \"en\"\n}"}}),
		"/mz.zip":    zipFile(t, []archiveFile{{name: "addons/counterstrikesharp/plugins/MatchZy/MatchZy.dll", body: "mz"}, {name: "cfg/MatchZy/config.cfg", body: "theirs"}}),
		"/evil.zip":  zipFile(t, []archiveFile{{name: "../../outside", body: "x"}}),
		"/link.tgz":  tarGz(t, []archiveFile{{name: "addons/link", link: true}}),
		"/wrong.zip": zipFile(t, []archiveFile{{name: "addons/counterstrikesharp/plugins/MatchZy/MatchZy.dll", body: "tampered"}}),
	}
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		data, ok := archives[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	stack := func(path, hash string, markers ...string) pluginArchive {
		return pluginArchive{Name: path, URL: server.URL + path, SHA256: hash, Markers: markers}
	}
	matchzy := "addons/counterstrikesharp/plugins/MatchZy/MatchZy.dll"

	for _, bad := range []pluginArchive{
		stack("/wrong.zip", sum(archives["/mz.zip"]), matchzy),
		stack("/evil.zip", sum(archives["/evil.zip"]), matchzy),
		stack("/link.tgz", sum(archives["/link.tgz"]), matchzy),
		stack("/missing.zip", sum(nil), matchzy),
	} {
		m.pluginStack = []pluginArchive{bad}
		if err := m.installPluginStack(ctx, in.Name); err == nil {
			t.Fatalf("installed %s", bad.Name)
		} else if strings.Contains(err.Error(), dir) {
			t.Fatalf("error reveals a host path: %v", err)
		}
	}
	if _, err := os.Stat(filepath.Join(csgo, matchzy)); err == nil {
		t.Fatal("a rejected archive left files behind")
	}
	if _, err := os.Lstat(filepath.Join(csgo, "addons", "link")); err == nil {
		t.Fatal("extracted a link")
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, ".plugin-download-*")); len(leftovers) != 0 {
		t.Fatal("kept a rejected download")
	}

	m.pluginStack = []pluginArchive{
		stack("/mm.tar.gz", sum(archives["/mm.tar.gz"]), "addons/metamod/bin/linuxsteamrt64/libserver.so", "addons/metamod/bin/linuxsteamrt64/metamod.2.cs2.so"),
		stack("/css.zip", sum(archives["/css.zip"]), "addons/metamod/counterstrikesharp.vdf", "addons/counterstrikesharp/bin/linuxsteamrt64/counterstrikesharp.so"),
		stack("/mz.zip", sum(archives["/mz.zip"]), matchzy),
	}
	hits.Store(0)
	if err := m.installPluginStack(ctx, in.Name); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 3 || m.checkMatchZy(in.Name, false) != nil {
		t.Fatalf("stack not installed after %d downloads: %v", hits.Load(), m.checkMatchZy(in.Name, false))
	}
	if info, err := os.Stat(filepath.Join(csgo, "addons/metamod/bin/linuxsteamrt64/metamod.2.cs2.so")); err != nil || info.Mode().Perm() != 0o755 || info.Mode()&os.ModeSetuid != 0 {
		t.Fatalf("library mode: %v %v", info.Mode(), err)
	}
	if data, _ := os.ReadFile(filepath.Join(csgo, "cfg", "MatchZy", "config.cfg")); string(data) != "mine" {
		t.Fatal("replaced an existing MatchZy config")
	}
	if data, _ := os.ReadFile(shared); string(data) != gameinfo {
		t.Fatal("modified the shared gameinfo.gi")
	}
	if data, _ := os.ReadFile(filepath.Join(csgo, "gameinfo.gi")); !hasMetamod(data) || !strings.Contains(string(data), "csgo/addons/metamod\n\t\tGame\tcsgo\n") {
		t.Fatalf("gameinfo.gi: %q", data)
	}
	core, err := os.ReadFile(filepath.Join(csgo, "addons/counterstrikesharp/configs/core.json"))
	if err != nil || !strings.Contains(string(core), `"FollowCS2ServerGuidelines": false`) || !strings.Contains(string(core), `"ServerLanguage": "en"`) {
		t.Fatalf("core.json: %s %v", core, err)
	}

	// Complete stacks download nothing; a CS2 update that drops the Metamod
	// path is repaired, and an administrator's core.json is kept.
	if err := os.WriteFile(filepath.Join(csgo, "addons/counterstrikesharp/configs/core.json"), []byte("custom"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(csgo, "gameinfo.gi"), []byte(gameinfo), 0o600); err != nil {
		t.Fatal(err)
	}
	hits.Store(0)
	if err := m.installPluginStack(ctx, in.Name); err != nil || hits.Load() != 0 {
		t.Fatalf("second install: %d downloads, %v", hits.Load(), err)
	}
	if data, _ := os.ReadFile(filepath.Join(csgo, "gameinfo.gi")); !hasMetamod(data) {
		t.Fatal("gameinfo.gi not repaired")
	}
	if data, _ := os.ReadFile(filepath.Join(csgo, "addons/counterstrikesharp/configs/core.json")); string(data) != "custom" {
		t.Fatal("replaced an existing core.json")
	}
}

func TestPinnedPluginStackMatchesAccessDoc(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "ACCESS.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, archive := range PluginStack {
		if !bytes.Contains(doc, []byte(archive.URL)) || !bytes.Contains(doc, []byte(archive.SHA256)) {
			t.Fatalf("%s is not pinned in docs/ACCESS.md", archive.Name)
		}
	}
}

// SteamCMD replaces gameinfo.gi on an update; a server that loaded Metamod keeps it.
func TestGameUpdateKeepsTheMetamodSearchPath(t *testing.T) {
	ctx := context.Background()
	m := fixture(t)
	t.Setenv("CB_TEST_GAMEINFO", "1")
	in := create(t, m, "friends", 27015)
	if err := m.Install(ctx, in.Name, false); err != nil {
		t.Fatal(err)
	}
	dir, _ := m.Dir(in.Name)
	gameinfo := filepath.Join(dir, "server", "game", "csgo", "gameinfo.gi")
	if data, _ := os.ReadFile(gameinfo); hasMetamod(data) {
		t.Fatal("added Metamod to a server without it")
	}
	if err := repairGameinfo(filepath.Dir(gameinfo)); err != nil {
		t.Fatal(err)
	}
	if err := m.Install(ctx, in.Name, true); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(gameinfo); !hasMetamod(data) {
		t.Fatalf("update dropped Metamod: %q", data)
	}
}
