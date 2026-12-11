package control

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"clutchbase/internal/skins"
)

func TestDropFinishFallsBackToTheNearestRarity(t *testing.T) {
	defer func(old func(int) int) { dropRandom = old }(dropRandom)
	dropRandom = func(int) int { return 0 }
	// The M249 has no Covert finish; the nearest lower rarity it has is Restricted.
	f, ok := dropFinish("weapon_m249", map[string]int{skins.Covert: 1})
	if !ok || f.Weapon != "weapon_m249" || f.Rarity != skins.Restricted {
		t.Fatalf("fallback: %+v %v", f, ok)
	}
	f, ok = dropFinish("weapon_ak47", map[string]int{skins.Covert: 1})
	if !ok || f.Rarity != skins.Covert {
		t.Fatalf("covert: %+v %v", f, ok)
	}
	if _, ok = dropFinish("weapon_knife", map[string]int{skins.Covert: 1}); ok {
		t.Fatal("dropped a finish for a weapon without skins")
	}
}

func TestSkinDropRules(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	defer func(old func(int) int) { dropRandom = old }(dropRandom)
	rolls := []int{}
	dropRandom = func(n int) int {
		if len(rolls) == 0 {
			return 0
		}
		r := rolls[0] % n
		rolls = rolls[1:]
		return r
	}
	const player, other = "76561198154367261", "76561198154367262"
	if _, err := a.DB.Exec(ctx, `INSERT INTO hosts(id,name,address,port,token_hash) VALUES('server','Server','localhost',27015,'')`); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO players(steam_id,game_name) VALUES($1,'One'),($2,'Two')`, player, other); err != nil {
		t.Fatal(err)
	}
	// The player owns a Steam AK skin and used the AK most, then the AWP.
	items, _ := json.Marshal([]InventoryItem{{AssetID: "5", Name: "AK-47 | Redline", Kind: "weapon", Weapon: "weapon_ak47"}})
	if _, err := a.DB.Exec(ctx, `INSERT INTO player_inventories(steam_id,status,items,loadout_revision) VALUES($1,'public',$2,7)`, player, items); err != nil {
		t.Fatal(err)
	}
	room := 0
	finish := func(steamIDs ...string) string {
		t.Helper()
		room++
		id := fmt.Sprintf("DROPROOM%018d", room)
		if _, err := a.DB.Exec(ctx, `INSERT INTO match_rooms(id,host_id,title,map,status,load_status) VALUES($1,'server','Match','de_mirage','closed','complete')`, id); err != nil {
			t.Fatal(err)
		}
		for _, s := range steamIDs {
			if _, err := a.DB.Exec(ctx, `INSERT INTO match_room_players(match_id,steam_id,side) VALUES($1,$2,'ct')`, id, s); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	grant := func(matchID string) {
		t.Helper()
		tx, err := a.DB.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		players, err := matchDropPlayers(ctx, tx, matchID)
		if err == nil {
			err = grantSkinDrops(ctx, tx, matchID, players)
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	outcome := func(matchID, steamID string) string {
		t.Helper()
		var o string
		if err := a.DB.QueryRow(ctx, `SELECT outcome FROM skin_drop_rolls WHERE match_id=$1 AND steam_id=$2`, matchID, steamID).Scan(&o); err != nil {
			t.Fatal(err)
		}
		return o
	}
	first := finish(player, other)
	if _, err := a.DB.Exec(ctx, `INSERT INTO match_player_weapons(match_id,steam_id,weapon,kills,damage) VALUES($1,$2,'ak47',20,2500),($1,$2,'awp',5,600),($1,$2,'knife',1,100),($1,$3,'mp9',3,300)`, first, player, other); err != nil {
		t.Fatal(err)
	}

	// Unlucky: chance roll 99 is above 35.
	rolls = []int{99, 99}
	grant(first)
	if outcome(first, player) != "unlucky" || outcome(first, other) != "unlucky" {
		t.Fatal("expected unlucky rolls")
	}
	grant(first) // a result is never rolled twice
	var count int
	if err := a.DB.QueryRow(ctx, `SELECT count(*) FROM skin_drop_rolls`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("rolls: %d %v", count, err)
	}

	// Four unlucky matches guarantee the fifth, which drops for the AWP: the
	// player owns an AK skin and the knife has no gun finishes.
	for range 3 {
		rolls = []int{99}
		grant(finish(player))
	}
	fifth := finish(player)
	rolls = []int{99, 0, 0, 0}
	grant(fifth)
	if outcome(fifth, player) != "dropped" {
		t.Fatalf("guarantee: %s", outcome(fifth, player))
	}
	var weapon, rarity string
	var seed, revision int
	if err := a.DB.QueryRow(ctx, `SELECT d.weapon,d.rarity,d.seed,i.loadout_revision FROM player_skin_drops d JOIN player_inventories i USING(steam_id) WHERE steam_id=$1`, player).Scan(&weapon, &rarity, &seed, &revision); err != nil {
		t.Fatal(err)
	}
	if weapon != "weapon_awp" || rarity != skins.MilSpec || revision != 8 {
		t.Fatalf("drop: %s %s seed %d revision %d", weapon, rarity, seed, revision)
	}

	// A player without an inventory row still gets one so the loadout can use the drop.
	rolls = []int{0}
	grant(finish(other))
	if err := a.DB.QueryRow(ctx, `SELECT d.weapon FROM player_skin_drops d JOIN player_inventories i USING(steam_id) WHERE steam_id=$1`, other).Scan(&weapon); err != nil || weapon != "weapon_mp9" {
		t.Fatalf("other drop: %s %v", weapon, err)
	}

	// The weekly limit stops drops without counting towards the guarantee.
	rules := DropRules{Enabled: true, Chance: 100, GuaranteeAfter: 4, WeeklyLimit: 1, Weights: map[string]int{skins.Consumer: 0, skins.Industrial: 0, skins.MilSpec: 1, skins.Restricted: 0, skins.Classified: 0, skins.Covert: 0}}
	call := func(method, path string, body any, want int) map[string]json.RawMessage {
		t.Helper()
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		res := httptest.NewRecorder()
		a.Handler().ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, res.Code, res.Body.String())
		}
		out := map[string]json.RawMessage{}
		_ = json.Unmarshal(res.Body.Bytes(), &out)
		return out
	}
	got := call("GET", "/api/skin-drops", nil, 200)
	var recent []SkinDrop
	if err := json.Unmarshal(got["recent"], &recent); err != nil || len(recent) != 2 || recent[0].Player != "Two" {
		t.Fatalf("recent: %s %v", got["recent"], err)
	}
	rules.Revision = 1
	call("PUT", "/api/skin-drops/rules", rules, 409)
	rules.Revision = 0
	bad := rules
	bad.Weights = map[string]int{skins.MilSpec: 0}
	call("PUT", "/api/skin-drops/rules", bad, 400)
	call("PUT", "/api/skin-drops/rules", rules, 200)
	limited := finish(player)
	grant(limited)
	if outcome(limited, player) != "limit" {
		t.Fatalf("limit: %s", outcome(limited, player))
	}

	// Disabled drops record the match without dropping.
	rules.Revision, rules.Enabled, rules.WeeklyLimit = 1, false, 0
	call("PUT", "/api/skin-drops/rules", rules, 200)
	off := finish(player)
	grant(off)
	if outcome(off, player) != "disabled" {
		t.Fatalf("disabled: %s", outcome(off, player))
	}

	// A player with a skin for every weapon is complete.
	rules.Revision, rules.Enabled = 2, true
	call("PUT", "/api/skin-drops/rules", rules, 200)
	all := []InventoryItem{}
	for i, w := range skins.Weapons() {
		all = append(all, InventoryItem{AssetID: fmt.Sprint(100 + i), Name: w, Kind: "weapon", Weapon: w})
	}
	items, _ = json.Marshal(all)
	if _, err := a.DB.Exec(ctx, `UPDATE player_inventories SET items=$2 WHERE steam_id=$1`, other, items); err != nil {
		t.Fatal(err)
	}
	full := finish(other)
	grant(full)
	if outcome(full, other) != "complete" {
		t.Fatalf("complete: %s", outcome(full, other))
	}

	// The drop is part of the inventory and can be chosen in the loadout.
	token := strings.Repeat("d", 52)
	if _, err := a.DB.Exec(ctx, `INSERT INTO player_sessions(token_hash,steam_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, digest(token), player); err != nil {
		t.Fatal(err)
	}
	inv, err := a.readInventory(ctx, player)
	if err != nil || len(inv.Drops) != 1 || !inv.Drops[0].Drop || inv.Drops[0].Seed == nil || inv.Drops[0].Weapon != "weapon_awp" || inv.Drops[0].Rarity != "Mil-Spec Grade" {
		t.Fatalf("inventory drops: %+v %v", inv.Drops, err)
	}
	body := fmt.Sprintf(`{"revision":%d,"team":"ct","slot":"weapon_awp","assetId":%q}`, inv.LoadoutRevision, inv.Drops[0].AssetID)
	req := httptest.NewRequest("PUT", "/api/player/loadout", strings.NewReader(body))
	req.Header.Set("Origin", a.Origin)
	req.AddCookie(&http.Cookie{Name: playerCookie, Value: token})
	res := httptest.NewRecorder()
	a.Handler().ServeHTTP(res, req)
	if res.Code != 200 {
		t.Fatalf("choose drop: %d %s", res.Code, res.Body.String())
	}
	if err = json.Unmarshal(res.Body.Bytes(), &inv); err != nil {
		t.Fatal(err)
	}
	chosen := false
	for _, e := range inv.Loadout {
		chosen = chosen || (e.Team == "ct" && e.Slot == "weapon_awp" && e.AssetID == inv.Drops[0].AssetID && e.Chosen)
	}
	if !chosen {
		t.Fatalf("loadout: %+v", inv.Loadout)
	}
}

func TestManualResultGrantsDrops(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	defer func(old func(int) int) { dropRandom = old }(dropRandom)
	dropRandom = func(int) int { return 0 }
	const player, bench = "76561198154367261", "76561198154367262"
	for _, q := range []string{
		`INSERT INTO hosts(id,name,address,port,token_hash) VALUES('server','Server','localhost',27015,'')`,
		`INSERT INTO players(steam_id) VALUES('` + player + `'),('` + bench + `')`,
		`INSERT INTO match_rooms(id,host_id,title,map,status,load_status) VALUES('MANUALDROPROOMABCDEFGHIJK','server','Match','de_mirage','closed','complete')`,
		`INSERT INTO match_room_players(match_id,steam_id,side) VALUES('MANUALDROPROOMABCDEFGHIJK','` + player + `','t'),('MANUALDROPROOMABCDEFGHIJK','` + bench + `','')`,
	} {
		if _, err := a.DB.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest("PATCH", "/api/matches/MANUALDROPROOMABCDEFGHIJK/result", strings.NewReader(`{"ct":13,"t":9,"revision":0}`))
	req.Header.Set("Authorization", "Bearer "+a.AdminToken)
	res := httptest.NewRecorder()
	a.Handler().ServeHTTP(res, req)
	if res.Code != 204 {
		t.Fatalf("result: %d %s", res.Code, res.Body.String())
	}
	var weapon string
	var drops int
	// Nobody has recorded weapon use, so the most popular weapon drops.
	if err := a.DB.QueryRow(ctx, `SELECT weapon,(SELECT count(*) FROM player_skin_drops) FROM player_skin_drops WHERE steam_id=$1`, player).Scan(&weapon, &drops); err != nil || weapon != "weapon_ak47" || drops != 1 {
		t.Fatalf("manual drop: %s %d %v", weapon, drops, err)
	}
}
