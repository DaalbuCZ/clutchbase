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
	"time"
	"unicode"

	"clutchbase/internal/protocol"
	"clutchbase/internal/skins"

	"github.com/jackc/pgx/v5"
)

// exteriorWear stands in for the float of a Steam item, which the inventory
// does not reveal: a value inside each exterior's range.
var exteriorWear = map[string]float64{"Factory New": 0.03, "Minimal Wear": 0.1, "Field-Tested": 0.25, "Well-Worn": 0.41, "Battle-Scarred": 0.6}

type storedDrop struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Weapon   string `json:"weapon"`
	DefIndex int    `json:"def"`
	Paint    int    `json:"paint"`
	Name     string `json:"name"`
	Rarity   string `json:"rarity"`
	Seed     int    `json:"seed"`
	// DroppedAt is set where the drop list shows it.
	DroppedAt *time.Time `json:"at,omitempty"`
}

func (d storedDrop) item() InventoryItem {
	seed := d.Seed
	item := InventoryItem{AssetID: "d" + strconv.FormatInt(d.ID, 10), Name: d.Name, Kind: cmp.Or(d.Kind, "weapon"), Weapon: d.Weapon, Exterior: "Factory New",
		Rarity: rarityNames[d.Rarity], RarityColor: rarityColors[d.Rarity], DefIndex: d.DefIndex, PaintKit: d.Paint, Drop: true, Seed: &seed,
		DroppedAt: d.DroppedAt, Image: skins.Image(d.Name)}
	if item.Kind == skins.AgentDrop {
		item.Weapon, item.Exterior, item.Seed = "", "", nil
		if agent, ok := skins.AgentByName(d.Name); ok {
			item.Team = agent.Team
		}
	}
	return item
}

// loadoutSkins turns a player's effective loadout into what a server applies
// per team: gun finishes, the knife, gloves and agent model.
func loadoutSkins(steamID string, items []InventoryItem, loadout []LoadoutEntry) protocol.PlayerSkins {
	byAsset := map[string]InventoryItem{}
	for _, item := range items {
		byAsset[item.AssetID] = item
	}
	out := protocol.PlayerSkins{SteamID: steamID}
	for _, entry := range loadout {
		item, ok := byAsset[entry.AssetID]
		if !ok || entry.AssetID == "" || item.DefIndex < 1 || !fitsTeam(item, entry.Team) {
			continue
		}
		ct := entry.Team == "ct"
		paint := &protocol.SkinPaint{DefIndex: item.DefIndex, Paint: item.PaintKit, Wear: exteriorWear[item.Exterior]}
		if item.Drop {
			paint.Wear = 0
			if item.Seed != nil {
				paint.Seed = *item.Seed
			}
		}
		switch {
		case item.Kind == "weapon" && item.PaintKit > 0 && ct:
			out.CT = append(out.CT, *paint)
		case item.Kind == "weapon" && item.PaintKit > 0:
			out.T = append(out.T, *paint)
		case item.Kind == "knife" && ct:
			out.CTKnife = paint
		case item.Kind == "knife":
			out.TKnife = paint
		case item.Kind == "gloves" && item.PaintKit > 0 && ct:
			out.CTGloves = paint
		case item.Kind == "gloves" && item.PaintKit > 0:
			out.TGloves = paint
		case item.Kind == "agent":
			if agent, ok := skins.AgentByName(item.Name); ok && ct {
				out.CTAgent = agent.Model
			} else if ok {
				out.TAgent = agent.Model
			}
		}
	}
	tidy := func(paints []protocol.SkinPaint) []protocol.SkinPaint {
		slices.SortStableFunc(paints, func(a, b protocol.SkinPaint) int { return cmp.Compare(a.DefIndex, b.DefIndex) })
		paints = slices.CompactFunc(paints, func(a, b protocol.SkinPaint) bool { return a.DefIndex == b.DefIndex })
		return paints[:min(len(paints), protocol.MaxSkinsPerTeam)]
	}
	out.CT, out.T = tidy(out.CT), tidy(out.T)
	return out
}

// serverSkinSet is every loadout a skin-enabled server applies: the players on
// its whitelist, or everybody with skins when it has none.
func serverSkinSet(ctx context.Context, tx pgx.Tx, whitelist []string) (protocol.SkinSet, error) {
	if len(whitelist) == 0 {
		whitelist = nil
	}
	rows, err := tx.Query(ctx, `SELECT i.steam_id,i.items,
		COALESCE((SELECT jsonb_agg(jsonb_build_object('team',team,'slot',slot,'assetId',asset_id)) FROM player_loadouts l WHERE l.steam_id=i.steam_id),'[]'),
		COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'kind',kind,'weapon',weapon,'def',def_index,'paint',paint,'name',name,'rarity',rarity,'seed',seed)) FROM player_skin_drops d WHERE d.steam_id=i.steam_id),'[]')
		FROM player_inventories i WHERE $1::text[] IS NULL OR i.steam_id=ANY($1) ORDER BY i.steam_id`, whitelist) // Drops and gifts create the row.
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
		player := loadoutSkins(steamID, items, effectiveLoadout(items, choices))
		if !player.Empty() && protocol.ValidateWhitelist([]string{steamID}) == nil && len(set.Players) < protocol.MaxSkinPlayers {
			set.Players = append(set.Players, player)
		}
	}
	if err = rows.Err(); err != nil {
		return set, err
	}
	set.Drops, err = recentDrops(ctx, tx, whitelist)
	return set, err
}

// recentDrops are the drops and gifts of the last ten minutes, which a server
// announces in chat when the player is on it.
func recentDrops(ctx context.Context, tx pgx.Tx, whitelist []string) ([]protocol.SkinDrop, error) {
	rows, err := tx.Query(ctx, `SELECT id,floor(extract(epoch FROM dropped_at))::bigint,steam_id,name,rarity,gifted FROM player_skin_drops
		WHERE dropped_at>now()-interval '10 minutes' AND ($1::text[] IS NULL OR steam_id=ANY($1)) ORDER BY dropped_at DESC,id DESC LIMIT $2`, whitelist, protocol.MaxSkinDrops)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var drops []protocol.SkinDrop
	for rows.Next() {
		var d protocol.SkinDrop
		if err = rows.Scan(&d.ID, &d.At, &d.SteamID, &d.Name, &d.Rarity, &d.Gift); err != nil {
			return nil, err
		}
		if (&protocol.SkinSet{Drops: []protocol.SkinDrop{d}}).Valid() {
			drops = append(drops, d)
		}
	}
	slices.Reverse(drops)
	return drops, rows.Err()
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
