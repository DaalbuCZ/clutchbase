package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// SkinPaint is the finish one weapon gets: item definition index, paint kit,
// pattern seed and float.
type SkinPaint struct {
	DefIndex int     `json:"d"`
	Paint    int     `json:"p"`
	Seed     int     `json:"s"`
	Wear     float64 `json:"w"`
}

// PlayerSkins are one player's gun finishes per team, sorted by DefIndex.
type PlayerSkins struct {
	SteamID string      `json:"steamId"`
	CT      []SkinPaint `json:"ct,omitempty"`
	T       []SkinPaint `json:"t,omitempty"`
}

// SkinSet is every loadout a skin-enabled server applies, sorted by SteamID.
type SkinSet struct {
	Players []PlayerSkins `json:"players"`
}

const MaxSkinPlayers, MaxSkinsPerTeam = 128, 64

func validPaints(paints []SkinPaint) bool {
	if len(paints) > MaxSkinsPerTeam {
		return false
	}
	for i, p := range paints {
		if p.DefIndex < 1 || p.DefIndex > 65535 || p.Paint < 1 || p.Paint > 99999 || p.Seed < 0 || p.Seed > 1000 || !(p.Wear >= 0 && p.Wear <= 1) || (i > 0 && paints[i-1].DefIndex >= p.DefIndex) {
			return false
		}
	}
	return true
}

func (s *SkinSet) Valid() bool {
	if s == nil || len(s.Players) > MaxSkinPlayers {
		return false
	}
	for i, p := range s.Players {
		if ValidateWhitelist([]string{p.SteamID}) != nil || (i > 0 && s.Players[i-1].SteamID >= p.SteamID) || !validPaints(p.CT) || !validPaints(p.T) {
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
