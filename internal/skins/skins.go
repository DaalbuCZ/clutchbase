// Package skins maps CS2 inventory item names to paint kits. The table is
// generated from ByMykel/CSGO-API (MIT, see LICENSE-CSGO-API) by ./gen.
package skins

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
)

// PaintKit identifies a finish the way server skin plugins apply it: the
// weapon item definition index and the paint kit index.
type PaintKit struct {
	Weapon   string `json:"w"`
	DefIndex int    `json:"d"`
	Paint    int    `json:"p"`
}

var itemClass = regexp.MustCompile(`^[a-z0-9_]{1,48}$`)

func (k PaintKit) Valid() bool {
	return itemClass.MatchString(k.Weapon) && k.DefIndex > 0 && k.DefIndex < 65536 && k.Paint > 0 && k.Paint < 100000
}

//go:embed paintkits.json
var table []byte

var kits = func() map[string]PaintKit {
	m := map[string]PaintKit{}
	if err := json.Unmarshal(table, &m); err != nil {
		panic(err)
	}
	return m
}()

// Lookup finds the paint kit for an inventory market name such as
// "StatTrak™ AK-47 | Redline (Field-Tested)". The exterior is the item's
// Exterior tag; ok is false for unknown or ambiguous names.
func Lookup(marketName, exterior string) (PaintKit, bool) {
	name := marketName
	if exterior != "" {
		name = strings.TrimSuffix(name, " ("+exterior+")")
	}
	name = strings.Replace(name, "StatTrak™ ", "", 1)
	name = strings.TrimPrefix(name, "Souvenir ")
	kit, ok := kits[name]
	return kit, ok && kit.Valid()
}
