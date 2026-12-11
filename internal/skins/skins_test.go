package skins

import (
	"slices"
	"testing"
)

func TestLookup(t *testing.T) {
	cases := []struct {
		name, exterior string
		want           PaintKit
		ok             bool
	}{
		{"AK-47 | Redline (Field-Tested)", "Field-Tested", PaintKit{"weapon_ak47", 7, 282}, true},
		{"StatTrak™ AK-47 | Redline (Minimal Wear)", "Minimal Wear", PaintKit{"weapon_ak47", 7, 282}, true},
		{"★ StatTrak™ Karambit | Fade (Factory New)", "Factory New", PaintKit{"weapon_knife_karambit", 507, 38}, true},
		{"★ Sport Gloves | Vice (Minimal Wear)", "Minimal Wear", PaintKit{"sporty_gloves", 5030, 10048}, true},
		{"★ Karambit | Doppler (Factory New)", "Factory New", PaintKit{}, false}, // phases share the name
		{"Recoil Case", "", PaintKit{}, false},
	}
	for _, c := range cases {
		got, ok := Lookup(c.name, c.exterior)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s: %+v %v", c.name, got, ok)
		}
	}
}

func TestFinishes(t *testing.T) {
	ak := Finishes("weapon_ak47")
	found := false
	for _, f := range ak {
		if f.Weapon != "weapon_ak47" || !f.Valid() || !slices.Contains(Rarities, f.Rarity) {
			t.Fatalf("bad finish %+v", f)
		}
		found = found || (f.Name == "AK-47 | Redline" && f.Paint == 282 && f.Rarity == Classified)
	}
	if !found {
		t.Fatal("AK-47 | Redline missing")
	}
	if len(Finishes("weapon_knife_karambit")) != 0 || len(Finishes("sporty_gloves")) != 0 {
		t.Fatal("knives and gloves must not drop")
	}
	if !slices.Contains(Weapons(), "weapon_taser") || len(Weapons()) < 30 {
		t.Fatalf("weapons: %v", Weapons())
	}
}

func TestAgentsAndKnifeIndexes(t *testing.T) {
	if a, ok := AgentByName("'Blueberries' Buckshot | NSWC SEAL"); !ok || a.Team != "ct" || a.Model != "agents/models/ctm_st6/ctm_st6_variantj.vmdl" {
		t.Fatalf("agent: %+v %v", a, ok)
	}
	if def, ok := DefIndex("weapon_knife_karambit"); !ok || def != 507 {
		t.Fatalf("karambit: %d %v", def, ok)
	}
	if _, ok := DefIndex("weapon_knife"); ok {
		t.Fatal("the default knife has no finishes to learn its index from")
	}
}
