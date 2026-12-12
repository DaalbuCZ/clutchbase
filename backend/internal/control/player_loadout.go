package control

import (
	"cmp"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// LoadoutEntry is the skin a player uses in one slot for one team. AssetID ”
// means the default item. Chosen is false when the first inventory skin for the
// slot applies because the player has not chosen one, or their choice is gone.
type LoadoutEntry struct {
	Slot    string `json:"slot"`
	Label   string `json:"label"`
	Team    string `json:"team"`
	AssetID string `json:"assetId"`
	Chosen  bool   `json:"chosen"`
}

type loadoutChoice struct {
	Team    string `json:"team"`
	Slot    string `json:"slot"`
	AssetID string `json:"assetId"`
}

var loadoutTeams = []string{"ct", "t"}

// loadoutSlot is the slot an item fills: one knife, one pair of gloves, one
// agent and one skin per weapon class.
func loadoutSlot(item InventoryItem) string {
	if item.Kind == "knife" || item.Kind == "gloves" || item.Kind == "agent" {
		return item.Kind
	}
	return item.Weapon
}

// fitsTeam is false for an agent of the other side, or of an unknown one.
func fitsTeam(item InventoryItem, team string) bool {
	return item.Kind != "agent" || item.Team == team
}

func slotLabel(slot string, item InventoryItem) string {
	switch slot {
	case "knife":
		return "Knife"
	case "gloves":
		return "Gloves"
	case "agent":
		return "Agent"
	}
	name, _, _ := strings.Cut(item.Name, " | ")
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(name, "Souvenir "), "StatTrak™ "))
}

// loadoutItems orders Steam items and drops the way the loadout lists slots.
func loadoutItems(items, drops []InventoryItem) []InventoryItem {
	all := append(slices.Clone(items), drops...)
	slices.SortStableFunc(all, func(x, y InventoryItem) int {
		return cmp.Or(cmp.Compare(inventoryKindRank[x.Kind], inventoryKindRank[y.Kind]), strings.Compare(x.Name, y.Name), strings.Compare(x.AssetID, y.AssetID))
	})
	return all
}

// effectiveLoadout lists every slot the inventory can fill, in item order, for
// each team an item in the slot fits. Items are already sorted knife, gloves,
// agent, then weapons by name.
func effectiveLoadout(items []InventoryItem, choices []loadoutChoice) []LoadoutEntry {
	chosen := map[[2]string]string{}
	for _, c := range choices {
		chosen[[2]string{c.Team, c.Slot}] = c.AssetID
	}
	owned := map[[2]string]string{} // team and asset ID to slot
	first := map[[2]string]InventoryItem{}
	slots := []string{}
	for _, item := range items {
		slot := loadoutSlot(item)
		if !slices.Contains(slots, slot) {
			slots = append(slots, slot)
		}
		for _, team := range loadoutTeams {
			if !fitsTeam(item, team) {
				continue
			}
			owned[[2]string{team, item.AssetID}] = slot
			if _, ok := first[[2]string{team, slot}]; !ok {
				first[[2]string{team, slot}] = item
			}
		}
	}
	out := []LoadoutEntry{}
	for _, slot := range slots {
		for _, team := range loadoutTeams {
			item, ok := first[[2]string{team, slot}]
			if !ok {
				continue
			}
			entry := LoadoutEntry{Slot: slot, Label: slotLabel(slot, item), Team: team, AssetID: item.AssetID}
			if asset, ok := chosen[[2]string{team, slot}]; ok && (asset == "" || owned[[2]string{team, asset}] == slot) {
				entry.AssetID, entry.Chosen = asset, true
			}
			out = append(out, entry)
		}
	}
	return out
}

// setPlayerLoadout records the player's choice for one slot and team. A null
// assetId clears the choice; "" chooses the default item. The loadout revision
// rejects choices made against an older inventory or loadout.
func (a *API) setPlayerLoadout(w http.ResponseWriter, r *http.Request) {
	p, ok := a.requirePlayerMutation(w, r)
	if !ok {
		return
	}
	var in struct {
		Revision *int64  `json:"revision"`
		Team     string  `json:"team"`
		Slot     string  `json:"slot"`
		AssetID  *string `json:"assetId"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Revision == nil || (in.Team != "ct" && in.Team != "t") {
		fail(w, 400, "Revision and team are required")
		return
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var raw []byte
	var revision int64
	err = tx.QueryRow(ctx, `SELECT items,loadout_revision FROM player_inventories WHERE steam_id=$1 FOR UPDATE`, p.SteamID).Scan(&raw, &revision)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(w, 409, "Read your Steam inventory first")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if revision != *in.Revision {
		fail(w, 409, "Your inventory or loadout changed; review it and try again")
		return
	}
	var items []InventoryItem
	if err = json.Unmarshal(raw, &items); err != nil {
		internal(w, err)
		return
	}
	drops, err := dropItems(ctx, tx, p.SteamID)
	if err != nil {
		internal(w, err)
		return
	}
	items = append(items, drops...)
	slotOwned, assetOwned := false, in.AssetID == nil || *in.AssetID == ""
	for _, item := range items {
		if loadoutSlot(item) == in.Slot && fitsTeam(item, in.Team) {
			slotOwned = true
			assetOwned = assetOwned || item.AssetID == *in.AssetID
		}
	}
	if !slotOwned || !assetOwned {
		fail(w, 409, "That skin is not in your inventory for this slot")
		return
	}
	if in.AssetID == nil {
		_, err = tx.Exec(ctx, `DELETE FROM player_loadouts WHERE steam_id=$1 AND team=$2 AND slot=$3`, p.SteamID, in.Team, in.Slot)
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO player_loadouts(steam_id,team,slot,asset_id) VALUES($1,$2,$3,$4)
			ON CONFLICT(steam_id,team,slot) DO UPDATE SET asset_id=EXCLUDED.asset_id`, p.SteamID, in.Team, in.Slot, *in.AssetID)
	}
	if err == nil {
		_, err = tx.Exec(ctx, `UPDATE player_inventories SET loadout_revision=loadout_revision+1 WHERE steam_id=$1`, p.SteamID)
	}
	if err == nil {
		err = tx.Commit(ctx)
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
