package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"clutchbase/internal/protocol"
)

func TestDueRestart(t *testing.T) {
	now := time.Date(2026, 12, 7, 2, 30, 0, 0, time.UTC)
	if got := dueRestart(120, now); !got.Equal(time.Date(2026, 12, 7, 2, 0, 0, 0, time.UTC)) {
		t.Fatalf("earlier today: %v", got)
	}
	if got := dueRestart(180, now); !got.Equal(time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("later today: %v", got)
	}
}

func TestScheduledRestartWaitsForAnEmptyServer(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	if _, err := a.DB.Exec(ctx, `INSERT INTO machines(id,name,address,token_hash,driver,last_seen,supports_restart) VALUES('machine','Machine','127.0.0.1',$1,'managed',now(),true)`, digest("machine-secret")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash,machine_id,map,desired_state,observed_state,driver,last_seen) VALUES('server','Server','127.0.0.1',27015,'','machine','de_mirage','running','running','managed',now())`); err != nil {
		t.Fatal(err)
	}
	heartbeat := func(players int) string {
		t.Helper()
		body, _ := json.Marshal(protocol.MachineReport{Driver: "managed", SupportsRestart: true, Servers: []protocol.ServerReport{{ID: "server", Report: protocol.Report{Driver: "managed", State: "running", Players: &players}}}})
		req := httptest.NewRequest("POST", "/api/machine-agent/machine/heartbeat", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer machine-secret")
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		var desired protocol.MachineDesired
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &desired) != nil || len(desired.Servers) != 1 {
			t.Fatalf("heartbeat: %d %s", w.Code, w.Body.String())
		}
		return desired.Servers[0].State
	}
	schedule := func(body string) int {
		t.Helper()
		var rev int64
		if err := a.DB.QueryRow(ctx, `SELECT revision FROM hosts WHERE id='server'`).Scan(&rev); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("PUT", "/api/hosts/server/restart-schedule", strings.NewReader(fmt.Sprintf(body, rev)))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code
	}
	heartbeat(0)
	if code := schedule(`{"revision":%d,"minute":1440}`); code != 400 {
		t.Fatalf("invalid minute: %d", code)
	}
	now := time.Now().UTC()
	minute := (now.Hour()*60 + now.Minute() + 1439) % 1440 // the minute that just passed
	if code := schedule(fmt.Sprintf(`{"revision":%%d,"minute":%d}`, minute)); code != 204 {
		t.Fatalf("schedule: %d", code)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE hosts SET empty_since=now()-interval '6 minutes' WHERE id='server'`); err != nil {
		t.Fatal(err)
	}
	if state := heartbeat(0); state != "running" {
		t.Fatal("a newly set time fired for a slot that had already passed")
	}
	// The slot is due and was not used yet.
	if _, err := a.DB.Exec(ctx, `UPDATE hosts SET scheduled_restart_at=now()-interval '1 day' WHERE id='server'`); err != nil {
		t.Fatal(err)
	}
	if state := heartbeat(1); state != "running" {
		t.Fatal("restarted with a player on the server")
	}
	if state := heartbeat(0); state != "running" {
		t.Fatal("restarted before the server was empty for long enough")
	}
	if _, err := a.DB.Exec(ctx, `UPDATE hosts SET empty_since=now()-interval '6 minutes' WHERE id='server'`); err != nil {
		t.Fatal(err)
	}
	if state := heartbeat(0); state != "stopped" {
		t.Fatal("scheduled restart did not start")
	}
	var phase string
	if err := a.DB.QueryRow(ctx, `SELECT phase FROM server_restarts WHERE host_id='server'`).Scan(&phase); err != nil || phase != "stopping" {
		t.Fatalf("restart request: %s %v", phase, err)
	}
	if code := schedule(`{"revision":%d,"minute":null}`); code != 204 {
		t.Fatalf("clear: %d", code)
	}
}
