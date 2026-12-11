package control

import (
	"cmp"
	"context"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"clutchbase/internal/protocol"
	"clutchbase/internal/skins"

	"github.com/jackc/pgx/v5"
)

// DropRules decide when a player who finished a match receives a skin. Drops
// are always 0.0 float and only for weapons the player has no skin for yet,
// chosen from the weapons they use most.
type DropRules struct {
	Enabled bool `json:"enabled"`
	// Chance is the percentage of finished matches that drop a skin.
	Chance int `json:"chance"`
	// GuaranteeAfter makes the next match drop after this many unlucky ones; 0 never guarantees.
	GuaranteeAfter int `json:"guaranteeAfter"`
	// WeeklyLimit caps drops per player in any 7 days; 0 is unlimited.
	WeeklyLimit int `json:"weeklyLimit"`
	// Weights are relative rarity odds keyed by skins.Rarities.
	Weights  map[string]int `json:"weights"`
	Revision int64          `json:"revision"`
}

// SkinDrop is a Clutchbase skin a player received after a match.
type SkinDrop struct {
	ID        string    `json:"id"`
	SteamID   string    `json:"steamId"`
	Player    string    `json:"player"`
	Name      string    `json:"name"`
	Rarity    string    `json:"rarity"`
	MatchID   *string   `json:"matchId"`
	DroppedAt time.Time `json:"droppedAt"`
}

const dropRulesColumns = `enabled,chance,guarantee_after,weekly_limit,weight_consumer,weight_industrial,weight_milspec,weight_restricted,weight_classified,weight_covert,revision`

func scanDropRules(row pgx.Row) (DropRules, error) {
	var r DropRules
	w := make([]int, len(skins.Rarities))
	err := row.Scan(&r.Enabled, &r.Chance, &r.GuaranteeAfter, &r.WeeklyLimit, &w[0], &w[1], &w[2], &w[3], &w[4], &w[5], &r.Revision)
	r.Weights = map[string]int{}
	for i, rarity := range skins.Rarities {
		r.Weights[rarity] = w[i]
	}
	return r, err
}

var rarityNames = map[string]string{
	skins.Consumer: "Consumer Grade", skins.Industrial: "Industrial Grade", skins.MilSpec: "Mil-Spec Grade",
	skins.Restricted: "Restricted", skins.Classified: "Classified", skins.Covert: "Covert",
}

// rarityColors match the colors Steam gives inventory rarities.
var rarityColors = map[string]string{
	skins.Consumer: "b0c3d9", skins.Industrial: "5e98d9", skins.MilSpec: "4b69ff",
	skins.Restricted: "8847ff", skins.Classified: "d32ce6", skins.Covert: "eb4b4b",
}

// popularWeapons ranks weapons for players with no recorded weapon use when
// nobody else has any either.
var popularWeapons = []string{"weapon_ak47", "weapon_m4a1_silencer", "weapon_awp", "weapon_m4a1", "weapon_deagle", "weapon_usp_silencer", "weapon_glock", "weapon_galilar", "weapon_famas", "weapon_mp9", "weapon_mac10", "weapon_p250", "weapon_ssg08", "weapon_tec9", "weapon_fiveseven", "weapon_hkp2000", "weapon_ump45", "weapon_aug", "weapon_sg556", "weapon_p90", "weapon_mp7", "weapon_cz75a", "weapon_elite", "weapon_xm1014", "weapon_mag7", "weapon_nova", "weapon_mp5sd", "weapon_bizon", "weapon_revolver", "weapon_sawedoff", "weapon_negev", "weapon_m249", "weapon_scar20", "weapon_g3sg1", "weapon_taser"}

// dropRandom returns a number in [0,n). Tests replace it.
var dropRandom = func(n int) int { return rand.IntN(n) }

type weaponUse struct {
	weapon string
	score  int
}

// skinWeaponClass maps a player_death weapon name to a weapon class that has skins.
func skinWeaponClass(name string) string {
	class := "weapon_" + name
	if len(skins.Finishes(class)) == 0 {
		return ""
	}
	return class
}

// weaponUsage ranks weapon classes by damage plus 100 per kill, for one player
// or for everybody when steamID is empty.
func weaponUsage(ctx context.Context, tx pgx.Tx, steamID string) ([]weaponUse, error) {
	rows, err := tx.Query(ctx, `SELECT weapon,sum(kills)::int,sum(damage)::int FROM match_player_weapons WHERE $1='' OR steam_id=$1 GROUP BY weapon`, steamID)
	if err != nil {
		return nil, err
	}
	scores := map[string]int{}
	for rows.Next() {
		var weapon string
		var kills, damage int
		if err = rows.Scan(&weapon, &kills, &damage); err != nil {
			rows.Close()
			return nil, err
		}
		if class := skinWeaponClass(weapon); class != "" {
			scores[class] += damage + 100*kills
		}
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	out := []weaponUse{}
	for weapon, score := range scores {
		out = append(out, weaponUse{weapon, score})
	}
	slices.SortFunc(out, func(a, b weaponUse) int {
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.weapon, b.weapon))
	})
	return out, nil
}

// ownedWeapons are the weapon classes a player already has a skin for, from
// their Steam inventory or earlier drops.
func ownedWeapons(ctx context.Context, tx pgx.Tx, steamID string) (map[string]bool, error) {
	owned := map[string]bool{}
	rows, err := tx.Query(ctx, `SELECT item->>'weapon' FROM player_inventories, jsonb_array_elements(items) item WHERE steam_id=$1 AND item->>'kind'='weapon'
		UNION SELECT weapon FROM player_skin_drops WHERE steam_id=$1`, steamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var weapon *string
		if err = rows.Scan(&weapon); err != nil {
			return nil, err
		}
		if weapon != nil {
			owned[*weapon] = true
		}
	}
	return owned, rows.Err()
}

// dropCandidates are the three most used weapons the player has no skin for.
// Players without recorded use get what everybody uses most, and then the
// generally popular weapons. None means every weapon has a skin.
func dropCandidates(ctx context.Context, tx pgx.Tx, steamID string, owned map[string]bool) ([]weaponUse, error) {
	unowned := func(uses []weaponUse) []weaponUse {
		return slices.DeleteFunc(uses, func(u weaponUse) bool { return owned[u.weapon] })
	}
	candidates, err := weaponUsage(ctx, tx, steamID)
	if err != nil {
		return nil, err
	}
	candidates = unowned(candidates)
	if len(candidates) == 0 {
		if candidates, err = weaponUsage(ctx, tx, ""); err != nil {
			return nil, err
		}
		candidates = unowned(candidates)
	}
	if len(candidates) == 0 {
		for i, weapon := range popularWeapons {
			if !owned[weapon] && len(skins.Finishes(weapon)) > 0 {
				candidates = append(candidates, weaponUse{weapon, len(popularWeapons) - i})
			}
		}
	}
	return candidates[:min(3, len(candidates))], nil
}

// pickWeapon chooses a candidate weighted by use.
func pickWeapon(candidates []weaponUse) string {
	total := 0
	for _, c := range candidates {
		total += max(c.score, 1)
	}
	roll := dropRandom(total)
	for _, c := range candidates {
		if roll -= max(c.score, 1); roll < 0 {
			return c.weapon
		}
	}
	return candidates[0].weapon
}

// dropFinish rolls a rarity by the rule weights, moving to the nearest rarity
// the weapon has (lower first) when it has no finish of the rolled one.
func dropFinish(weapon string, weights map[string]int) (skins.Finish, bool) {
	byRarity := map[string][]skins.Finish{}
	for _, f := range skins.Finishes(weapon) {
		byRarity[f.Rarity] = append(byRarity[f.Rarity], f)
	}
	total := 0
	for _, r := range skins.Rarities {
		total += weights[r]
	}
	if total <= 0 || len(byRarity) == 0 {
		return skins.Finish{}, false
	}
	rolled, roll := 0, dropRandom(total)
	for i, r := range skins.Rarities {
		if roll -= weights[r]; roll < 0 {
			rolled = i
			break
		}
	}
	order := []int{rolled}
	for d := 1; d < len(skins.Rarities); d++ {
		order = append(order, rolled-d, rolled+d)
	}
	for _, enabledOnly := range []bool{true, false} {
		for _, i := range order {
			if i < 0 || i >= len(skins.Rarities) {
				continue
			}
			r := skins.Rarities[i]
			if pool := byRarity[r]; len(pool) > 0 && (!enabledOnly || weights[r] > 0) {
				return pool[dropRandom(len(pool))], true
			}
		}
	}
	return skins.Finish{}, false
}

// grantSkinDrops decides, once per player, whether finishing this match drops
// a skin. The caller holds the match room row lock.
func grantSkinDrops(ctx context.Context, tx pgx.Tx, matchID string, steamIDs []string) error {
	rules, err := scanDropRules(tx.QueryRow(ctx, `SELECT `+dropRulesColumns+` FROM skin_drop_rules`))
	if err != nil {
		return err
	}
	steamIDs = slices.Clone(steamIDs)
	slices.Sort(steamIDs)
	for _, steamID := range slices.Compact(steamIDs) {
		var rolled bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM skin_drop_rolls WHERE match_id=$1 AND steam_id=$2)`, matchID, steamID).Scan(&rolled); err != nil {
			return err
		}
		if rolled {
			continue
		}
		outcome, finish := "disabled", skins.Finish{}
		if rules.Enabled {
			outcome, finish, err = rollSkinDrop(ctx, tx, steamID, rules)
			if err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `INSERT INTO skin_drop_rolls(match_id,steam_id,outcome) VALUES($1,$2,$3)`, matchID, steamID, outcome); err != nil {
			return err
		}
		if outcome != "dropped" {
			continue
		}
		if _, err = tx.Exec(ctx, `INSERT INTO player_skin_drops(steam_id,match_id,weapon,def_index,paint,name,rarity,seed) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`,
			steamID, matchID, finish.Weapon, finish.DefIndex, finish.Paint, finish.Name, finish.Rarity, dropRandom(1001)); err != nil {
			return err
		}
		// The loadout gains a choice; an open loadout editor must refresh first.
		if _, err = tx.Exec(ctx, `INSERT INTO player_inventories(steam_id,refresh_started_at,loadout_revision) VALUES($1,'-infinity',1)
			ON CONFLICT(steam_id) DO UPDATE SET loadout_revision=player_inventories.loadout_revision+1`, steamID); err != nil {
			return err
		}
	}
	return nil
}

func rollSkinDrop(ctx context.Context, tx pgx.Tx, steamID string, rules DropRules) (string, skins.Finish, error) {
	var recent, unlucky int
	err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM player_skin_drops WHERE steam_id=$1 AND dropped_at>now()-interval '7 days')::int,
		(SELECT count(*) FROM skin_drop_rolls WHERE steam_id=$1 AND outcome='unlucky' AND rolled_at>COALESCE((SELECT max(rolled_at) FROM skin_drop_rolls WHERE steam_id=$1 AND outcome='dropped'),'-infinity'))::int`,
		steamID).Scan(&recent, &unlucky)
	if err != nil {
		return "", skins.Finish{}, err
	}
	if rules.WeeklyLimit > 0 && recent >= rules.WeeklyLimit {
		return "limit", skins.Finish{}, nil
	}
	owned, err := ownedWeapons(ctx, tx, steamID)
	if err != nil {
		return "", skins.Finish{}, err
	}
	candidates, err := dropCandidates(ctx, tx, steamID, owned)
	if err != nil {
		return "", skins.Finish{}, err
	}
	if len(candidates) == 0 {
		return "complete", skins.Finish{}, nil
	}
	if !(rules.GuaranteeAfter > 0 && unlucky >= rules.GuaranteeAfter) && dropRandom(100) >= rules.Chance {
		return "unlucky", skins.Finish{}, nil
	}
	finish, ok := dropFinish(pickWeapon(candidates), rules.Weights)
	if !ok {
		return "complete", skins.Finish{}, nil
	}
	return "dropped", finish, nil
}

// matchDropPlayers are the players who finished the match: those the server
// reported at the end, or everybody on a side when it reported nobody.
func matchDropPlayers(ctx context.Context, tx pgx.Tx, matchID string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT steam_id FROM match_room_players WHERE match_id=$1 AND side<>''
		AND (reported_kills IS NOT NULL OR NOT EXISTS (SELECT 1 FROM match_room_players WHERE match_id=$1 AND reported_kills IS NOT NULL))`, matchID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// recordWeaponStats stores per-weapon statistics from an accepted result.
func recordWeaponStats(ctx context.Context, tx pgx.Tx, matchID string, players []protocol.ReportedPlayer) error {
	for _, p := range players {
		for _, w := range p.Weapons {
			if _, err := tx.Exec(ctx, `INSERT INTO match_player_weapons(match_id,steam_id,weapon,kills,damage) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
				matchID, p.SteamID, w.Weapon, w.Kills, w.Damage); err != nil {
				return err
			}
		}
	}
	return nil
}

// dropItems turns a player's drops into loadout items.
func dropItems(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, steamID string) ([]InventoryItem, error) {
	rows, err := q.Query(ctx, `SELECT id,weapon,def_index,paint,name,rarity,seed FROM player_skin_drops WHERE steam_id=$1 ORDER BY name,id`, steamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []InventoryItem{}
	for rows.Next() {
		var id int64
		var item InventoryItem
		var seed int
		if err = rows.Scan(&id, &item.Weapon, &item.DefIndex, &item.PaintKit, &item.Name, &item.Rarity, &seed); err != nil {
			return nil, err
		}
		item.AssetID, item.Kind, item.Exterior, item.Drop = "d"+strconv.FormatInt(id, 10), "weapon", "Factory New", true
		item.RarityColor, item.Rarity, item.Seed = rarityColors[item.Rarity], rarityNames[item.Rarity], &seed
		items = append(items, item)
	}
	return items, rows.Err()
}

func (a *API) skinDrops(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	tx, err := a.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	rules, err := scanDropRules(tx.QueryRow(ctx, `SELECT `+dropRulesColumns+` FROM skin_drop_rules`))
	if err != nil {
		internal(w, err)
		return
	}
	rows, err := tx.Query(ctx, `SELECT 'd'||d.id,d.steam_id,COALESCE(NULLIF(p.game_name,''),d.steam_id),d.name,d.rarity,d.match_id,d.dropped_at
		FROM player_skin_drops d JOIN players p ON p.steam_id=d.steam_id ORDER BY d.dropped_at DESC,d.id DESC LIMIT 50`)
	if err != nil {
		internal(w, err)
		return
	}
	recent, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SkinDrop, error) {
		var d SkinDrop
		err := row.Scan(&d.ID, &d.SteamID, &d.Player, &d.Name, &d.Rarity, &d.MatchID, &d.DroppedAt)
		return d, err
	})
	if err != nil {
		internal(w, err)
		return
	}
	respond(w, 200, map[string]any{"rules": rules, "recent": recent})
}

func (a *API) setSkinDropRules(w http.ResponseWriter, r *http.Request) {
	var in DropRules
	in.Revision = -1
	if !decode(w, r, &in) {
		return
	}
	total, valid := 0, in.Revision >= 0 && in.Chance >= 0 && in.Chance <= 100 && in.GuaranteeAfter >= 0 && in.GuaranteeAfter <= 50 && in.WeeklyLimit >= 0 && in.WeeklyLimit <= 50 && len(in.Weights) == len(skins.Rarities)
	for _, rarity := range skins.Rarities {
		weight, ok := in.Weights[rarity]
		valid = valid && ok && weight >= 0 && weight <= 10000
		total += weight
	}
	if !valid || total == 0 {
		fail(w, 400, "Chance is 0–100, the guarantee and weekly limit 0–50, and rarity weights 0–10000 with at least one above 0")
		return
	}
	weights := make([]any, len(skins.Rarities))
	for i, rarity := range skins.Rarities {
		weights[i] = in.Weights[rarity]
	}
	ctx := r.Context()
	tag, err := a.DB.Exec(ctx, `UPDATE skin_drop_rules SET enabled=$1,chance=$2,guarantee_after=$3,weekly_limit=$4,weight_consumer=$5,weight_industrial=$6,weight_milspec=$7,
		weight_restricted=$8,weight_classified=$9,weight_covert=$10,revision=revision+1 WHERE revision=$11`,
		append([]any{in.Enabled, in.Chance, in.GuaranteeAfter, in.WeeklyLimit}, append(weights, in.Revision)...)...)
	if err != nil {
		internal(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		fail(w, 409, "The drop rules changed; review them and try again")
		return
	}
	a.skinDrops(w, r)
}
