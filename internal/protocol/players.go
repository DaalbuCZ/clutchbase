package protocol

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxPlayerNames     = 64
	MaxPlayerNameRunes = 64
)

// CleanPlayerNames turns in-game names into display-safe text: invalid UTF-8
// and control characters become spaces, whitespace collapses, long names are
// cut and players still connecting (no name yet) are left out.
func CleanPlayerNames(names []string) []string {
	out := []string{}
	for _, name := range names {
		name = strings.Map(func(r rune) rune {
			if r == utf8.RuneError || unicode.IsControl(r) {
				return ' '
			}
			return r
		}, strings.ToValidUTF8(name, " "))
		name = strings.Join(strings.Fields(name), " ")
		if runes := []rune(name); len(runes) > MaxPlayerNameRunes {
			name = strings.TrimSpace(string(runes[:MaxPlayerNameRunes]))
		}
		if name != "" && len(out) < MaxPlayerNames {
			out = append(out, name)
		}
	}
	return out
}

// ValidPlayerNames accepts only lists CleanPlayerNames could have produced.
func ValidPlayerNames(names []string) bool {
	if len(names) > MaxPlayerNames {
		return false
	}
	cleaned := CleanPlayerNames(names)
	if len(cleaned) != len(names) {
		return false
	}
	for i := range names {
		if cleaned[i] != names[i] {
			return false
		}
	}
	return true
}
