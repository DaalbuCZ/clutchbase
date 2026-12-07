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
