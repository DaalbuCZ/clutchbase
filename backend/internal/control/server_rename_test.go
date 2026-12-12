package control

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"clutchbase/internal/protocol"
)

func TestRenameIsRevisionCheckedAndReachesTheAgentAsHostname(t *testing.T) {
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
	rename := func(body string) int {
		t.Helper()
		req := httptest.NewRequest("PUT", "/api/hosts/"+id+"/name", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code
	}
	hostname := func() string {
		t.Helper()
		data, _ := json.Marshal(protocol.MachineReport{Driver: "managed", SupportsSettings: true, Servers: []protocol.ServerReport{{ID: id, Report: protocol.Report{Driver: "managed", State: "stopped", SettingsHash: protocol.DefaultSettings.Hash()}}}})
		req := httptest.NewRequest("POST", "/api/machine-agent/machine/heartbeat", bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		var desired protocol.MachineDesired
		if err := json.Unmarshal(w.Body.Bytes(), &desired); err != nil || len(desired.Servers) != 1 {
			t.Fatalf("heartbeat %d %s", w.Code, w.Body.String())
		}
		return desired.Servers[0].Hostname
	}
	if got := hostname(); got != "Host" {
		t.Fatalf("desired hostname %q", got)
	}
	var revision int64
	if err := a.DB.QueryRow(ctx, `SELECT revision FROM hosts WHERE id=$1`, id).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	stale, _ := json.Marshal(map[string]any{"revision": revision - 1, "name": "Stale"})
	if code := rename(string(stale)); code != 409 {
		t.Fatalf("stale rename returned %d", code)
	}
	for _, bad := range []string{`{"name":"x"}`, `{"revision":` + jsonInt(revision) + `,"name":"  "}`, `{"revision":` + jsonInt(revision) + `,"name":"\";;"}`} {
		if code := rename(bad); code != 400 {
			t.Fatalf("invalid rename %s returned %d", bad, code)
		}
	}
	good, _ := json.Marshal(map[string]any{"revision": revision, "name": ` Friday "crew"; night `})
	if code := rename(string(good)); code != 204 {
		t.Fatalf("rename returned %d", code)
	}
	state, err := a.workspace(ctx)
	if err != nil || state.Hosts[0].Name != `Friday "crew"; night` || state.Hosts[0].Revision != revision+1 {
		t.Fatalf("rename not stored: %+v %v", state.Hosts, err)
	}
	if got := hostname(); got != "Friday crew night" {
		t.Fatalf("desired hostname %q is not the sanitized name", got)
	}
}

func TestConnectAddressIsRevisionChecked(t *testing.T) {
	a := integrationAPI(t)
	ctx := context.Background()
	const id = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash) VALUES($1,'Host','10.0.0.2',27015,'')`, id); err != nil {
		t.Fatal(err)
	}
	put := func(body string) int {
		t.Helper()
		req := httptest.NewRequest("PUT", "/api/hosts/"+id+"/address", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		return w.Code
	}
	var start int64
	if err := a.DB.QueryRow(ctx, `SELECT revision FROM hosts WHERE id=$1`, id).Scan(&start); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		body string
		want int
	}{
		{`{"address":"100.89.5.109:27015","revision":%d}`, 400},
		{`{"address":"bad host!","revision":%d}`, 400},
		{`{"address":"cs3.example.com","revision":%d}`, 409},
		{`{"address":" cs3.example.com ","revision":%d}`, 204},
	} {
		revision := start
		if c.want == 409 {
			revision = start + 7
		}
		if got := put(fmt.Sprintf(c.body, revision)); got != c.want {
			t.Fatalf("%s: %d, want %d", c.body, got, c.want)
		}
	}
	var address string
	var revision int64
	if err := a.DB.QueryRow(ctx, `SELECT address,revision FROM hosts WHERE id=$1`, id).Scan(&address, &revision); err != nil || address != "cs3.example.com" || revision != start+1 {
		t.Fatalf("address %q revision %d %v", address, revision, err)
	}
}
