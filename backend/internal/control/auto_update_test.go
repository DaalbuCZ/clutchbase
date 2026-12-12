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

func TestAutomaticUpdateStopsUpdatesAndRestartsAnEmptyServer(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	if _, err := a.DB.Exec(ctx, `INSERT INTO machines(id,name,address,token_hash,driver,last_seen,supports_game_update) VALUES('machine','Machine','127.0.0.1',$1,'managed',now(),true)`, digest("machine-secret")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash,machine_id,map,desired_state,observed_state,driver,last_seen) VALUES('server','Server','127.0.0.1',27015,'','machine','de_mirage','running','running','managed',now())`); err != nil {
		t.Fatal(err)
	}
	heartbeat := func(report protocol.Report) protocol.Desired {
		t.Helper()
		report.Driver = "managed"
		report.GameBuildInstalled, report.GameBuildLatest, report.GameBuildCheckedAt = "100", "101", time.Now().UnixMilli()
		body, _ := json.Marshal(protocol.MachineReport{Driver: "managed", SupportsGameUpdate: true, Servers: []protocol.ServerReport{{ID: "server", Report: report}}})
		req := httptest.NewRequest("POST", "/api/machine-agent/machine/heartbeat", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer machine-secret")
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("heartbeat: %d %s", w.Code, w.Body.String())
		}
		var desired protocol.MachineDesired
		if err := json.Unmarshal(w.Body.Bytes(), &desired); err != nil || len(desired.Servers) != 1 {
			t.Fatalf("desired: %s %v", w.Body.String(), err)
		}
		return desired.Servers[0].Desired
	}
	admin := func(method, path, body string) int {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code
	}
	revision := func() (rev int64) {
		if err := a.DB.QueryRow(ctx, `SELECT revision FROM hosts WHERE id='server'`).Scan(&rev); err != nil {
			t.Fatal(err)
		}
		return rev
	}
	pending := func() (status string, restart bool) {
		_ = a.DB.QueryRow(ctx, `SELECT status,restart_after FROM game_updates WHERE host_id='server'`).Scan(&status, &restart)
		return
	}
	empty, one := 0, 1
	// Off by default: an outdated, empty server is left alone.
	if d := heartbeat(protocol.Report{State: "running", Players: &empty}); d.State != "running" {
		t.Fatalf("updated without opting in: %+v", d)
	}
	if code := admin("PUT", "/api/hosts/server/auto-update", fmt.Sprintf(`{"revision":%d,"enabled":true}`, revision()-1)); code != 409 {
		t.Fatalf("stale toggle: %d", code)
	}
	if code := admin("PUT", "/api/hosts/server/auto-update", fmt.Sprintf(`{"revision":%d,"enabled":true}`, revision())); code != 204 {
		t.Fatalf("toggle: %d", code)
	}
	// Players present, then empty but not for long enough.
	if d := heartbeat(protocol.Report{State: "running", Players: &one}); d.State != "running" {
		t.Fatalf("stopped with a player: %+v", d)
	}
	if d := heartbeat(protocol.Report{State: "running", Players: &empty}); d.State != "running" {
		t.Fatalf("stopped before the idle period: %+v", d)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE hosts SET empty_since=now()-interval '6 minutes' WHERE id='server'`); err != nil {
		t.Fatal(err)
	}
	if d := heartbeat(protocol.Report{State: "running", Players: &empty}); d.State != "stopped" {
		t.Fatalf("idle server not stopped: %+v", d)
	}
	if status, restart := pending(); status != "pending" || !restart {
		t.Fatalf("update not queued: %s %v", status, restart)
	}
	state, err := a.workspace(ctx)
	if err != nil || !state.Hosts[0].AutoUpdate || !state.Hosts[0].GameUpdateRestart {
		t.Fatalf("snapshot: %+v %v", state.Hosts, err)
	}
	d := heartbeat(protocol.Report{State: "stopped"})
	if d.GameUpdate == nil {
		t.Fatalf("update not sent to the stopped server: %+v", d)
	}
	if d = heartbeat(protocol.Report{State: "stopped", GameUpdateID: d.GameUpdate.ID, GameUpdateStatus: "complete"}); d.State != "running" {
		t.Fatalf("server not started after the update: %+v", d)
	}
	if _, restart := pending(); restart {
		t.Fatal("restart flag kept after starting")
	}
	// One automatic request per hour: a stale build report does not loop.
	if _, err := a.DB.Exec(ctx, `UPDATE hosts SET empty_since=now()-interval '6 minutes' WHERE id='server'`); err != nil {
		t.Fatal(err)
	}
	if d = heartbeat(protocol.Report{State: "running", Players: &empty}); d.State != "running" {
		t.Fatalf("second automatic update within the hour: %+v", d)
	}
}

func TestAutomaticUpdateOfAStoppedServerAndAdministratorStart(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	if _, err := a.DB.Exec(ctx, `INSERT INTO machines(id,name,address,token_hash,driver,last_seen,supports_game_update) VALUES('machine','Machine','127.0.0.1',$1,'managed',now(),true)`, digest("machine-secret")); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash,machine_id,map,desired_state,observed_state,driver,last_seen,auto_update) VALUES('server','Server','127.0.0.1',27015,'','machine','de_mirage','stopped','stopped','managed',now(),true)`); err != nil {
		t.Fatal(err)
	}
	report := protocol.Report{Driver: "managed", State: "stopped", GameBuildInstalled: "100", GameBuildLatest: "101", GameBuildCheckedAt: time.Now().UnixMilli()}
	body, _ := json.Marshal(protocol.MachineReport{Driver: "managed", SupportsGameUpdate: true, Servers: []protocol.ServerReport{{ID: "server", Report: report}}})
	req := httptest.NewRequest("POST", "/api/machine-agent/machine/heartbeat", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer machine-secret")
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, req)
	var status string
	var restart bool
	if err := a.DB.QueryRow(ctx, `SELECT status,restart_after FROM game_updates WHERE host_id='server'`).Scan(&status, &restart); w.Code != 200 || err != nil || status != "pending" || restart {
		t.Fatalf("stopped server update: %d %s %v %v", w.Code, status, restart, err)
	}
	// An administrator's start replaces a pending automatic restart.
	if _, err := a.DB.Exec(ctx, `UPDATE game_updates SET status='complete',restart_after=true WHERE host_id='server'`); err != nil {
		t.Fatal(err)
	}
	var rev int64
	if err := a.DB.QueryRow(ctx, `SELECT revision FROM hosts WHERE id='server'`).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("PATCH", "/api/hosts/server", strings.NewReader(fmt.Sprintf(`{"desiredState":"running","revision":%d}`, rev)))
	req.Header.Set("Authorization", "Bearer "+a.AdminToken)
	w = httptest.NewRecorder()
	a.Handler().ServeHTTP(w, req)
	if err := a.DB.QueryRow(ctx, `SELECT restart_after FROM game_updates WHERE host_id='server'`).Scan(&restart); w.Code != 200 || err != nil || restart {
		t.Fatalf("administrator start: %d %s %v %v", w.Code, w.Body.String(), restart, err)
	}
}
