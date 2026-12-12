package control

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"clutchbase/internal/skins"

	"github.com/jackc/pgx/v5"
)

// steamInventoryEndpoint serves public CS2 inventories (app 730, context 2).
const steamInventoryEndpoint = "https://steamcommunity.com/inventory/"

const (
	inventoryPageSize  = 1000
	inventoryMaxPages  = 5
	inventoryPageBytes = 16 << 20
	inventoryCooldown  = 30 * time.Second
)

// Steam rate-limits inventory reads per server address; keep few in flight.
var inventoryFetches = make(chan struct{}, 2)

// InventoryItem is one weapon, knife or glove skin or agent from a Steam
// inventory.
type InventoryItem struct {
	AssetID     string `json:"assetId"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Weapon      string `json:"weapon,omitempty"`
	Exterior    string `json:"exterior,omitempty"`
	Rarity      string `json:"rarity,omitempty"`
	RarityColor string `json:"rarityColor,omitempty"`
	StatTrak    bool   `json:"statTrak,omitempty"`
	// Team limits an agent to "ct" or "t"; other items fit both teams.
	Team string `json:"team,omitempty"`
	// DefIndex and PaintKit are set when the name maps to exactly one finish.
	// A plain knife has a DefIndex and no PaintKit.
	DefIndex int `json:"defIndex,omitempty"`
	PaintKit int `json:"paintKit,omitempty"`
	// Drop marks a Clutchbase skin dropped after a match: 0.0 float with Seed.
	Drop bool `json:"drop,omitempty"`
	Seed *int `json:"seed,omitempty"`
	// DroppedAt is when a drop or gift arrived.
	DroppedAt *time.Time `json:"droppedAt,omitempty"`
	// Image is the Steam economy image path, served by /api/skin-images.
	Image string `json:"image,omitempty"`
}

type playerInventory struct {
	Status    string          `json:"status"`
	Items     []InventoryItem `json:"items"`
	Total     int             `json:"total"`
	ItemsAt   *time.Time      `json:"itemsAt"`
	CheckedAt *time.Time      `json:"checkedAt"`
	// SkinServers name the servers that apply this player's loadout.
	SkinServers []string `json:"skinServers"`
	// Drops are the player's Clutchbase skins from finished matches.
	Drops []InventoryItem `json:"drops"`
	// Loadout is the effective choice per slot and team, from Items and Drops.
	Loadout         []LoadoutEntry `json:"loadout"`
	LoadoutRevision int64          `json:"loadoutRevision"`
	// DropsSeenAt is when the player last looked at their drops.
	DropsSeenAt *time.Time `json:"dropsSeenAt"`
}

type steamTag struct {
	Category string `json:"category"`
	Internal string `json:"internal_name"`
	Name     string `json:"localized_tag_name"`
	Color    string `json:"color"`
}

type steamInventoryPage struct {
	Success     int    `json:"success"`
	MoreItems   int    `json:"more_items"`
	LastAssetID string `json:"last_assetid"`
	TotalCount  int    `json:"total_inventory_count"`
	Assets      []struct {
		AssetID    string `json:"assetid"`
		ClassID    string `json:"classid"`
		InstanceID string `json:"instanceid"`
	} `json:"assets"`
	Descriptions []struct {
		ClassID        string     `json:"classid"`
		InstanceID     string     `json:"instanceid"`
		Name           string     `json:"name"`
		MarketHashName string     `json:"market_hash_name"`
		IconURL        string     `json:"icon_url"`
		Tags           []steamTag `json:"tags"`
	} `json:"descriptions"`
}

var (
	assetIDPattern    = regexp.MustCompile(`^[0-9]{1,20}$`)
	weaponClass       = regexp.MustCompile(`^weapon_[a-z0-9_]{1,40}$`)
	rarityColor       = regexp.MustCompile(`^[0-9a-fA-F]{6}$`)
	errPrivate        = errors.New("inventory is private")
	inventoryKinds    = map[string]string{"CSGO_Type_Pistol": "weapon", "CSGO_Type_SMG": "weapon", "CSGO_Type_Rifle": "weapon", "CSGO_Type_SniperRifle": "weapon", "CSGO_Type_Shotgun": "weapon", "CSGO_Type_Machinegun": "weapon", "CSGO_Type_Knife": "knife", "Type_Hands": "gloves", "Type_CustomPlayer": "agent"}
	inventoryKindRank = map[string]int{"knife": 0, "gloves": 1, "agent": 2, "weapon": 3}
)

func inventoryText(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || utf8.RuneCountInString(value) > 128 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return ""
	}
	return value
}

// parseInventoryPage keeps weapon, knife and glove skins and agents and drops anything it
// cannot validate; the rest of the inventory is never stored.
func parseInventoryPage(page steamInventoryPage) []InventoryItem {
	type key struct{ class, instance string }
	described := map[key]InventoryItem{}
	for _, d := range page.Descriptions {
		item := InventoryItem{Name: inventoryText(cmp.Or(d.MarketHashName, d.Name))}
		if skins.ValidImage(d.IconURL) {
			item.Image = d.IconURL
		}
		for _, tag := range d.Tags {
			switch tag.Category {
			case "Type":
				item.Kind = inventoryKinds[tag.Internal]
			case "Weapon":
				if weaponClass.MatchString(tag.Internal) {
					item.Weapon = tag.Internal
				}
			case "Exterior":
				item.Exterior = inventoryText(tag.Name)
			case "Rarity":
				item.Rarity = inventoryText(tag.Name)
				if rarityColor.MatchString(tag.Color) {
					item.RarityColor = strings.ToLower(tag.Color)
				}
			case "Quality":
				item.StatTrak = tag.Internal == "strange"
			}
		}
		if item.Kind == "" || item.Name == "" || (item.Kind != "gloves" && item.Kind != "agent" && item.Weapon == "") {
			continue
		}
		if item.Kind == "agent" {
			// Agents have no exterior; the table gives the team and model.
			if agent, ok := skins.AgentByName(item.Name); ok {
				item.DefIndex, item.Team = agent.DefIndex, agent.Team
			}
			described[key{d.ClassID, d.InstanceID}] = item
			continue
		}
		// Gloves carry no weapon tag; otherwise the table must agree with Steam.
		if kit, ok := skins.Lookup(item.Name, item.Exterior); ok && (item.Kind == "gloves" || kit.Weapon == item.Weapon) {
			item.Weapon, item.DefIndex, item.PaintKit = kit.Weapon, kit.DefIndex, kit.Paint
		} else if def, ok := skins.DefIndex(item.Weapon); ok && item.Kind == "knife" && !strings.Contains(item.Name, " | ") {
			item.DefIndex = def // A plain knife such as "★ Karambit".
		}
		described[key{d.ClassID, d.InstanceID}] = item
	}
	items := []InventoryItem{}
	for _, asset := range page.Assets {
		item, ok := described[key{asset.ClassID, asset.InstanceID}]
		if !ok || !assetIDPattern.MatchString(asset.AssetID) {
			continue
		}
		item.AssetID = asset.AssetID
		items = append(items, item)
	}
	return items
}

func (a *API) fetchInventory(ctx context.Context, steamID string) ([]InventoryItem, int, error) {
	client := a.SteamClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	items, total, start := []InventoryItem{}, 0, ""
	for range inventoryMaxPages {
		query := url.Values{"l": {"english"}, "count": {"1000"}}
		if start != "" {
			query.Set("start_assetid", start)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, steamInventoryEndpoint+steamID+"/730/2?"+query.Encode(), nil)
		if err != nil {
			return nil, 0, err
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, 0, err
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, inventoryPageBytes+1))
		res.Body.Close()
		switch {
		case err != nil:
			return nil, 0, err
		case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusUnauthorized:
			return nil, 0, errPrivate
		case res.StatusCode != http.StatusOK || len(body) > inventoryPageBytes:
			return nil, 0, errors.New("unexpected Steam response")
		}
		var page steamInventoryPage
		if err = json.Unmarshal(body, &page); err != nil || page.Success != 1 {
			return nil, 0, errors.New("unexpected Steam response")
		}
		total = page.TotalCount
		items = append(items, parseInventoryPage(page)...)
		if page.MoreItems != 1 || !assetIDPattern.MatchString(page.LastAssetID) || page.LastAssetID == start {
			break
		}
		start = page.LastAssetID
	}
	slices.SortStableFunc(items, func(x, y InventoryItem) int {
		return cmp.Or(cmp.Compare(inventoryKindRank[x.Kind], inventoryKindRank[y.Kind]), strings.Compare(x.Name, y.Name), strings.Compare(x.AssetID, y.AssetID))
	})
	return items, total, nil
}

func (a *API) readInventory(ctx context.Context, steamID string) (playerInventory, error) {
	inv := playerInventory{Items: []InventoryItem{}, Drops: []InventoryItem{}, Loadout: []LoadoutEntry{}, SkinServers: []string{}}
	var raw, chosen []byte
	tx, err := a.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return inv, err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, `SELECT status,items,total,items_at,checked_at,loadout_revision,drops_seen_at,
		COALESCE((SELECT jsonb_agg(jsonb_build_object('team',team,'slot',slot,'assetId',asset_id)) FROM player_loadouts l WHERE l.steam_id=i.steam_id),'[]')
		FROM player_inventories i WHERE steam_id=$1`, steamID).Scan(&inv.Status, &raw, &inv.Total, &inv.ItemsAt, &inv.CheckedAt, &inv.LoadoutRevision, &inv.DropsSeenAt, &chosen)
	if errors.Is(err, pgx.ErrNoRows) {
		return inv, nil
	}
	if err != nil {
		return inv, err
	}
	var choices []loadoutChoice
	if err = json.Unmarshal(raw, &inv.Items); err != nil {
		return inv, err
	}
	for i, item := range inv.Items {
		if item.Image == "" { // Read before images were kept.
			inv.Items[i].Image = skins.ImageFor(item.Name, item.Exterior)
		}
	}
	if err = json.Unmarshal(chosen, &choices); err != nil {
		return inv, err
	}
	if inv.Drops, err = dropItems(ctx, tx, steamID); err != nil {
		return inv, err
	}
	rows, err := tx.Query(ctx, `SELECT name FROM hosts WHERE skins_enabled AND removed_at IS NULL AND (whitelist IS NULL OR cardinality(whitelist)=0 OR $1=ANY(whitelist)) ORDER BY name,id`, steamID)
	if err != nil {
		return inv, err
	}
	if inv.SkinServers, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return inv, err
	}
	if inv.SkinServers == nil {
		inv.SkinServers = []string{}
	}
	inv.Loadout = effectiveLoadout(loadoutItems(inv.Items, inv.Drops), choices)
	return inv, nil
}

func (a *API) playerInventory(w http.ResponseWriter, r *http.Request) {
	p, err := a.session(r.Context(), r)
	if errors.Is(err, errNoSession) {
		fail(w, 401, "Sign in with Steam")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	inv, err := a.readInventory(r.Context(), p.SteamID)
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, inv)
}

// refreshPlayerInventory reads the signed-in player's own inventory from Steam.
// The claim keeps one refresh per player per cooldown, even across API replicas.
func (a *API) refreshPlayerInventory(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requirePlayerMutation(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	tag, err := a.DB.Exec(ctx, `INSERT INTO player_inventories(steam_id) VALUES($1)
		ON CONFLICT(steam_id) DO UPDATE SET refresh_started_at=now()
		WHERE player_inventories.refresh_started_at<now()-make_interval(secs=>$2)`, p.SteamID, inventoryCooldown.Seconds())
	if err != nil {
		internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 429, "Wait a moment before refreshing your inventory again")
		return
	}
	select {
	case inventoryFetches <- struct{}{}:
		defer func() { <-inventoryFetches }()
	case <-ctx.Done():
		return
	}
	// Finish within the browser's 10 second request timeout.
	fetchCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	items, total, err := a.fetchInventory(fetchCtx, p.SteamID)
	cancel()
	switch {
	case errors.Is(err, errPrivate):
		// A private inventory withdraws what was read before.
		_, err = a.DB.Exec(ctx, `UPDATE player_inventories SET status='private',items='[]',total=0,items_at=NULL,checked_at=now(),loadout_revision=loadout_revision+1 WHERE steam_id=$1`, p.SteamID)
	case err != nil:
		_, err = a.DB.Exec(ctx, `UPDATE player_inventories SET status='unavailable',checked_at=now() WHERE steam_id=$1`, p.SteamID)
	default:
		var raw []byte
		if raw, err = json.Marshal(items); err == nil {
			_, err = a.DB.Exec(ctx, `UPDATE player_inventories SET status='public',items=$2,total=$3,items_at=now(),checked_at=now(),loadout_revision=loadout_revision+1 WHERE steam_id=$1`, p.SteamID, raw, max(total, 0))
		}
	}
	if err != nil {
		internal(w, err)
		return
	}
	inv, err := a.readInventory(ctx, p.SteamID)
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, inv)
}
