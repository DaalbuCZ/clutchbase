// Package skins maps CS2 inventory item names to paint kits and agent models.
// The tables are generated from ByMykel/CSGO-API (MIT, see LICENSE-CSGO-API)
// by ./gen.
package skins

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"clutchbase/internal/protocol"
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

// Rarities a gun finish can have, from most to least common.
const (
	Consumer   = "consumer"
	Industrial = "industrial"
	MilSpec    = "milspec"
	Restricted = "restricted"
	Classified = "classified"
	Covert     = "covert"
)

var Rarities = []string{Consumer, Industrial, MilSpec, Restricted, Classified, Covert}

// Specials are the rare drops besides gun skins: a knife, gloves or an agent.
const (
	Knife      = "knife"
	Gloves     = "gloves"
	AgentDrop  = "agent"
	agentClass = "agent_"
)

var Specials = []string{Knife, Gloves, AgentDrop}

// Finish is one gun skin that can drop.
type Finish struct {
	Name string `json:"n"`
	PaintKit
	Rarity string `json:"r"`
}

// ValidSpecial accepts a knife or glove finish; a plain knife has paint 0.
func (f Finish) ValidSpecial() bool {
	minPaint := 1
	if f.Rarity == Knife {
		minPaint = 0
	} else if f.Rarity != Gloves {
		return false
	}
	return itemClass.MatchString(f.Weapon) && f.DefIndex > 0 && f.DefIndex < 65536 && f.Paint >= minPaint && f.Paint < 100000 && f.Name != ""
}

//go:embed finishes.json
var finishTable []byte

var finishes = func() map[string][]Finish {
	var all []Finish
	if err := json.Unmarshal(finishTable, &all); err != nil {
		panic(err)
	}
	m := map[string][]Finish{}
	for _, f := range all {
		if f.Valid() {
			m[f.Weapon] = append(m[f.Weapon], f)
		}
	}
	return m
}()

// Finishes lists the gun skins for one weapon class such as "weapon_ak47", in
// name order. The slice must not be modified.
func Finishes(weapon string) []Finish { return finishes[weapon] }

// Weapons lists every weapon class that has gun skins.
func Weapons() []string {
	out := make([]string, 0, len(finishes))
	for w := range finishes {
		out = append(out, w)
	}
	slices.Sort(out)
	return out
}

var defIndexes = func() map[string]int {
	m := map[string]int{}
	for _, kit := range kits {
		if kit.Valid() {
			m[kit.Weapon] = kit.DefIndex
		}
	}
	return m
}()

// DefIndex is the item definition index of a weapon class such as
// "weapon_knife_karambit", for plain knives that have no paint kit.
func DefIndex(weapon string) (int, bool) {
	def, ok := defIndexes[weapon]
	return def, ok
}

// Agent is a player model a CT or T player can use.
type Agent struct {
	Name     string `json:"n"`
	DefIndex int    `json:"d"`
	Model    string `json:"m"`
	Team     string `json:"t"`
}

func (a Agent) Valid() bool {
	return a.Name != "" && a.DefIndex > 0 && a.DefIndex < 65536 && (a.Team == "ct" || a.Team == "t") && protocol.AgentModel.MatchString(a.Model)
}

//go:embed agents.json
var agentTable []byte

var agents = func() map[string]Agent {
	var all []Agent
	if err := json.Unmarshal(agentTable, &all); err != nil {
		panic(err)
	}
	m := map[string]Agent{}
	for _, a := range all {
		if a.Valid() {
			m[a.Name] = a
		}
	}
	return m
}()

// AgentByName finds an agent by its inventory market name, such as
// "'Blueberries' Buckshot | NSWC SEAL".
func AgentByName(name string) (Agent, bool) {
	a, ok := agents[name]
	return a, ok
}

//go:embed specials.json
var specialTable []byte

var specials = func() map[string][]Finish {
	var all []Finish
	if err := json.Unmarshal(specialTable, &all); err != nil {
		panic(err)
	}
	m := map[string][]Finish{}
	for _, f := range all {
		if f.ValidSpecial() {
			m[f.Rarity] = append(m[f.Rarity], f)
		}
	}
	return m
}()

// SpecialFinishes lists the knife (Knife) or glove (Gloves) finishes, in name
// order. The slice must not be modified.
func SpecialFinishes(kind string) []Finish { return specials[kind] }

// Agents lists every agent in name order.
func Agents() []Agent {
	out := make([]Agent, 0, len(agents))
	for _, a := range agents {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Agent) int { return strings.Compare(a.Name, b.Name) })
	return out
}

//go:embed images.json
var imageTable []byte

var imageHash = regexp.MustCompile(`^[A-Za-z0-9_-]{20,512}$`)

// ValidImage accepts a Steam economy image path, the part of the image URL
// after /economy/image/.
func ValidImage(hash string) bool { return imageHash.MatchString(hash) }

var images, knownImages = func() (map[string]string, map[string]bool) {
	byName := map[string]string{}
	if err := json.Unmarshal(imageTable, &byName); err != nil {
		panic(err)
	}
	known := map[string]bool{}
	for name, hash := range byName {
		if !ValidImage(hash) {
			delete(byName, name)
			continue
		}
		known[hash] = true
	}
	return byName, known
}()

// Image is the Steam economy image path of a gun finish, knife, glove or
// agent name, such as "AK-47 | Redline" or "★ Karambit | Doppler (Phase 2)".
func Image(name string) string { return images[name] }

// ImageFor finds the image of an inventory market name the way Lookup does.
func ImageFor(marketName, exterior string) string {
	name := marketName
	if exterior != "" {
		name = strings.TrimSuffix(name, " ("+exterior+")")
	}
	name = strings.Replace(name, "StatTrak™ ", "", 1)
	return images[strings.TrimPrefix(name, "Souvenir ")]
}

// KnownImage reports whether an image path belongs to the catalogue.
func KnownImage(hash string) bool { return knownImages[hash] }

// Key is the per-player drop key of an agent: one drop per agent.
func (a Agent) Key() string { return agentClass + strconv.Itoa(a.DefIndex) }

// AllFinishes lists every gun finish in name order.
func AllFinishes() []Finish {
	var out []Finish
	for _, list := range finishes {
		out = append(out, list...)
	}
	slices.SortFunc(out, func(a, b Finish) int { return strings.Compare(a.Name, b.Name) })
	return out
}
