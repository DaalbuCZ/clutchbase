package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
)

// SkinPaint is the finish one weapon gets: item definition index, paint kit,
// pattern seed and float.
type SkinPaint struct {
	DefIndex int     `json:"d"`
	Paint    int     `json:"p"`
	Seed     int     `json:"s"`
	Wear     float64 `json:"w"`
}

// PlayerSkins are one player's items per team: gun finishes sorted by
// DefIndex, a knife (Paint 0 is the plain knife), gloves and an agent model.
type PlayerSkins struct {
	SteamID  string      `json:"steamId"`
	CT       []SkinPaint `json:"ct,omitempty"`
	T        []SkinPaint `json:"t,omitempty"`
	CTKnife  *SkinPaint  `json:"ctKnife,omitempty"`
	TKnife   *SkinPaint  `json:"tKnife,omitempty"`
	CTGloves *SkinPaint  `json:"ctGloves,omitempty"`
	TGloves  *SkinPaint  `json:"tGloves,omitempty"`
	CTAgent  string      `json:"ctAgent,omitempty"`
	TAgent   string      `json:"tAgent,omitempty"`
}

// AgentModel matches the game's agent model paths, such as
// agents/models/ctm_st6/ctm_st6_variantj.vmdl.
var AgentModel = regexp.MustCompile(`^agents/models/[a-z0-9_]{1,40}/[a-z0-9_]{1,60}\.vmdl$`)

// Empty reports whether the player has nothing to apply.
func (p PlayerSkins) Empty() bool {
	return len(p.CT) == 0 && len(p.T) == 0 && p.CTKnife == nil && p.TKnife == nil && p.CTGloves == nil && p.TGloves == nil && p.CTAgent == "" && p.TAgent == ""
}

// SkinSet is every loadout a skin-enabled server applies, sorted by SteamID.
type SkinSet struct {
	Players []PlayerSkins `json:"players"`
}

const MaxSkinPlayers, MaxSkinsPerTeam = 128, 64

func (p SkinPaint) valid(minPaint int) bool {
	return p.DefIndex >= 1 && p.DefIndex <= 65535 && p.Paint >= minPaint && p.Paint <= 99999 && p.Seed >= 0 && p.Seed <= 1000 && p.Wear >= 0 && p.Wear <= 1
}

func validPaints(paints []SkinPaint) bool {
	if len(paints) > MaxSkinsPerTeam {
		return false
	}
	for i, p := range paints {
		if !p.valid(1) || (i > 0 && paints[i-1].DefIndex >= p.DefIndex) {
			return false
		}
	}
	return true
}

func validItem(p *SkinPaint, minPaint int) bool { return p == nil || p.valid(minPaint) }

func validAgent(model string) bool { return model == "" || AgentModel.MatchString(model) }

func (p PlayerSkins) valid() bool {
	return ValidateWhitelist([]string{p.SteamID}) == nil && validPaints(p.CT) && validPaints(p.T) &&
		validItem(p.CTKnife, 0) && validItem(p.TKnife, 0) && validItem(p.CTGloves, 1) && validItem(p.TGloves, 1) &&
		validAgent(p.CTAgent) && validAgent(p.TAgent)
}

func (s *SkinSet) Valid() bool {
	if s == nil || len(s.Players) > MaxSkinPlayers {
		return false
	}
	for i, p := range s.Players {
		if !p.valid() || (i > 0 && s.Players[i-1].SteamID >= p.SteamID) {
			return false
		}
	}
	return true
}

// Hash identifies a skin set; the plugin reports the hash it loaded.
func (s SkinSet) Hash() string {
	if s.Players == nil {
		s.Players = []PlayerSkins{}
	}
	data, _ := json.Marshal(s)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// ValidSkinsHash accepts a lowercase SHA-256 hex digest.
func ValidSkinsHash(hash string) bool {
	if len(hash) != 64 {
		return false
	}
	for _, c := range hash {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
