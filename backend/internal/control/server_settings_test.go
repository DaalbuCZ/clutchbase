package control

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"clutchbase/internal/protocol"
)

func TestServerSettingsAndPasswordRoundTrip(t *testing.T) {
	a := integrationAPI(t)
	ctx := context.Background()
	token := "agent-secret"
	const id = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if _, err := a.DB.Exec(ctx, `INSERT INTO machines(id,name,address,token_hash,last_seen,driver,supports_settings) VALUES('machine','Machine','localhost',$1,now(),'managed',true)`, digest(token)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash,machine_id,driver,desired_state,observed_state,last_seen,map) VALUES($1,'Host','localhost',27015,'','machine','managed','stopped','stopped',now(),'de_mirage')`, id); err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body string) int {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code
	}
	report := protocol.Report{Driver: "managed", State: "stopped", SettingsHash: protocol.DefaultSettings.Hash()}
	heartbeat := func() protocol.ServerDesired {
		t.Helper()
		data, _ := json.Marshal(protocol.MachineReport{Driver: "managed", SupportsSettings: true, Servers: []protocol.ServerReport{{ID: id, Report: report}}})
		req := httptest.NewRequest("POST", "/api/machine-agent/machine/heartbeat", bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("heartbeat %d %s", w.Code, w.Body.String())
		}
		var desired protocol.MachineDesired
		if err := json.Unmarshal(w.Body.Bytes(), &desired); err != nil || len(desired.Servers) != 1 {
			t.Fatalf("desired %s %v", w.Body.String(), err)
		}
		return desired.Servers[0]
	}
	host := func() protocol.Host {
		t.Helper()
		state, err := a.workspace(ctx)
		if err != nil || len(state.Hosts) != 1 {
			t.Fatal(err)
		}
		return state.Hosts[0]
	}
	if d := heartbeat(); d.Settings == nil || *d.Settings != protocol.DefaultSettings || d.PasswordChange != nil {
		t.Fatalf("default settings not delivered: %+v", d)
	}
	h := host()
	if !h.SettingsApplied || !h.Actions.Start || !h.Actions.ChangeSettings {
		t.Fatalf("default settings must be applied: %+v", h)
	}
	if code := call("PUT", "/api/hosts/"+id+"/settings", `{"revision":0,"gameMode":"wingman","maxPlayers":4}`); code != 409 {
		t.Fatalf("stale revision accepted: %d", code)
	}
	if code := call("PUT", "/api/hosts/"+id+"/settings", `{"revision":`+jsonInt(h.Revision)+`,"gameMode":"surf","maxPlayers":4}`); code != 400 {
		t.Fatalf("unknown mode accepted: %d", code)
	}
	if code := call("PUT", "/api/hosts/"+id+"/settings", `{"revision":`+jsonInt(h.Revision)+`,"gameMode":"wingman","maxPlayers":4}`); code != 202 {
		t.Fatalf("settings rejected: %d", code)
	}
	if h = host(); h.SettingsApplied || h.Actions.Start || h.Settings.GameMode != "wingman" {
		t.Fatalf("start must wait for the agent: %+v", h.Actions)
	}
	wingman := protocol.ServerSettings{GameMode: "wingman", MaxPlayers: 4}
	if d := heartbeat(); d.Settings == nil || *d.Settings != wingman {
		t.Fatalf("new settings not delivered: %+v", d.Settings)
	}
	report.SettingsHash = wingman.Hash()
	heartbeat()
	if h = host(); !h.SettingsApplied || !h.Actions.Start {
		t.Fatalf("acknowledged settings must allow start: %+v", h)
	}
	if code := call("POST", "/api/hosts/"+id+"/join-password", `{"revision":`+jsonInt(h.Revision)+`,"password":"bad\"pw"}`); code != 400 {
		t.Fatalf("unsafe password accepted: %d", code)
	}
	if code := call("POST", "/api/hosts/"+id+"/join-password", `{"revision":`+jsonInt(h.Revision)+`,"password":"friday-night"}`); code != 202 {
		t.Fatalf("password rejected: %d", code)
	}
	if h = host(); !h.PasswordChangePending || h.Actions.Start || h.Actions.ChangePassword {
		t.Fatalf("pending password must block start and another change: %+v", h)
	}
	d := heartbeat()
	if d.PasswordChange == nil || d.PasswordChange.Password != "friday-night" {
		t.Fatalf("password change not delivered: %+v", d)
	}
	report.PasswordChangeID = d.PasswordChange.ID
	heartbeat()
	var remaining int
	if err := a.DB.QueryRow(ctx, `SELECT count(*) FROM server_password_changes`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("acknowledged password retained: %d %v", remaining, err)
	}
	if h = host(); h.PasswordChangePending || !h.Actions.Start {
		t.Fatalf("acknowledged password must release start: %+v", h)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE machines SET supports_settings=false`); err != nil {
		t.Fatal(err)
	}
	if h = host(); h.Actions.Start || h.Actions.ChangeSettings {
		t.Fatal("an agent without settings support must not start non-default settings")
	}
}

func jsonInt(v int64) string { data, _ := json.Marshal(v); return string(data) }

func TestWorkshopMapRequiresAgentSupport(t *testing.T) {
	a := integrationAPI(t)
	ctx := context.Background()
	token := "agent-secret"
	const id = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if _, err := a.DB.Exec(ctx, `INSERT INTO machines(id,name,address,token_hash,last_seen,driver,supports_settings) VALUES('machine','Machine','localhost',$1,now(),'managed',true)`, digest(token)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash,machine_id,driver,desired_state,observed_state,last_seen,map) VALUES($1,'Host','localhost',27015,'','machine','managed','stopped','stopped',now(),'de_mirage')`, id); err != nil {
		t.Fatal(err)
	}
	put := func(body string) int {
		t.Helper()
		req := httptest.NewRequest("PUT", "/api/hosts/"+id+"/settings", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code
	}
	supports := true
	report := protocol.Report{Driver: "managed", State: "stopped", SettingsHash: protocol.DefaultSettings.Hash()}
	heartbeat := func() protocol.ServerDesired {
		t.Helper()
		data, _ := json.Marshal(protocol.MachineReport{Driver: "managed", SupportsSettings: true, SupportsWorkshop: supports, Servers: []protocol.ServerReport{{ID: id, Report: report}}})
		req := httptest.NewRequest("POST", "/api/machine-agent/machine/heartbeat", bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		var desired protocol.MachineDesired
		if err := json.Unmarshal(w.Body.Bytes(), &desired); w.Code != 200 || err != nil || len(desired.Servers) != 1 {
			t.Fatalf("heartbeat %d %s", w.Code, w.Body.String())
		}
		return desired.Servers[0]
	}
	host := func() protocol.Host {
		t.Helper()
		state, err := a.workspace(ctx)
		if err != nil || len(state.Hosts) != 1 {
			t.Fatal(err)
		}
		return state.Hosts[0]
	}
	supports = false
	heartbeat()
	h := host()
	if h.CanWorkshop {
		t.Fatal("an agent without Workshop support must not advertise it")
	}
	if code := put(`{"revision":` + jsonInt(h.Revision) + `,"gameMode":"casual","maxPlayers":20,"workshopMap":"3070284539"}`); code != 409 {
		t.Fatalf("Workshop map accepted for an old agent: %d", code)
	}
	supports = true
	heartbeat()
	if h = host(); !h.CanWorkshop {
		t.Fatal("Workshop support not recorded")
	}
	if code := put(`{"revision":` + jsonInt(h.Revision) + `,"gameMode":"casual","maxPlayers":20,"workshopMap":"1;quit"}`); code != 400 {
		t.Fatalf("unsafe Workshop ID accepted: %d", code)
	}
	if code := put(`{"revision":` + jsonInt(h.Revision) + `,"gameMode":"casual","maxPlayers":20,"workshopMap":"3070284539"}`); code != 202 {
		t.Fatalf("Workshop map rejected: %d", code)
	}
	want := protocol.ServerSettings{GameMode: "casual", MaxPlayers: 20, WorkshopMap: "3070284539"}
	if d := heartbeat(); d.Settings == nil || *d.Settings != want || d.State != "stopped" {
		t.Fatalf("Workshop settings not delivered: %+v", d.Settings)
	}
	if h = host(); h.SettingsApplied || h.Actions.Start {
		t.Fatal("start must wait for the agent to confirm the Workshop map")
	}
	report.SettingsHash = want.Hash()
	heartbeat()
	if h = host(); !h.SettingsApplied || !h.Actions.Start || h.Settings.WorkshopMap != "3070284539" {
		t.Fatalf("confirmed Workshop settings must allow start: %+v", h)
	}
	if _, err := a.DB.Exec(ctx, `UPDATE hosts SET desired_state='running'`); err != nil {
		t.Fatal(err)
	}
	supports = false
	if d := heartbeat(); d.State != "stopped" || (d.Settings != nil && d.Settings.WorkshopMap != "") {
		t.Fatalf("an older agent must not start a Workshop server: %+v", d)
	}
}
