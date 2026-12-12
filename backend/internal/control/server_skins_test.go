package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"clutchbase/internal/protocol"
)

func TestServerSkinsDeliverLoadoutsAndReportWhatLoaded(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	const player, stranger = "76561198154367261", "76561198154367262"
	for _, q := range []string{
		`INSERT INTO machines(id,name,address,token_hash,driver,last_seen) VALUES('machine','Machine','127.0.0.1','` + digest("machine-secret") + `','managed',now())`,
		`INSERT INTO hosts(id,name,address,port,token_hash,machine_id,map,desired_state,observed_state,driver,last_seen,whitelist) VALUES('server','Friends','127.0.0.1',27015,'','machine','de_mirage','running','running','managed',now(),ARRAY['` + player + `'])`,
		`INSERT INTO players(steam_id) VALUES('` + player + `'),('` + stranger + `')`,
		`INSERT INTO player_skin_drops(steam_id,weapon,def_index,paint,name,rarity,seed) VALUES('` + player + `','weapon_awp',9,838,'AWP | Atheris','restricted',412)`,
	} {
		if _, err := a.DB.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	items, _ := json.Marshal([]InventoryItem{
		{AssetID: "11", Name: "AK-47 | Redline (Field-Tested)", Kind: "weapon", Weapon: "weapon_ak47", Exterior: "Field-Tested", DefIndex: 7, PaintKit: 282},
		{AssetID: "12", Name: "★ Karambit | Fade (Factory New)", Kind: "knife", Weapon: "weapon_knife_karambit", Exterior: "Factory New", DefIndex: 507, PaintKit: 38},
		{AssetID: "13", Name: "Sticker | Unmapped", Kind: "weapon", Weapon: "weapon_m4a1"},
		{AssetID: "14", Name: "★ Sport Gloves | Vice (Minimal Wear)", Kind: "gloves", Weapon: "sporty_gloves", Exterior: "Minimal Wear", DefIndex: 5030, PaintKit: 10048},
		{AssetID: "15", Name: "'Blueberries' Buckshot | NSWC SEAL", Kind: "agent", Team: "ct", DefIndex: 4619},
	})
	for _, steam := range []string{player, stranger} {
		if _, err := a.DB.Exec(ctx, `INSERT INTO player_inventories(steam_id,status,items) VALUES($1,'public',$2)`, steam, items); err != nil {
			t.Fatal(err)
		}
	}
	// The player keeps the default AK on T.
	if _, err := a.DB.Exec(ctx, `INSERT INTO player_loadouts(steam_id,team,slot,asset_id) VALUES($1,'t','weapon_ak47','')`, player); err != nil {
		t.Fatal(err)
	}
	heartbeat := func(supports bool, report protocol.Report) protocol.Desired {
		t.Helper()
		report.Driver = "managed"
		body, _ := json.Marshal(protocol.MachineReport{Driver: "managed", SupportsWhitelist: true, SupportsSkins: supports, Servers: []protocol.ServerReport{{ID: "server", Report: report}}})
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
	host := func() protocol.Host {
		t.Helper()
		tx, err := a.DB.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		h, err := lockHost(ctx, tx, "server")
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	toggle := func(enabled bool, want int) {
		t.Helper()
		req := httptest.NewRequest("PUT", "/api/hosts/server/skins", strings.NewReader(fmt.Sprintf(`{"enabled":%v,"revision":%d}`, enabled, host().Revision)))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("toggle %v: %d %s", enabled, w.Code, w.Body.String())
		}
	}
	running := protocol.Report{State: "running", AccessStatus: "verified", WhitelistHash: protocol.WhitelistHash([]string{player})}

	heartbeat(false, running)
	if h := host(); h.Actions.ChangeSkins {
		t.Fatal("skins offered without agent support")
	}
	toggle(true, 409)
	if d := heartbeat(true, running); d.Skins != nil {
		t.Fatal("skins sent before they were enabled")
	}
	if h := host(); !h.Actions.ChangeSkins || h.Skins.Status != "off" {
		t.Fatalf("off: %+v %+v", h.Skins, h.Actions)
	}
	toggle(true, 204)
	d := heartbeat(true, running)
	want := protocol.SkinSet{Players: []protocol.PlayerSkins{{SteamID: player,
		CT:       []protocol.SkinPaint{{DefIndex: 7, Paint: 282, Wear: 0.25}, {DefIndex: 9, Paint: 838, Seed: 412, Wear: 0}},
		T:        []protocol.SkinPaint{{DefIndex: 9, Paint: 838, Seed: 412, Wear: 0}},
		CTKnife:  &protocol.SkinPaint{DefIndex: 507, Paint: 38, Wear: 0.03},
		TKnife:   &protocol.SkinPaint{DefIndex: 507, Paint: 38, Wear: 0.03},
		CTGloves: &protocol.SkinPaint{DefIndex: 5030, Paint: 10048, Wear: 0.1},
		TGloves:  &protocol.SkinPaint{DefIndex: 5030, Paint: 10048, Wear: 0.1},
		CTAgent:  "agents/models/ctm_st6/ctm_st6_variantj.vmdl"}}}
	if d.Skins == nil || d.Skins.Hash() != want.Hash() {
		got, _ := json.Marshal(d.Skins)
		t.Fatalf("skins: %s", got)
	}
	if h := host(); h.Skins.Status != "waiting" {
		t.Fatalf("waiting: %+v", h.Skins)
	}
	loaded := running
	loaded.SkinsHash = want.Hash()
	heartbeat(true, loaded)
	if h := host(); h.Skins.Status != "applied" {
		t.Fatalf("applied: %+v", h.Skins)
	}
	failed := loaded
	failed.SkinsError = "Could not apply a skin:\nblocked"
	heartbeat(true, failed)
	if h := host(); h.Skins.Status != "error" || h.Skins.Error != "Could not apply a skin: blocked" {
		t.Fatalf("error: %+v", h.Skins)
	}
	inv, err := a.readInventory(ctx, player)
	if err != nil || len(inv.SkinServers) != 1 || inv.SkinServers[0] != "Friends" {
		t.Fatalf("skin servers: %+v %v", inv.SkinServers, err)
	}
	if inv, err = a.readInventory(ctx, stranger); err != nil || len(inv.SkinServers) != 0 {
		t.Fatalf("stranger sees the server: %+v %v", inv.SkinServers, err)
	}
	toggle(false, 204)
	if d = heartbeat(true, failed); d.Skins != nil {
		t.Fatal("skins still sent after turning them off")
	}
	if h := host(); h.Skins.Status != "off" || h.SkinsDesiredHash != "" {
		t.Fatalf("off again: %+v %q", h.Skins, h.SkinsDesiredHash)
	}
}

func TestLoadoutSkinsKeepAgentsOnTheirSide(t *testing.T) {
	items := []InventoryItem{
		{AssetID: "1", Name: "★ Karambit", Kind: "knife", Weapon: "weapon_knife_karambit", DefIndex: 507},
		{AssetID: "2", Name: "★ Karambit | Doppler (Factory New)", Kind: "knife", Weapon: "weapon_knife_karambit"},
		{AssetID: "3", Name: "Sir Bloody Miami Darryl | The Professionals", Kind: "agent", Team: "t", DefIndex: 4726},
		{AssetID: "4", Name: "Unknown Agent | Nobody", Kind: "agent"},
	}
	loadout := effectiveLoadout(loadoutItems(items, nil), []loadoutChoice{{Team: "ct", Slot: "knife", AssetID: "2"}, {Team: "ct", Slot: "agent", AssetID: "3"}})
	got := loadoutSkins("76561198154367261", items, loadout)
	want := protocol.PlayerSkins{SteamID: "76561198154367261", TKnife: &protocol.SkinPaint{DefIndex: 507}, TAgent: "agents/models/tm_professional/tm_professional_varf.vmdl"}
	if a, b := (protocol.SkinSet{Players: []protocol.PlayerSkins{got}}).Hash(), (protocol.SkinSet{Players: []protocol.PlayerSkins{want}}).Hash(); a != b {
		data, _ := json.Marshal(got)
		t.Fatalf("skins: %s", data)
	}
	for _, entry := range loadout {
		if entry.Slot == "agent" && entry.Team == "ct" {
			t.Fatalf("a T agent offered to CT: %+v", entry)
		}
	}
}
