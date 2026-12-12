package control

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const inventoryFixture = `{"success":1,"total_inventory_count":5,"more_items":0,
"assets":[
 {"assetid":"100","classid":"1","instanceid":"0"},
 {"assetid":"101","classid":"2","instanceid":"0"},
 {"assetid":"102","classid":"3","instanceid":"0"},
 {"assetid":"103","classid":"4","instanceid":"0"},
 {"assetid":"bad","classid":"1","instanceid":"0"}],
"descriptions":[
 {"classid":"1","instanceid":"0","market_hash_name":"StatTrak™ AK-47 | Redline (Field-Tested)","tags":[
  {"category":"Type","internal_name":"CSGO_Type_Rifle"},{"category":"Weapon","internal_name":"weapon_ak47"},
  {"category":"Quality","internal_name":"strange"},{"category":"Exterior","localized_tag_name":"Field-Tested"},
  {"category":"Rarity","localized_tag_name":"Classified","color":"D32CE6"}]},
 {"classid":"2","instanceid":"0","icon_url":"-9a81dlWLwJ2UUGcVs_nsVtzdOEdtWwKGZZLQHTxDZ7I56KU0Zwwo4NUX4oFJZEHLbXH5ApeO4YmlhxYQknCRvCo04DEVlxkKgpovbSsLQJf2PLacDBA5ciJlY20k_jkI7fUhFRB4MRij7j--YXygED6_UZrMTzwcYeVdQ5vYF6E_1TslOq8gp68vs6ayXRmvHIm7SnfzRepwUYbo5oV8lY","market_hash_name":"★ Karambit | Doppler (Factory New)","tags":[
  {"category":"Type","internal_name":"CSGO_Type_Knife"},{"category":"Weapon","internal_name":"weapon_knife_karambit"},
  {"category":"Exterior","localized_tag_name":"Factory New"},{"category":"Rarity","localized_tag_name":"Covert","color":"url(x)"}]},
 {"classid":"3","instanceid":"0","market_hash_name":"★ Sport Gloves | Vice (Minimal Wear)","tags":[
  {"category":"Type","internal_name":"Type_Hands"},{"category":"Exterior","localized_tag_name":"Minimal Wear"}]},
 {"classid":"4","instanceid":"0","market_hash_name":"Recoil Case","tags":[{"category":"Type","internal_name":"CSGO_Type_WeaponCase"}]}]}`

func TestParseInventoryKeepsOnlyValidSkins(t *testing.T) {
	var page steamInventoryPage
	if err := json.Unmarshal([]byte(inventoryFixture), &page); err != nil {
		t.Fatal(err)
	}
	items := parseInventoryPage(page)
	if len(items) != 3 {
		t.Fatalf("items: %+v", items)
	}
	ak := items[0]
	if ak.AssetID != "100" || ak.Kind != "weapon" || ak.Weapon != "weapon_ak47" || !ak.StatTrak || ak.Exterior != "Field-Tested" || ak.Rarity != "Classified" || ak.RarityColor != "d32ce6" || ak.DefIndex != 7 || ak.PaintKit != 282 {
		t.Fatalf("rifle: %+v", ak)
	}
	if knife := items[1]; knife.Kind != "knife" || knife.Weapon != "weapon_knife_karambit" || knife.RarityColor != "" || knife.PaintKit != 0 || !strings.HasPrefix(knife.Image, "-9a81dlWLw") || ak.Image != "" {
		t.Fatalf("knife: %+v", knife)
	}
	if gloves := items[2]; gloves.Kind != "gloves" || gloves.Weapon != "sporty_gloves" || gloves.DefIndex != 5030 || gloves.PaintKit != 10048 || gloves.Exterior != "Minimal Wear" {
		t.Fatalf("gloves: %+v", gloves)
	}
}

func TestPlayerInventoryRefresh(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	const player = "76561198154367261"
	token := strings.Repeat("s", 52)
	if _, err := a.DB.Exec(ctx, `INSERT INTO players(steam_id) VALUES($1)`, player); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO player_sessions(token_hash,steam_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, digest(token), player); err != nil {
		t.Fatal(err)
	}
	status, body, requests := http.StatusOK, inventoryFixture, 0
	a.SteamClient = &http.Client{Transport: steamTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		if r.Method != "GET" || r.URL.Host != "steamcommunity.com" || r.URL.Path != "/inventory/"+player+"/730/2" || r.Header.Get("Cookie") != "" {
			t.Errorf("unexpected Steam request: %s %s", r.Method, r.URL)
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
	call := func(method, path, origin string, session bool) (int, playerInventory) {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Origin", origin)
		if session {
			req.AddCookie(&http.Cookie{Name: playerCookie, Value: token})
		}
		res := httptest.NewRecorder()
		a.Handler().ServeHTTP(res, req)
		var inv playerInventory
		_ = json.Unmarshal(res.Body.Bytes(), &inv)
		return res.Code, inv
	}
	if code, _ := call("GET", "/api/player/inventory", "", false); code != 401 {
		t.Fatalf("anonymous read: %d", code)
	}
	if code, inv := call("GET", "/api/player/inventory", "", true); code != 200 || inv.Status != "" || len(inv.Items) != 0 {
		t.Fatalf("empty inventory: %d %+v", code, inv)
	}
	if code, _ := call("POST", "/api/player/inventory/refresh", "https://evil.example", true); code != 403 || requests != 0 {
		t.Fatalf("cross-site refresh: %d %d", code, requests)
	}
	code, inv := call("POST", "/api/player/inventory/refresh", a.Origin, true)
	if code != 200 || inv.Status != "public" || len(inv.Items) != 3 || inv.Total != 5 || inv.ItemsAt == nil || inv.Items[0].Kind != "knife" || inv.Items[2].Weapon != "weapon_ak47" {
		t.Fatalf("public refresh: %d %+v", code, inv)
	}
	if code, _ := call("POST", "/api/player/inventory/refresh", a.Origin, true); code != 429 || requests != 1 {
		t.Fatalf("cooldown: %d %d", code, requests)
	}
	expire := func() {
		if _, err := a.DB.Exec(ctx, `UPDATE player_inventories SET refresh_started_at=now()-interval '1 minute'`); err != nil {
			t.Fatal(err)
		}
	}
	expire()
	status, body = http.StatusInternalServerError, "oops"
	if code, inv := call("POST", "/api/player/inventory/refresh", a.Origin, true); code != 200 || inv.Status != "unavailable" || len(inv.Items) != 3 {
		t.Fatalf("failed refresh must keep items: %d %+v", code, inv)
	}
	expire()
	status, body = http.StatusForbidden, "null"
	if code, inv := call("POST", "/api/player/inventory/refresh", a.Origin, true); code != 200 || inv.Status != "private" || len(inv.Items) != 0 || inv.ItemsAt != nil {
		t.Fatalf("private refresh must withdraw items: %d %+v", code, inv)
	}
}

func TestParseInventoryKeepsAgentsAndPlainKnives(t *testing.T) {
	var page steamInventoryPage
	err := json.Unmarshal([]byte(`{"success":1,"assets":[{"assetid":"1","classid":"1","instanceid":"0"},{"assetid":"2","classid":"2","instanceid":"0"},{"assetid":"3","classid":"3","instanceid":"0"}],
"descriptions":[
 {"classid":"1","instanceid":"0","market_hash_name":"'Blueberries' Buckshot | NSWC SEAL","tags":[{"category":"Type","internal_name":"Type_CustomPlayer"},{"category":"Rarity","localized_tag_name":"Exceptional","color":"8847ff"}]},
 {"classid":"2","instanceid":"0","market_hash_name":"★ Karambit","tags":[{"category":"Type","internal_name":"CSGO_Type_Knife"},{"category":"Weapon","internal_name":"weapon_knife_karambit"}]},
 {"classid":"3","instanceid":"0","market_hash_name":"Nobody | Unknown","tags":[{"category":"Type","internal_name":"Type_CustomPlayer"}]}]}`), &page)
	if err != nil {
		t.Fatal(err)
	}
	items := parseInventoryPage(page)
	if len(items) != 3 {
		t.Fatalf("items: %+v", items)
	}
	if agent := items[0]; agent.Kind != "agent" || agent.Team != "ct" || agent.DefIndex != 4619 || agent.Rarity != "Exceptional" {
		t.Fatalf("agent: %+v", agent)
	}
	if knife := items[1]; knife.Kind != "knife" || knife.DefIndex != 507 || knife.PaintKit != 0 {
		t.Fatalf("plain knife: %+v", knife)
	}
	if unknown := items[2]; unknown.Kind != "agent" || unknown.Team != "" || unknown.DefIndex != 0 {
		t.Fatalf("unknown agent: %+v", unknown)
	}
}
