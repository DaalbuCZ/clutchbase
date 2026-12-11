package control

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"clutchbase/internal/protocol"

	"github.com/jackc/pgx/v5"
)

// exteriorWear stands in for the float of a Steam item, which the inventory
// does not reveal: a value inside each exterior's range.
var exteriorWear = map[string]float64{"Factory New": 0.03, "Minimal Wear": 0.1, "Field-Tested": 0.25, "Well-Worn": 0.41, "Battle-Scarred": 0.6}

type storedDrop struct {
	ID       int64  `json:"id"`
	Weapon   string `json:"weapon"`
	DefIndex int    `json:"def"`
	Paint    int    `json:"paint"`
	Name     string `json:"name"`
	Rarity   string `json:"rarity"`
	Seed     int    `json:"seed"`
}

func (d storedDrop) item() InventoryItem {
	seed := d.Seed
	return InventoryItem{AssetID: "d" + strconv.FormatInt(d.ID, 10), Name: d.Name, Kind: "weapon", Weapon: d.Weapon, Exterior: "Factory New",
		Rarity: rarityNames[d.Rarity], RarityColor: rarityColors[d.Rarity], DefIndex: d.DefIndex, PaintKit: d.Paint, Drop: true, Seed: &seed}
}

// loadoutPaints turns a player's effective loadout into gun finishes per team.
// Knives and gloves need a model change and are not applied.
func loadoutPaints(items []InventoryItem, loadout []LoadoutEntry) (ct, t []protocol.SkinPaint) {
	byAsset := map[string]InventoryItem{}
	for _, item := range items {
		byAsset[item.AssetID] = item
	}
	for _, entry := range loadout {
		item, ok := byAsset[entry.AssetID]
		if !ok || entry.AssetID == "" || item.Kind != "weapon" || item.DefIndex < 1 || item.PaintKit < 1 {
			continue
		}
		paint := protocol.SkinPaint{DefIndex: item.DefIndex, Paint: item.PaintKit, Wear: exteriorWear[item.Exterior]}
		if item.Drop {
			paint.Wear = 0
			if item.Seed != nil {
				paint.Seed = *item.Seed
			}
		}
		if entry.Team == "ct" {
			ct = append(ct, paint)
		} else {
			t = append(t, paint)
		}
	}
	tidy := func(paints []protocol.SkinPaint) []protocol.SkinPaint {
		slices.SortStableFunc(paints, func(a, b protocol.SkinPaint) int { return cmp.Compare(a.DefIndex, b.DefIndex) })
		paints = slices.CompactFunc(paints, func(a, b protocol.SkinPaint) bool { return a.DefIndex == b.DefIndex })
		return paints[:min(len(paints), protocol.MaxSkinsPerTeam)]
	}
	return tidy(ct), tidy(t)
}

// serverSkinSet is every loadout a skin-enabled server applies: the players on
// its whitelist, or everybody with skins when it has none.
func serverSkinSet(ctx context.Context, tx pgx.Tx, whitelist []string) (protocol.SkinSet, error) {
	if len(whitelist) == 0 {
		whitelist = nil
	}
	rows, err := tx.Query(ctx, `SELECT i.steam_id,i.items,
		COALESCE((SELECT jsonb_agg(jsonb_build_object('team',team,'slot',slot,'assetId',asset_id)) FROM player_loadouts l WHERE l.steam_id=i.steam_id),'[]'),
		COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'weapon',weapon,'def',def_index,'paint',paint,'name',name,'rarity',rarity,'seed',seed)) FROM player_skin_drops d WHERE d.steam_id=i.steam_id),'[]')
		FROM player_inventories i WHERE $1::text[] IS NULL OR i.steam_id=ANY($1) ORDER BY i.steam_id`, whitelist)
	if err != nil {
		return protocol.SkinSet{}, err
	}
	defer rows.Close()
	set := protocol.SkinSet{Players: []protocol.PlayerSkins{}}
	for rows.Next() {
		var steamID string
		var rawItems, rawChoices, rawDrops []byte
		if err = rows.Scan(&steamID, &rawItems, &rawChoices, &rawDrops); err != nil {
			return set, err
		}
		var items []InventoryItem
		var choices []loadoutChoice
		var drops []storedDrop
		if json.Unmarshal(rawItems, &items) != nil || json.Unmarshal(rawChoices, &choices) != nil || json.Unmarshal(rawDrops, &drops) != nil {
			continue
		}
		for _, d := range drops {
			items = append(items, d.item())
		}
		items = loadoutItems(items, nil)
		ct, t := loadoutPaints(items, effectiveLoadout(items, choices))
		if (len(ct) > 0 || len(t) > 0) && protocol.ValidateWhitelist([]string{steamID}) == nil && len(set.Players) < protocol.MaxSkinPlayers {
			set.Players = append(set.Players, protocol.PlayerSkins{SteamID: steamID, CT: ct, T: t})
		}
	}
	return set, rows.Err()
}

// cleanSkinsError keeps a plugin error printable and short.
func cleanSkinsError(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	if r := []rune(text); len(r) > 200 {
		text = string(r[:200])
	}
	return text
}

// setServerSkins turns skins on or off for one server. Turning them on accepts
// that Valve's server rules forbid it and the server's GSLT may be banned.
func (a *API) setServerSkins(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Revision *int64 `json:"revision"`
		Enabled  *bool  `json:"enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Revision == nil || in.Enabled == nil {
		fail(w, http.StatusBadRequest, "Server revision and enabled are required")
		return
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	h, err := lockHost(ctx, tx, r.PathValue("id"))
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, http.StatusNotFound, "Server not found")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if h.Revision != *in.Revision {
		fail(w, http.StatusConflict, "Server state changed; refresh and try again")
		return
	}
	if !h.Actions.ChangeSkins {
		fail(w, http.StatusConflict, "Connect a managed agent that supports skins first")
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE hosts SET skins_enabled=$2,skins_error='',revision=revision+1 WHERE id=$1`, h.ID, *in.Enabled); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
