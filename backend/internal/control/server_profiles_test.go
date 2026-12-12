package control

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"clutchbase/internal/protocol"
)

func TestServerProfilesAreRevisionChecked(t *testing.T) {
	a := integrationAPI(t)
	ctx := context.Background()
	call := func(method, path, body string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	profiles := func() []protocol.ServerProfile {
		t.Helper()
		state, err := a.workspace(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return state.Profiles
	}
	if got := profiles(); got == nil || len(got) != 0 {
		t.Fatalf("an empty profile list must be [] in the snapshot, got %#v", got)
	}
	code, body := call("POST", "/api/server-profiles", `{"name":" Aim night ","settings":{"gameMode":"deathmatch","maxPlayers":16,"workshopMap":"3070284539"}}`)
	if code != 201 {
		t.Fatalf("create %d %s", code, body)
	}
	var created struct{ Profile protocol.ServerProfile }
	if err := json.Unmarshal([]byte(body), &created); err != nil {
		t.Fatal(err)
	}
	if got := profiles(); len(got) != 1 || got[0].Name != "Aim night" || got[0].Settings.WorkshopMap != "3070284539" || got[0].Revision != 1 {
		t.Fatalf("snapshot does not show the profile: %+v", got)
	}
	if code, _ = call("POST", "/api/server-profiles", `{"name":"aim NIGHT","settings":{"gameMode":"casual","maxPlayers":20}}`); code != 409 {
		t.Fatalf("duplicate name (case-insensitive) returned %d", code)
	}
	for _, bad := range []string{
		`{"name":"","settings":{"gameMode":"casual","maxPlayers":20}}`,
		`{"name":"x","settings":{"gameMode":"zombies","maxPlayers":20}}`,
		`{"name":"x","settings":{"gameMode":"casual","maxPlayers":65}}`,
		`{"name":"x","settings":{"gameMode":"casual","maxPlayers":20,"workshopMap":"1;quit"}}`,
	} {
		if code, _ = call("POST", "/api/server-profiles", bad); code != 400 {
			t.Fatalf("accepted invalid profile %s: %d", bad, code)
		}
	}
	path := "/api/server-profiles/" + created.Profile.ID
	if code, _ = call("PUT", path, `{"name":"Wingman","settings":{"gameMode":"wingman","maxPlayers":4}}`); code != 400 {
		t.Fatalf("update without revision returned %d", code)
	}
	if code, body = call("PUT", path, `{"revision":1,"name":"Wingman","settings":{"gameMode":"wingman","maxPlayers":4}}`); code != 204 {
		t.Fatalf("update %d %s", code, body)
	}
	if got := profiles(); got[0].Revision != 2 || got[0].Settings != (protocol.ServerSettings{GameMode: "wingman", MaxPlayers: 4}) {
		t.Fatalf("update not stored: %+v", got[0])
	}
	if code, _ = call("PUT", path, `{"revision":1,"name":"Stale","settings":{"gameMode":"casual","maxPlayers":20}}`); code != 409 {
		t.Fatalf("stale update returned %d", code)
	}
	if code, _ = call("DELETE", path, `{"revision":1}`); code != 409 {
		t.Fatalf("stale delete returned %d", code)
	}
	if code, _ = call("DELETE", path, `{"revision":2}`); code != 204 {
		t.Fatalf("delete returned %d", code)
	}
	if code, _ = call("DELETE", path, `{"revision":2}`); code != 404 {
		t.Fatalf("deleting a missing profile returned %d", code)
	}
	for i := 0; i < maxServerProfiles; i++ {
		if code, body = call("POST", "/api/server-profiles", fmt.Sprintf(`{"name":"P%d","settings":{"gameMode":"casual","maxPlayers":20}}`, i)); code != 201 {
			t.Fatalf("create %d: %d %s", i, code, body)
		}
	}
	if code, _ = call("POST", "/api/server-profiles", `{"name":"One too many","settings":{"gameMode":"casual","maxPlayers":20}}`); code != 409 {
		t.Fatalf("profile limit not enforced: %d", code)
	}
	req := httptest.NewRequest("POST", "/api/server-profiles", strings.NewReader(`{"name":"x","settings":{"gameMode":"casual","maxPlayers":20}}`))
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatalf("unauthenticated create returned %d", w.Code)
	}
}

func TestCreateServerWithSettingsRequiresAgentSupport(t *testing.T) {
	a := integrationAPI(t)
	ctx := context.Background()
	if _, err := a.DB.Exec(ctx, `INSERT INTO machines(id,name,address,token_hash,last_seen,driver) VALUES('machine','Machine','box.example','x',now(),'managed')`); err != nil {
		t.Fatal(err)
	}
	create := func(body string) (int, string) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/machines/machine/servers", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	wingman := `{"name":"Two","map":"de_nuke","port":0,"settings":{"gameMode":"wingman","maxPlayers":4}}`
	workshop := `{"name":"Aim","map":"de_mirage","port":0,"settings":{"gameMode":"deathmatch","maxPlayers":16,"workshopMap":"3070284539"}}`
	if code, _ := create(wingman); code != 409 {
		t.Fatalf("old agent accepted non-default settings: %d", code)
	}
	if code, body := create(`{"name":"Plain","map":"de_nuke","port":0,"settings":{"gameMode":"competitive","maxPlayers":10}}`); code != 201 {
		t.Fatalf("default settings rejected for an old agent: %d %s", code, body)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE machines SET supports_settings=true`); err != nil {
		t.Fatal(err)
	}
	if code, _ := create(workshop); code != 409 {
		t.Fatalf("agent without Workshop support accepted a Workshop map: %d", code)
	}
	if code, _ := create(`{"name":"Bad","map":"de_nuke","port":0,"settings":{"gameMode":"zombies","maxPlayers":4}}`); code != 400 {
		t.Fatalf("invalid settings accepted: %d", code)
	}
	if code, _ := create(`{"name":"\";;","map":"de_nuke","port":0}`); code != 400 {
		t.Fatalf("a name with no usable in-game hostname was accepted: %d", code)
	}
	if code, body := create(wingman); code != 201 {
		t.Fatalf("create with settings %d %s", code, body)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE machines SET supports_workshop=true`); err != nil {
		t.Fatal(err)
	}
	if code, body := create(workshop); code != 201 {
		t.Fatalf("create with Workshop %d %s", code, body)
	}
	state, err := a.workspace(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]protocol.ServerSettings{}
	for _, h := range state.Hosts {
		got[h.Name] = h.Settings
	}
	if got["Plain"] != protocol.DefaultSettings || got["Two"] != (protocol.ServerSettings{GameMode: "wingman", MaxPlayers: 4}) || got["Aim"].WorkshopMap != "3070284539" {
		t.Fatalf("created servers do not carry their settings: %+v", got)
	}
}

func TestCreateServerCopiesAWhitelistOnTheServer(t *testing.T) {
	a := integrationAPI(t)
	ctx := context.Background()
	if _, err := a.DB.Exec(ctx, `INSERT INTO machines(id,name,address,token_hash,last_seen,driver) VALUES('machine','Machine','box.example','x',now(),'managed')`); err != nil {
		t.Fatal(err)
	}
	const source, open = "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "BCDEFGHIJKLMNOPQRSTUVWXYZA"
	roster := []string{"76561198000000001", "76561198000000002"}
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash,machine_id,map,whitelist) VALUES($1,'Friends','box.example',27015,'','machine','de_mirage',$3),($2,'Open','box.example',27025,'','machine','de_mirage',NULL)`, source, open, roster); err != nil {
		t.Fatal(err)
	}
	create := func(body string) int {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/machines/machine/servers", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code
	}
	if code := create(`{"name":"Copy","map":"de_nuke","port":0,"whitelistFrom":"` + source + `"}`); code != 409 {
		t.Fatalf("agent without whitelist support accepted a copied whitelist: %d", code)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE machines SET supports_whitelist=true`); err != nil {
		t.Fatal(err)
	}
	if code := create(`{"name":"From open","map":"de_nuke","port":0,"whitelistFrom":"` + open + `"}`); code != 409 {
		t.Fatalf("copying from a server without a whitelist returned %d", code)
	}
	if code := create(`{"name":"Missing","map":"de_nuke","port":0,"whitelistFrom":"CDEFGHIJKLMNOPQRSTUVWXYZAB"}`); code != 409 {
		t.Fatalf("copying from a missing server returned %d", code)
	}
	if code := create(`{"name":"Copy","map":"de_nuke","port":0,"whitelistFrom":"` + source + `"}`); code != 201 {
		t.Fatalf("copy returned %d", code)
	}
	var copied []string
	if err := a.DB.QueryRow(ctx, `SELECT whitelist FROM hosts WHERE name='Copy'`).Scan(&copied); err != nil || strings.Join(copied, ",") != strings.Join(roster, ",") {
		t.Fatalf("whitelist not copied: %v %v", copied, err)
	}
}
