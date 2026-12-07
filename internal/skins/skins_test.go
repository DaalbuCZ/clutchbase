package skins

import "testing"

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
