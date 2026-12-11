package control

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var testLoadoutItems = []InventoryItem{
	{AssetID: "1", Name: "★ Karambit | Fade (Factory New)", Kind: "knife", Weapon: "weapon_knife_karambit"},
	{AssetID: "2", Name: "AK-47 | Asiimov (Field-Tested)", Kind: "weapon", Weapon: "weapon_ak47"},
	{AssetID: "3", Name: "StatTrak™ AK-47 | Redline (Field-Tested)", Kind: "weapon", Weapon: "weapon_ak47"},
}

func TestEffectiveLoadoutDefaultsToTheFirstSkin(t *testing.T) {
	got := effectiveLoadout(testLoadoutItems, []loadoutChoice{{Team: "t", Slot: "weapon_ak47", AssetID: "3"}, {Team: "ct", Slot: "knife", AssetID: ""}, {Team: "ct", Slot: "weapon_ak47", AssetID: "9"}})
	want := []LoadoutEntry{
		{Slot: "knife", Label: "Knife", Team: "ct", AssetID: "", Chosen: true},
		{Slot: "knife", Label: "Knife", Team: "t", AssetID: "1"},
		{Slot: "weapon_ak47", Label: "AK-47", Team: "ct", AssetID: "2"}, // a missing asset falls back
		{Slot: "weapon_ak47", Label: "AK-47", Team: "t", AssetID: "3", Chosen: true},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%+v", got)
	}
}

func TestPlayerLoadoutChoices(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	const player = "76561198154367261"
	token := strings.Repeat("s", 52)
	items, _ := json.Marshal(testLoadoutItems)
	if _, err := a.DB.Exec(ctx, `INSERT INTO players(steam_id) VALUES($1)`, player); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO player_sessions(token_hash,steam_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, digest(token), player); err != nil {
		t.Fatal(err)
	}
	put := func(body string) (int, playerInventory) {
		t.Helper()
		req := httptest.NewRequest("PUT", "/api/player/loadout", strings.NewReader(body))
		req.Header.Set("Origin", a.Origin)
		req.AddCookie(&http.Cookie{Name: playerCookie, Value: token})
		res := httptest.NewRecorder()
		a.Handler().ServeHTTP(res, req)
		var inv playerInventory
		_ = json.Unmarshal(res.Body.Bytes(), &inv)
		return res.Code, inv
	}
	if code, _ := put(`{"revision":0,"team":"t","slot":"weapon_ak47","assetId":"3"}`); code != 409 {
		t.Fatalf("choice without an inventory: %d", code)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO player_inventories(steam_id,status,items,total,items_at,checked_at,loadout_revision) VALUES($1,'public',$2,3,now(),now(),4)`, player, items); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"revision":3,"team":"t","slot":"weapon_ak47","assetId":"3"}`, // stale
		`{"revision":4,"team":"t","slot":"weapon_ak47","assetId":"1"}`, // knife in a rifle slot
		`{"revision":4,"team":"t","slot":"weapon_m4a1","assetId":""}`,  // slot not owned
	} {
		if code, _ := put(body); code != 409 {
			t.Fatalf("%s accepted: %d", body, code)
		}
	}
	if code, _ := put(`{"revision":4,"team":"x","slot":"knife","assetId":""}`); code != 400 {
		t.Fatalf("bad team: %d", code)
	}
	code, inv := put(`{"revision":4,"team":"t","slot":"weapon_ak47","assetId":"3"}`)
	if code != 200 || inv.LoadoutRevision != 5 || len(inv.Loadout) != 4 || inv.Loadout[3].AssetID != "3" || !inv.Loadout[3].Chosen || inv.Loadout[2].Chosen {
		t.Fatalf("choice: %d %+v", code, inv)
	}
	if code, inv = put(`{"revision":5,"team":"t","slot":"weapon_ak47","assetId":null}`); code != 200 || inv.Loadout[3].AssetID != "2" || inv.Loadout[3].Chosen {
		t.Fatalf("clear: %d %+v", code, inv)
	}
	agent, _ := json.Marshal(append(testLoadoutItems, InventoryItem{AssetID: "4", Name: "Sir Bloody Miami Darryl | The Professionals", Kind: "agent", Team: "t", DefIndex: 4726}))
	if _, err := a.DB.Exec(ctx, `UPDATE player_inventories SET items=$2 WHERE steam_id=$1`, player, agent); err != nil {
		t.Fatal(err)
	}
	if code, _ = put(`{"revision":6,"team":"ct","slot":"agent","assetId":"4"}`); code != 409 {
		t.Fatalf("T agent chosen for CT: %d", code)
	}
	if code, inv = put(`{"revision":6,"team":"t","slot":"agent","assetId":"4"}`); code != 200 || len(inv.Loadout) != 5 || inv.Loadout[2] != (LoadoutEntry{Slot: "agent", Label: "Agent", Team: "t", AssetID: "4", Chosen: true}) {
		t.Fatalf("agent: %d %+v", code, inv.Loadout)
	}
}
