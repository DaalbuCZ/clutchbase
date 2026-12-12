package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// GameMode is a fixed CS2 game_type/game_mode pair. Browsers pick a name; only
// these numeric values ever reach a launch command.
type GameMode struct {
	Name       string `json:"name"`
	Label      string `json:"label"`
	GameType   int    `json:"-"`
	GameMode   int    `json:"-"`
	MaxPlayers int    `json:"maxPlayers"`
}

var GameModes = []GameMode{
	{Name: "competitive", Label: "Competitive", GameType: 0, GameMode: 1, MaxPlayers: 10},
	{Name: "casual", Label: "Casual", GameType: 0, GameMode: 0, MaxPlayers: 20},
	{Name: "wingman", Label: "Wingman", GameType: 0, GameMode: 2, MaxPlayers: 4},
	{Name: "deathmatch", Label: "Deathmatch", GameType: 1, GameMode: 2, MaxPlayers: 16},
	{Name: "armsrace", Label: "Arms Race", GameType: 1, GameMode: 0, MaxPlayers: 10},
}

func LookupGameMode(name string) (GameMode, bool) {
	for _, mode := range GameModes {
		if mode.Name == name {
			return mode, true
		}
	}
	return GameMode{}, false
}

// ServerSettings is the declarative game configuration applied while a server is stopped.
// WorkshopMap is an optional Steam Workshop published file ID; when set, CS2
// downloads and starts that map instead of the official startup map.
type ServerSettings struct {
	GameMode    string `json:"gameMode"`
	MaxPlayers  int    `json:"maxPlayers"`
	WorkshopMap string `json:"workshopMap,omitempty"`
}

// ServerProfile is a named, reusable set of server settings.
type ServerProfile struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Revision int64          `json:"revision"`
	Settings ServerSettings `json:"settings"`
}

const MinMaxPlayers, MaxMaxPlayers = 2, 64

var DefaultSettings = ServerSettings{GameMode: "competitive", MaxPlayers: 10}

// OrDefault treats unset settings as the default competitive configuration.
func (s ServerSettings) OrDefault() ServerSettings {
	if s == (ServerSettings{}) {
		return DefaultSettings
	}
	return s
}

func (s ServerSettings) Valid() bool {
	_, ok := LookupGameMode(s.GameMode)
	return ok && s.MaxPlayers >= MinMaxPlayers && s.MaxPlayers <= MaxMaxPlayers && (s.WorkshopMap == "" || ValidWorkshopID(s.WorkshopMap))
}

// ValidWorkshopID accepts a published file ID: 1–20 ASCII digits without a leading zero.
func ValidWorkshopID(id string) bool {
	if len(id) == 0 || len(id) > 20 || id[0] == '0' {
		return false
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// Hash identifies applied settings so the API can compare intent with the agent's report.
func (s ServerSettings) Hash() string {
	value := "v1\x00" + s.GameMode + "\x00" + strconv.Itoa(s.MaxPlayers)
	if s.WorkshopMap != "" {
		// Appended only when set so agents without Workshop support keep matching hashes.
		value += "\x00workshop\x00" + s.WorkshopMap
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// PasswordChange delivers a new join password once; the API discards it after acknowledgement.
type PasswordChange struct {
	ID       string `json:"id"`
	Password string `json:"password"`
}

func (c *PasswordChange) Valid() bool {
	return c != nil && ValidCommandID(c.ID) && ValidJoinPassword(c.Password)
}

// ValidJoinPassword allows an empty password (no password) or 4–64 printable
// characters that cannot break out of a quoted cfg value.
func ValidJoinPassword(value string) bool {
	if value == "" {
		return true
	}
	if len(value) < 4 || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if r > unicode.MaxASCII || !unicode.IsPrint(r) || r == '"' || r == '\\' || r == ';' {
			return false
		}
	}
	return true
}

const maxHostnameRunes = 64

// Hostname turns a dashboard server name into a value that is safe inside a
// quoted cfg string: quotes, backslashes, semicolons and control characters
// become spaces, runs of whitespace collapse and the result is cut to 64 runes.
func Hostname(name string) string {
	clean := strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r == ';' || !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, name)
	runes := []rune(strings.Join(strings.Fields(clean), " "))
	if len(runes) > maxHostnameRunes {
		runes = []rune(strings.TrimSpace(string(runes[:maxHostnameRunes])))
	}
	return string(runes)
}

// ValidHostname accepts only values Hostname would produce unchanged.
func ValidHostname(value string) bool {
	return value != "" && utf8.ValidString(value) && Hostname(value) == value
}

// ModeLabel names what a server plays. A loaded MatchZy preset replaces the
// configured game mode while it is active.
func ModeLabel(settings ServerSettings, activePreset string) string {
	switch activePreset {
	case "match":
		return "Match"
	case "practice":
		return "Practice"
	}
	if mode, ok := LookupGameMode(settings.GameMode); ok {
		return mode.Label
	}
	return ""
}
