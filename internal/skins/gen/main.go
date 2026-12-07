// Command gen builds paintkits.json from ByMykel/CSGO-API's skins.json (MIT):
//
//	go run ./internal/skins/gen path/to/skins.json > internal/skins/paintkits.json
//
// Names that map to more than one paint kit (Doppler phases, re-released knife
// finishes) are left out, because an inventory name alone cannot tell them apart.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"

	"clutchbase/internal/skins"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: gen skins.json")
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
	}
	if err = json.Unmarshal(data, &source); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	kits := map[string]skins.PaintKit{}
	ambiguous := map[string]bool{}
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
	}
	for name := range ambiguous {
		delete(kits, name)
	}
	names := make([]string, 0, len(kits))
	for name := range kits {
		names = append(names, name)
	}
	slices.Sort(names)
	fmt.Println("{")
	for i, name := range names {
		key, _ := json.Marshal(name)
		value, _ := json.Marshal(kits[name])
		sep := ","
		if i == len(names)-1 {
			sep = ""
		}
		fmt.Printf("%s:%s%s\n", key, value, sep)
	}
	fmt.Println("}")
}
