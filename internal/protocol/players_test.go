package protocol

import (
	"strings"
	"testing"
)

func TestCleanPlayerNames(t *testing.T) {
	got := CleanPlayerNames([]string{"  Alpha\x00  One ", "", "\xff\xfe", "Bravo\nTwo", strings.Repeat("é", 70)})
	want := []string{"Alpha One", "Bravo Two", strings.Repeat("é", 64)}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
	if !ValidPlayerNames(want) || !ValidPlayerNames(nil) || ValidPlayerNames([]string{"a\nb"}) || ValidPlayerNames([]string{""}) || ValidPlayerNames(make([]string, 65)) {
		t.Fatal("validation mismatch")
	}
}
