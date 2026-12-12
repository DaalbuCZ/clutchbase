package control

import (
	"cmp"
	"context"
	"maps"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"time"

	"clutchbase/internal/protocol"
	"clutchbase/internal/skins"

	"github.com/jackc/pgx/v5"
)

// DropRules decide when a player who finished a match receives a skin. Gun
// skins are always 0.0 float and only for weapons the player has no skin for
// yet, chosen from the weapons they use most. Knives, gloves and agents are
// rarer specials for types the player does not have yet.
type DropRules struct {
	Enabled bool `json:"enabled"`
	// Chance is the percentage of finished matches that drop a skin.
	Chance int `json:"chance"`
	// GuaranteeAfter makes the next match drop after this many unlucky ones; 0 never guarantees.
	GuaranteeAfter int `json:"guaranteeAfter"`
	// WeeklyLimit caps drops per player in any 7 days; 0 is unlimited.
	WeeklyLimit int `json:"weeklyLimit"`
	// Weights are relative odds keyed by skins.Rarities and skins.Specials.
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
	Gifted    bool      `json:"gifted"`
	DroppedAt time.Time `json:"droppedAt"`
	Image     string    `json:"image,omitempty"`
}

// dropKinds are the weight keys in roll order: gun rarities, then specials.
var dropKinds = append(slices.Clone(skins.Rarities), skins.Specials...)

const dropRulesColumns = `enabled,chance,guarantee_after,weekly_limit,weight_consumer,weight_industrial,weight_milspec,weight_restricted,weight_classified,weight_covert,weight_knife,weight_gloves,weight_agent,revision`

func scanDropRules(row pgx.Row) (DropRules, error) {
	var r DropRules
	w := make([]int, len(dropKinds))
	targets := []any{&r.Enabled, &r.Chance, &r.GuaranteeAfter, &r.WeeklyLimit}
	for i := range w {
		targets = append(targets, &w[i])
	}
	err := row.Scan(append(targets, &r.Revision)...)
	r.Weights = map[string]int{}
	for i, kind := range dropKinds {
		r.Weights[kind] = w[i]
	}
	return r, err
}

var rarityNames = map[string]string{
	skins.Consumer: "Consumer Grade", skins.Industrial: "Industrial Grade", skins.MilSpec: "Mil-Spec Grade",
	skins.Restricted: "Restricted", skins.Classified: "Classified", skins.Covert: "Covert",
	skins.Knife: "★ Covert", skins.Gloves: "★ Extraordinary", skins.AgentDrop: "Agent",
}

// rarityColors match the colors Steam gives inventory rarities.
var rarityColors = map[string]string{
	skins.Consumer: "b0c3d9", skins.Industrial: "5e98d9", skins.MilSpec: "4b69ff",
	skins.Restricted: "8847ff", skins.Classified: "d32ce6", skins.Covert: "eb4b4b",
	skins.Knife: "e4ae39", skins.Gloves: "e4ae39", skins.AgentDrop: "d32ce6",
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

// ownedWeapons are the weapon, knife and glove classes a player already has a
// skin for, and their agents by skins.Agent.Key, from their Steam inventory or
// earlier drops.
func ownedWeapons(ctx context.Context, tx pgx.Tx, steamID string) (map[string]bool, error) {
	owned := map[string]bool{}
	rows, err := tx.Query(ctx, `SELECT CASE WHEN item->>'kind'='agent' THEN 'agent_'||(item->>'defIndex') ELSE item->>'weapon' END
		FROM player_inventories, jsonb_array_elements(items) item WHERE steam_id=$1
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

// rollDropKind picks one of keys by its weight; "" when all weights are 0.
func rollDropKind(weights map[string]int, keys []string) string {
	total := 0
	for _, k := range keys {
		total += max(weights[k], 0)
	}
	if total <= 0 {
		return ""
	}
	roll := dropRandom(total)
	for _, k := range keys {
		if roll -= max(weights[k], 0); roll < 0 {
			return k
		}
	}
	return ""
}

// dropFinish rolls a gun rarity by the rule weights and picks a finish.
func dropFinish(weapon string, weights map[string]int) (skins.Finish, bool) {
	return finishOfRarity(weapon, rollDropKind(weights, skins.Rarities), weights)
}

// finishOfRarity picks a finish of the rolled rarity, moving to the nearest
// rarity the weapon has (lower first) when it has none of the rolled one.
func finishOfRarity(weapon, rarity string, weights map[string]int) (skins.Finish, bool) {
	byRarity := map[string][]skins.Finish{}
	for _, f := range skins.Finishes(weapon) {
		byRarity[f.Rarity] = append(byRarity[f.Rarity], f)
	}
	rolled := slices.Index(skins.Rarities, rarity)
	if rolled < 0 || len(byRarity) == 0 {
		return skins.Finish{}, false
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
		outcome, drop := "disabled", droppedItem{}
		if rules.Enabled {
			outcome, drop, err = rollSkinDrop(ctx, tx, steamID, rules)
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
		if err = storeDrop(ctx, tx, steamID, &matchID, drop, false); err != nil {
			return err
		}
	}
	return nil
}

// droppedItem is a gun skin, knife, gloves or agent about to be stored. Weapon
// is the per-player key: the weapon, knife or glove class, or the agent key.
type droppedItem struct {
	Kind     string
	Weapon   string
	DefIndex int
	Paint    int
	Name     string
	Rarity   string
}

// storeDrop records a drop or gift. A gift replaces an earlier drop for the
// same key, keeping its ID so a loadout choice follows it.
func storeDrop(ctx context.Context, tx pgx.Tx, steamID string, matchID *string, d droppedItem, gifted bool) error {
	seed := 0
	if d.Kind != skins.AgentDrop {
		seed = dropRandom(1001)
	}
	_, err := tx.Exec(ctx, `INSERT INTO player_skin_drops(steam_id,match_id,weapon,def_index,paint,name,rarity,seed,kind,gifted) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT(steam_id,weapon) DO UPDATE SET match_id=EXCLUDED.match_id,def_index=EXCLUDED.def_index,paint=EXCLUDED.paint,name=EXCLUDED.name,
		rarity=EXCLUDED.rarity,seed=EXCLUDED.seed,kind=EXCLUDED.kind,gifted=EXCLUDED.gifted,dropped_at=now()`,
		steamID, matchID, d.Weapon, d.DefIndex, d.Paint, d.Name, d.Rarity, seed, d.Kind, gifted)
	if err != nil {
		return err
	}
	// The loadout gains a choice; an open loadout editor must refresh first.
	_, err = tx.Exec(ctx, `INSERT INTO player_inventories(steam_id,refresh_started_at,loadout_revision,drops_seen_at) VALUES($1,'-infinity',1,'-infinity')
		ON CONFLICT(steam_id) DO UPDATE SET loadout_revision=player_inventories.loadout_revision+1`, steamID)
	return err
}

func gunDrop(f skins.Finish) droppedItem {
	return droppedItem{Kind: "weapon", Weapon: f.Weapon, DefIndex: f.DefIndex, Paint: f.Paint, Name: f.Name, Rarity: f.Rarity}
}

func specialDrop(f skins.Finish) droppedItem {
	return droppedItem{Kind: f.Rarity, Weapon: f.Weapon, DefIndex: f.DefIndex, Paint: f.Paint, Name: f.Name, Rarity: f.Rarity}
}

func agentDrop(a skins.Agent) droppedItem {
	return droppedItem{Kind: skins.AgentDrop, Weapon: a.Key(), DefIndex: a.DefIndex, Name: a.Name, Rarity: skins.AgentDrop}
}

// unownedSpecials lists the knives or gloves of every class the player has
// none of, or the agents they do not have.
func unownedSpecials(kind string, owned map[string]bool) []droppedItem {
	out := []droppedItem{}
	if kind == skins.AgentDrop {
		for _, a := range skins.Agents() {
			if !owned[a.Key()] {
				out = append(out, agentDrop(a))
			}
		}
		return out
	}
	for _, f := range skins.SpecialFinishes(kind) {
		if !owned[f.Weapon] {
			out = append(out, specialDrop(f))
		}
	}
	return out
}

// pickSpecial picks a class uniformly, then one of its finishes, so knife
// types with many finishes are not favoured.
func pickSpecial(pool []droppedItem) droppedItem {
	classes := []string{}
	for _, d := range pool {
		if !slices.Contains(classes, d.Weapon) {
			classes = append(classes, d.Weapon)
		}
	}
	class := classes[dropRandom(len(classes))]
	pool = slices.DeleteFunc(slices.Clone(pool), func(d droppedItem) bool { return d.Weapon != class })
	return pool[dropRandom(len(pool))]
}

func rollSkinDrop(ctx context.Context, tx pgx.Tx, steamID string, rules DropRules) (string, droppedItem, error) {
	var recent, unlucky int
	err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM player_skin_drops WHERE steam_id=$1 AND NOT gifted AND dropped_at>now()-interval '7 days')::int,
		(SELECT count(*) FROM skin_drop_rolls WHERE steam_id=$1 AND outcome='unlucky' AND rolled_at>COALESCE((SELECT max(rolled_at) FROM skin_drop_rolls WHERE steam_id=$1 AND outcome='dropped'),'-infinity'))::int`,
		steamID).Scan(&recent, &unlucky)
	if err != nil {
		return "", droppedItem{}, err
	}
	if rules.WeeklyLimit > 0 && recent >= rules.WeeklyLimit {
		return "limit", droppedItem{}, nil
	}
	owned, err := ownedWeapons(ctx, tx, steamID)
	if err != nil {
		return "", droppedItem{}, err
	}
	candidates, err := dropCandidates(ctx, tx, steamID, owned)
	if err != nil {
		return "", droppedItem{}, err
	}
	// Only what the player can still receive takes part in the roll.
	weights := maps.Clone(rules.Weights)
	if len(candidates) == 0 {
		for _, r := range skins.Rarities {
			weights[r] = 0
		}
	}
	pools := map[string][]droppedItem{}
	for _, kind := range skins.Specials {
		if weights[kind] > 0 {
			if pools[kind] = unownedSpecials(kind, owned); len(pools[kind]) == 0 {
				weights[kind] = 0
			}
		}
	}
	if !slices.ContainsFunc(dropKinds, func(k string) bool { return weights[k] > 0 }) {
		return "complete", droppedItem{}, nil
	}
	if !(rules.GuaranteeAfter > 0 && unlucky >= rules.GuaranteeAfter) && dropRandom(100) >= rules.Chance {
		return "unlucky", droppedItem{}, nil
	}
	weapon := ""
	if len(candidates) > 0 {
		weapon = pickWeapon(candidates)
	}
	kind := rollDropKind(weights, dropKinds)
	if pool := pools[kind]; len(pool) > 0 {
		return "dropped", pickSpecial(pool), nil
	}
	finish, ok := finishOfRarity(weapon, kind, weights)
	if !ok {
		return "complete", droppedItem{}, nil
	}
	return "dropped", gunDrop(finish), nil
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
	rows, err := q.Query(ctx, `SELECT id,kind,weapon,def_index,paint,name,rarity,seed,dropped_at FROM player_skin_drops WHERE steam_id=$1 ORDER BY name,id`, steamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []InventoryItem{}
	for rows.Next() {
		var d storedDrop
		if err = rows.Scan(&d.ID, &d.Kind, &d.Weapon, &d.DefIndex, &d.Paint, &d.Name, &d.Rarity, &d.Seed, &d.DroppedAt); err != nil {
			return nil, err
		}
		items = append(items, d.item())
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
	rows, err := tx.Query(ctx, `SELECT 'd'||d.id,d.steam_id,COALESCE(NULLIF(p.game_name,''),d.steam_id),d.name,d.rarity,d.match_id,d.gifted,d.dropped_at
		FROM player_skin_drops d JOIN players p ON p.steam_id=d.steam_id ORDER BY d.dropped_at DESC,d.id DESC LIMIT 50`)
	if err != nil {
		internal(w, err)
		return
	}
	recent, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SkinDrop, error) {
		var d SkinDrop
		err := row.Scan(&d.ID, &d.SteamID, &d.Player, &d.Name, &d.Rarity, &d.MatchID, &d.Gifted, &d.DroppedAt)
		d.Image = skins.Image(d.Name)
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
	total, valid := 0, in.Revision >= 0 && in.Chance >= 0 && in.Chance <= 100 && in.GuaranteeAfter >= 0 && in.GuaranteeAfter <= 50 && in.WeeklyLimit >= 0 && in.WeeklyLimit <= 50 && len(in.Weights) == len(dropKinds)
	for _, kind := range dropKinds {
		weight, ok := in.Weights[kind]
		valid = valid && ok && weight >= 0 && weight <= 10000
		if slices.Contains(skins.Rarities, kind) {
			total += weight
		}
	}
	if !valid || total == 0 {
		fail(w, 400, "Chance is 0–100, the guarantee and weekly limit 0–50, and weights 0–10000 with at least one gun rarity above 0")
		return
	}
	weights := make([]any, len(dropKinds))
	for i, kind := range dropKinds {
		weights[i] = in.Weights[kind]
	}
	ctx := r.Context()
	tag, err := a.DB.Exec(ctx, `UPDATE skin_drop_rules SET enabled=$1,chance=$2,guarantee_after=$3,weekly_limit=$4,weight_consumer=$5,weight_industrial=$6,weight_milspec=$7,
		weight_restricted=$8,weight_classified=$9,weight_covert=$10,weight_knife=$11,weight_gloves=$12,weight_agent=$13,revision=revision+1 WHERE revision=$14`,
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

// SkinCatalogue lists the names an administrator can give, per kind.
type SkinCatalogue struct {
	Knife  []string `json:"knife"`
	Gloves []string `json:"gloves"`
	Agent  []string `json:"agent"`
	Weapon []string `json:"weapon"`
}

var skinCatalogue = func() SkinCatalogue {
	c := SkinCatalogue{}
	for _, f := range skins.SpecialFinishes(skins.Knife) {
		c.Knife = append(c.Knife, f.Name)
	}
	for _, f := range skins.SpecialFinishes(skins.Gloves) {
		c.Gloves = append(c.Gloves, f.Name)
	}
	for _, a := range skins.Agents() {
		c.Agent = append(c.Agent, a.Name)
	}
	for _, f := range skins.AllFinishes() {
		c.Weapon = append(c.Weapon, f.Name)
	}
	return c
}()

func (a *API) skinCatalogue(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, skinCatalogue)
}

// catalogueItem finds a giftable item by kind and exact name.
func catalogueItem(kind, name string) (droppedItem, bool) {
	switch kind {
	case skins.Knife, skins.Gloves:
		for _, f := range skins.SpecialFinishes(kind) {
			if f.Name == name {
				return specialDrop(f), true
			}
		}
	case skins.AgentDrop:
		if a, ok := skins.AgentByName(name); ok {
			return agentDrop(a), true
		}
	case "weapon":
		for _, f := range skins.AllFinishes() {
			if f.Name == name {
				return gunDrop(f), true
			}
		}
	}
	return droppedItem{}, false
}

// giveSkin gives a player any gun skin, knife, gloves or agent as a 0.0 float
// drop. It replaces their earlier drop of the same weapon, knife or glove type,
// or agent, and does not count towards the weekly drop limit.
func (a *API) giveSkin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SteamID string `json:"steamId"`
		Kind    string `json:"kind"`
		Name    string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	item, ok := catalogueItem(in.Kind, in.Name)
	if !ok {
		fail(w, 400, "Choose a knife, gloves, agent or gun skin from the list")
		return
	}
	ctx := r.Context()
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM players WHERE steam_id=$1)`, in.SteamID).Scan(&exists); err != nil {
		internal(w, err)
		return
	}
	if !exists {
		fail(w, 404, "Player not found")
		return
	}
	if err = storeDrop(ctx, tx, in.SteamID, nil, item, true); err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		internal(w, err)
		return
	}
	a.skinDrops(w, r)
}
