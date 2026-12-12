package control

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMachineRemovalRequiresNoServersAndRevokesTheAgent(t *testing.T) {
	a := integrationAPI(t)
	ctx := context.Background()
	call := func(method, path, auth, body string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	code, body := call("POST", "/api/machines", a.AdminToken, `{"name":"Box","address":"box.example"}`)
	if code != 201 {
		t.Fatalf("register %d %s", code, body)
	}
	var registered struct {
		Machine    struct{ ID string }
		AgentToken string
	}
	if err := json.Unmarshal([]byte(body), &registered); err != nil {
		t.Fatal(err)
	}
	id := registered.Machine.ID
	const live, gone = "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "BCDEFGHIJKLMNOPQRSTUVWXYZA"
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash,machine_id,driver) VALUES($1,'Live','box.example',27015,'',$3,'managed'),($2,'Gone','box.example',27016,'',$3,'managed')`, live, gone, id); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE hosts SET removed_at=now(),remove_requested=true WHERE id=$1`, gone); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO match_rooms(id,host_id,title,map,status) VALUES('CDEFGHIJKLMNOPQRSTUVWXYZAB',$1,'Old','de_mirage','closed')`, gone); err != nil {
		t.Fatal(err)
	}
	remove := func() bool {
		t.Helper()
		state, err := a.workspace(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range state.Machines {
			if m.ID == id {
				return m.Remove
			}
		}
		t.Fatal("machine missing from snapshot")
		return false
	}
	if remove() {
		t.Fatal("machine with a live server must not offer removal")
	}
	if code, _ = call("DELETE", "/api/machines/"+id, a.AdminToken, ""); code != 409 {
		t.Fatalf("removal with a live server returned %d", code)
	}
	// A server whose removal is still pending also blocks machine removal.
	if _, err := a.DB.Exec(ctx, `UPDATE hosts SET remove_requested=true WHERE id=$1`, live); err != nil {
		t.Fatal(err)
	}
	if code, _ = call("DELETE", "/api/machines/"+id, a.AdminToken, ""); code != 409 {
		t.Fatalf("removal with a pending server removal returned %d", code)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE hosts SET removed_at=now() WHERE id=$1`, live); err != nil {
		t.Fatal(err)
	}
	if !remove() {
		t.Fatal("machine without servers must offer removal")
	}
	if code, _ = call("DELETE", "/api/machines/"+id, "wrong", ""); code != 401 {
		t.Fatalf("unauthenticated removal returned %d", code)
	}
	if code, body = call("DELETE", "/api/machines/"+id, a.AdminToken, ""); code != 204 {
		t.Fatalf("removal %d %s", code, body)
	}
	if code, _ = call("DELETE", "/api/machines/"+id, a.AdminToken, ""); code != 404 {
		t.Fatalf("repeated removal returned %d", code)
	}
	if code, _ = call("POST", "/api/machine-agent/"+id+"/heartbeat", registered.AgentToken, `{"driver":"managed","servers":[]}`); code != 401 {
		t.Fatalf("removed machine's agent still authenticates: %d", code)
	}
	// Detached tombstones keep match history and never act as legacy hosts.
	var rooms int
	if err := a.DB.QueryRow(ctx, `SELECT count(*) FROM match_rooms WHERE host_id=$1`, gone).Scan(&rooms); err != nil || rooms != 1 {
		t.Fatalf("history lost: %d %v", rooms, err)
	}
	if code, _ = call("POST", "/api/agent/"+gone+"/heartbeat", "", `{"state":"stopped"}`); code != 401 {
		t.Fatalf("detached tombstone accepted a legacy heartbeat: %d", code)
	}
	if code, _ = call("POST", "/api/machines", a.AdminToken, `{"name":"Box again","address":"box.example"}`); code != 201 {
		t.Fatalf("address not released after removal: %d", code)
	}
}
