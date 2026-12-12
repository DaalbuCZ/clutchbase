package control

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	"clutchbase/internal/protocol"
)

func TestHeartbeatStoresPlayerNames(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	const player = "76561198154367261"
	if _, err := a.DB.Exec(ctx, `INSERT INTO machines(id,name,address,token_hash,driver,last_seen) VALUES('machine','Machine','127.0.0.1',$1,'managed',now())`, digest("machine-secret")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash,machine_id,map,desired_state,observed_state,driver,last_seen,whitelist) VALUES('server','Server','127.0.0.1',27015,'','machine','de_mirage','running','running','managed',now(),ARRAY['76561198154367261'])`); err != nil {
		t.Fatal(err)
	}
	send := func(report protocol.Report) int {
		t.Helper()
		body, err := json.Marshal(protocol.MachineReport{Driver: "managed", Servers: []protocol.ServerReport{{ID: "server", Report: report}}})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", "/api/machine-agent/machine/heartbeat", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer machine-secret")
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code
	}
	names := func() []string {
		t.Helper()
		state, err := a.workspace(ctx)
		if err != nil || len(state.Hosts) != 1 {
			t.Fatalf("workspace: %v", err)
		}
		return state.Hosts[0].PlayerNames
	}
	two, players := 2, []string{"Alpha", "Bravo"}
	if code := send(protocol.Report{Driver: "managed", State: "running", Players: &two, PlayerNames: &players}); code != 200 {
		t.Fatalf("heartbeat: %d", code)
	}
	if got := names(); !slices.Equal(got, players) {
		t.Fatalf("admin names: %q", got)
	}
	state, err := a.workspace(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := projectPlayer(state, player).Servers; len(got) != 1 || !slices.Equal(got[0].PlayerNames, players) {
		t.Fatalf("player names: %+v", got)
	}
	bad := []string{"Alpha\nBravo"}
	if code := send(protocol.Report{Driver: "managed", State: "running", PlayerNames: &bad}); code != 400 {
		t.Fatalf("unclean names accepted: %d", code)
	}
	// An agent that stops reporting names clears them; so does a stopped server.
	if code := send(protocol.Report{Driver: "managed", State: "running"}); code != 200 || names() != nil {
		t.Fatalf("names kept without a report: %d %q", code, names())
	}
	if code := send(protocol.Report{Driver: "managed", State: "stopped", PlayerNames: &players}); code != 200 || names() != nil {
		t.Fatalf("names shown for a stopped server: %d %q", code, names())
	}
}
