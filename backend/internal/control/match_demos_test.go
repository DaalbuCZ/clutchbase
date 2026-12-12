package control

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMatchDemosUploadOnceAndFollowHistoryVisibility(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	const setup, room = "ABCDEFGHIJKLMNOPQRSTUVWX23", "DEMOROOMABCDEFGHIJKLMNOPQ"
	const player, stranger = "76561198154367261", "76561198154367262"
	for _, q := range []string{
		`INSERT INTO machines(id,name,address,token_hash) VALUES('machine','Machine','127.0.0.1','` + digest("machine-secret") + `'),('other','Other','127.0.0.2','` + digest("other-secret") + `')`,
		`INSERT INTO hosts(id,name,address,port,token_hash,machine_id,whitelist) VALUES('server','Friends','127.0.0.1',27015,'','machine',ARRAY['` + player + `'])`,
		`INSERT INTO players(steam_id) VALUES('` + player + `'),('` + stranger + `')`,
		`INSERT INTO match_rooms(id,host_id,title,map,status,load_status,load_command_id,load_fence_required) VALUES('` + room + `','server','Friday','de_mirage','closed','complete','` + setup + `',true)`,
	} {
		if _, err := a.DB.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	upload := func(machine, secret, name, body string) int {
		t.Helper()
		req := httptest.NewRequest("PUT", "/api/machine-agent/"+machine+"/servers/server/demos/"+setup+"/"+name, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+secret)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code
	}
	const name, demo = "2026-12-11_1_de_mirage_CT_vs_T.dem", "HL2DEMO-bytes"
	if code := upload("machine", "machine-secret", name, demo); code != 503 {
		t.Fatalf("without storage: %d", code)
	}
	a.DemoDir = t.TempDir()
	if code := upload("machine", "machine-secret", name, demo); code != 404 {
		t.Fatalf("before the result was accepted: %d", code)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE match_rooms SET reported_ct=13,reported_t=9,reported_at=now() WHERE id=$1`, room); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		machine, secret, name string
		want                  int
	}{
		{"machine", "wrong", name, 401},
		{"other", "other-secret", name, 404}, // another machine's server
		{"machine", "machine-secret", "notes.txt", 400},
		{"machine", "machine-secret", "..%2Fescape.dem", 400},
	} {
		if code := upload(c.machine, c.secret, c.name, demo); code != c.want {
			t.Fatalf("%s %s: %d want %d", c.machine, c.name, code, c.want)
		}
	}
	if code := upload("machine", "machine-secret", name, demo); code != 204 {
		t.Fatalf("upload: %d", code)
	}
	if code := upload("machine", "machine-secret", name, demo); code != 204 {
		t.Fatalf("repeat upload: %d", code)
	}
	if data, err := os.ReadFile(filepath.Join(a.DemoDir, room, name)); err != nil || string(data) != demo {
		t.Fatalf("stored: %q %v", data, err)
	}
	page, err := a.matchHistory(ctx, player, "")
	if err != nil || len(page.Matches) != 1 || len(page.Matches[0].Demos) != 1 || page.Matches[0].Demos[0] != (MatchDemo{Name: name, Size: int64(len(demo))}) {
		t.Fatalf("history: %+v %v", page.Matches, err)
	}
	download := func(path string, auth func(*http.Request)) (int, string) {
		t.Helper()
		req := httptest.NewRequest("GET", path, nil)
		auth(req)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		body, _ := io.ReadAll(w.Result().Body)
		return w.Code, string(body)
	}
	admin := func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+a.AdminToken) }
	if code, body := download("/api/matches/"+room+"/demos/"+name, admin); code != 200 || body != demo {
		t.Fatalf("admin download: %d %q", code, body)
	}
	session := func(steam, token string) func(*http.Request) {
		if _, err := a.DB.Exec(ctx, `INSERT INTO player_sessions(token_hash,steam_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, digest(token), steam); err != nil {
			t.Fatal(err)
		}
		return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: playerCookie, Value: token}) }
	}
	if code, body := download("/api/player/matches/"+room+"/demos/"+name, session(player, strings.Repeat("p", 52))); code != 200 || body != demo {
		t.Fatalf("player download: %d %q", code, body)
	}
	if code, _ := download("/api/player/matches/"+room+"/demos/"+name, session(stranger, strings.Repeat("q", 52))); code != 404 {
		t.Fatalf("stranger download: %d", code)
	}
}
