package control

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"clutchbase/internal/skins"
)

var testPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89"

func TestSkinImagesAreServedOnlyForKnownItemsAndCached(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	var fetches atomic.Int32
	body := testPNG
	a.SteamClient = &http.Client{Transport: steamTransport(func(r *http.Request) (*http.Response, error) {
		fetches.Add(1)
		if !strings.HasPrefix(r.URL.String(), steamImageEndpoint) || !strings.HasSuffix(r.URL.Path, "/128fx128f") {
			t.Errorf("fetched %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Content-Type": {"image/png"}}}, nil
	})}
	get := func(path string, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body.String())
		}
		return w
	}
	// Unknown paths are never fetched.
	get("/api/skin-images/"+strings.Repeat("A", 40), 404)
	get("/api/skin-images/..%2F..%2Fetc", 404)
	get("/api/skin-images?name=Not+an+item", 404)
	if fetches.Load() != 0 {
		t.Fatal("fetched an unknown image")
	}
	redline := skins.Image("AK-47 | Redline")
	w := get("/api/skin-images/"+redline, 200)
	if w.Header().Get("Content-Type") != "image/png" || w.Body.String() != testPNG || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("image: %v", w.Header())
	}
	get("/api/skin-images?name="+url.QueryEscape("AK-47 | Redline"), 200)
	if fetches.Load() != 1 {
		t.Fatalf("%d fetches, want one cached fetch", fetches.Load())
	}
	// A Steam item's own image is allowed once it is in a stored inventory.
	const player = "76561198154367261"
	steamOnly := strings.Repeat("B", 60)
	get("/api/skin-images/"+steamOnly, 404)
	items, _ := json.Marshal([]InventoryItem{{AssetID: "1", Name: "★ Karambit | Doppler (Factory New)", Kind: "knife", Weapon: "weapon_knife_karambit", Image: steamOnly}})
	if _, err := a.DB.Exec(ctx, `INSERT INTO players(steam_id) VALUES($1)`, player); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO player_inventories(steam_id,status,items) VALUES($1,'public',$2)`, player, items); err != nil {
		t.Fatal(err)
	}
	// Steam answering with something other than an image is refused and not kept.
	body = "<html>error</html>"
	get("/api/skin-images/"+steamOnly, 502)
	body = testPNG
	get("/api/skin-images/"+steamOnly, 200)
	if fetches.Load() != 3 {
		t.Fatalf("%d fetches", fetches.Load())
	}
}

func TestNewDropsCountUntilSeen(t *testing.T) {
	a := integrationAPI(t)
	ctx := t.Context()
	const player = "76561198154367261"
	token := strings.Repeat("s", 52)
	if _, err := a.DB.Exec(ctx, `INSERT INTO players(steam_id,game_name) VALUES($1,'Ace')`, player); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO player_sessions(token_hash,steam_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, digest(token), player); err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, origin string, admin, session bool, want int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		if admin {
			req.Header.Set("Authorization", "Bearer "+a.AdminToken)
		}
		if session {
			req.AddCookie(&http.Cookie{Name: playerCookie, Value: token})
		}
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	count := func() int {
		var out struct{ Count int }
		json.Unmarshal(call("GET", "/api/player/drops/new", "", "", false, true, 200), &out)
		return out.Count
	}
	call("GET", "/api/player/drops/new", "", "", false, false, 401)
	if count() != 0 {
		t.Fatal("new drops before any")
	}
	call("POST", "/api/skin-drops/gifts", `{"steamId":"`+player+`","kind":"knife","name":"★ Karambit | Fade"}`, "", true, false, 200)
	if count() != 1 {
		t.Fatal("the first gift is not new")
	}
	call("POST", "/api/player/drops/seen", "", "https://attacker.invalid", false, true, 403)
	call("POST", "/api/player/drops/seen", "", a.Origin, false, true, 204)
	if count() != 0 {
		t.Fatal("seen drops still new")
	}
	// Administrators see the player's items with pictures; players cannot.
	call("GET", "/api/players/"+player+"/items", "", "", false, true, 401)
	call("GET", "/api/players/not-a-steam-id/items", "", "", true, false, 404)
	var items struct {
		Drops []InventoryItem
	}
	if err := json.Unmarshal(call("GET", "/api/players/"+player+"/items", "", "", true, false, 200), &items); err != nil || len(items.Drops) != 1 || items.Drops[0].Image != skins.Image("★ Karambit | Fade") || items.Drops[0].DroppedAt == nil {
		t.Fatalf("items: %+v %v", items, err)
	}
}
