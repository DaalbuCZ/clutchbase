// Command gen builds paintkits.json, finishes.json, specials.json, agents.json and images.json from
// ByMykel/CSGO-API's skins.json and agents.json (MIT):
//
//	go run ./internal/skins/gen path/to/skins.json path/to/agents.json internal/skins
//
// Names that map to more than one paint kit (Doppler phases, re-released knife
// finishes) are left out, because an inventory name alone cannot tell them apart.
package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"clutchbase/internal/skins"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: gen skins.json agents.json outdir")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var source []struct {
		Name   string `json:"name"`
		Weapon struct {
			ID       string `json:"id"`
			WeaponID int    `json:"weapon_id"`
		} `json:"weapon"`
		PaintIndex *string `json:"paint_index"`
		Phase      string  `json:"phase"`
		Category   *struct {
			ID string `json:"id"`
		} `json:"category"`
		Rarity struct {
			ID string `json:"id"`
		} `json:"rarity"`
		Image string `json:"image"`
	}
	if err = json.Unmarshal(data, &source); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	kits := map[string]skins.PaintKit{}
	ambiguous := map[string]bool{}
	finishes := []skins.Finish{}
	seen := map[[2]int]bool{}
	for _, s := range source {
		if s.PaintIndex == nil {
			continue
		}
		paint, err := strconv.Atoi(*s.PaintIndex)
		kit := skins.PaintKit{Weapon: s.Weapon.ID, DefIndex: s.Weapon.WeaponID, Paint: paint}
		if err != nil || !kit.Valid() || s.Name == "" {
			continue
		}
		if old, ok := kits[s.Name]; ok && old != kit {
			ambiguous[s.Name] = true
		}
		kits[s.Name] = kit
		rarity := gunRarities[strings.TrimSuffix(strings.TrimPrefix(s.Rarity.ID, "rarity_"), "_weapon")]
		if s.Category != nil && gunCategories[s.Category.ID] && rarity != "" && !seen[[2]int{kit.DefIndex, kit.Paint}] {
			seen[[2]int{kit.DefIndex, kit.Paint}] = true
			addImage(s.Name, s.Image)
			finishes = append(finishes, skins.Finish{Name: s.Name, PaintKit: kit, Rarity: rarity})
		}
	}
	for name := range ambiguous {
		delete(kits, name)
	}
	names := make([]string, 0, len(kits))
	for name := range kits {
		names = append(names, name)
	}
	slices.Sort(names)
	var out strings.Builder
	out.WriteString("{\n")
	for i, name := range names {
		key, _ := json.Marshal(name)
		value, _ := json.Marshal(kits[name])
		out.WriteString(string(key) + ":" + string(value) + separator(i, len(names)) + "\n")
	}
	out.WriteString("}\n")
	write(filepath.Join(os.Args[3], "paintkits.json"), out.String())

	slices.SortFunc(finishes, func(a, b skins.Finish) int { return strings.Compare(a.Name, b.Name) })
	out.Reset()
	out.WriteString("[\n")
	for i, f := range finishes {
		value, _ := json.Marshal(f)
		out.WriteString(string(value) + separator(i, len(finishes)) + "\n")
	}
	out.WriteString("]\n")
	write(filepath.Join(os.Args[3], "finishes.json"), out.String())

	// Knives and gloves that can drop or be given, plain knives with paint 0.
	classes := map[int]string{}
	for _, s := range source {
		if (strings.HasPrefix(s.Weapon.ID, "weapon_") || strings.HasSuffix(s.Weapon.ID, "_gloves") || s.Weapon.ID == "leather_handwraps") && s.Weapon.WeaponID > 0 {
			classes[s.Weapon.WeaponID] = s.Weapon.ID
		}
	}
	specials := []skins.Finish{}
	seenSpecial := map[[2]int]bool{}
	for _, s := range source {
		kind := specialCategories[categoryID(s.Category)]
		if kind == "" || s.Name == "" {
			continue
		}
		paint := 0
		if s.PaintIndex != nil {
			if paint, err = strconv.Atoi(*s.PaintIndex); err != nil || paint < 1 {
				continue
			}
		} else if kind != skins.Knife {
			continue
		}
		name := s.Name
		if s.Phase != "" {
			name += " (" + s.Phase + ")"
		}
		f := skins.Finish{Name: name, PaintKit: skins.PaintKit{Weapon: classes[s.Weapon.WeaponID], DefIndex: s.Weapon.WeaponID, Paint: paint}, Rarity: kind}
		if f.Weapon == "" || seenSpecial[[2]int{f.DefIndex, f.Paint}] || !f.ValidSpecial() {
			continue
		}
		addImage(name, s.Image)
		seenSpecial[[2]int{f.DefIndex, f.Paint}] = true
		specials = append(specials, f)
	}
	slices.SortFunc(specials, func(a, b skins.Finish) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), cmp.Compare(a.Paint, b.Paint))
	})
	specials = slices.CompactFunc(specials, func(a, b skins.Finish) bool { return a.Name == b.Name })
	out.Reset()
	out.WriteString("[\n")
	for i, f := range specials {
		value, _ := json.Marshal(f)
		out.WriteString(string(value) + separator(i, len(specials)) + "\n")
	}
	out.WriteString("]\n")
	write(filepath.Join(os.Args[3], "specials.json"), out.String())
	writeAgents(os.Args[2], filepath.Join(os.Args[3], "agents.json"))
	writeImages(filepath.Join(os.Args[3], "images.json"))
}

const imagePrefix = "https://community.akamai.steamstatic.com/economy/image/"

// images maps the name of every gun finish, knife, glove and agent to its
// Steam economy image path.
var images = map[string]string{}

func addImage(name, url string) {
	if hash, ok := strings.CutPrefix(url, imagePrefix); ok && skins.ValidImage(hash) {
		if _, seen := images[name]; !seen {
			images[name] = hash
		}
	}
}

func writeImages(path string) {
	names := make([]string, 0, len(images))
	for name := range images {
		names = append(names, name)
	}
	slices.Sort(names)
	var out strings.Builder
	out.WriteString("{\n")
	for i, name := range names {
		key, _ := json.Marshal(name)
		value, _ := json.Marshal(images[name])
		out.WriteString(string(key) + ":" + string(value) + separator(i, len(names)) + "\n")
	}
	out.WriteString("}\n")
	write(path, out.String())
}

func writeAgents(source, path string) {
	data, err := os.ReadFile(source)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var list []struct {
		Name     string `json:"market_hash_name"`
		DefIndex string `json:"def_index"`
		Model    string `json:"model_player"`
		Team     struct {
			ID string `json:"id"`
		} `json:"team"`
		Image string `json:"image"`
	}
	if err = json.Unmarshal(data, &list); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	teams := map[string]string{"counter-terrorists": "ct", "terrorists": "t"}
	agents := []skins.Agent{}
	seen := map[string]int{}
	for _, a := range list {
		def, err := strconv.Atoi(a.DefIndex)
		agent := skins.Agent{Name: a.Name, DefIndex: def, Model: a.Model, Team: teams[a.Team.ID]}
		if err == nil && agent.Valid() {
			seen[a.Name]++
			agents = append(agents, agent)
			addImage(a.Name, a.Image)
		}
	}
	agents = slices.DeleteFunc(agents, func(a skins.Agent) bool { return seen[a.Name] > 1 })
	slices.SortFunc(agents, func(a, b skins.Agent) int { return strings.Compare(a.Name, b.Name) })
	var out strings.Builder
	out.WriteString("[\n")
	for i, a := range agents {
		value, _ := json.Marshal(a)
		out.WriteString(string(value) + separator(i, len(agents)) + "\n")
	}
	out.WriteString("]\n")
	write(path, out.String())
}

var specialCategories = map[string]string{"sfui_invpanel_filter_melee": skins.Knife, "sfui_invpanel_filter_gloves": skins.Gloves}

func categoryID(c *struct {
	ID string `json:"id"`
}) string {
	if c == nil {
		return ""
	}
	return c.ID
}

// Guns and the Zeus drop as gun skins; knives and gloves are specials.
var gunCategories = map[string]bool{
	"csgo_inventory_weapon_category_rifles":  true,
	"csgo_inventory_weapon_category_pistols": true,
	"csgo_inventory_weapon_category_smgs":    true,
	"csgo_inventory_weapon_category_heavy":   true,
	"loadoutslot_equipment":                  true,
}

var gunRarities = map[string]string{
	"common": skins.Consumer, "uncommon": skins.Industrial, "rare": skins.MilSpec,
	"mythical": skins.Restricted, "legendary": skins.Classified, "ancient": skins.Covert,
}

func separator(i, n int) string {
	if i == n-1 {
		return ""
	}
	return ","
}

func write(path, content string) {
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
