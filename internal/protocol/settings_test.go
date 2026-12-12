package protocol

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func TestJoinPasswordValidation(t *testing.T) {
	for value, want := range map[string]bool{"": true, "abcd": true, "friday night 5v5": true, "abc": false, `a"bcd`: false, `ab\cd`: false, "ab;cd": false, "pässword": false, "tab\there": false} {
		if got := ValidJoinPassword(value); got != want {
			t.Errorf("ValidJoinPassword(%q) = %v, want %v", value, got, want)
		}
	}
}

func TestSettingsGateStart(t *testing.T) {
	now := time.Now()
	stopped := func(settings ServerSettings, applied string, pending bool) Host {
		h := Host{MachineID: "m", Driver: "managed", DesiredState: "stopped", ObservedState: "stopped", LastSeen: &now, Map: "de_mirage", CanSettings: true, Settings: settings, AppliedSettingsHash: applied, PasswordChangePending: pending, WhitelistApplied: true}
		h.Project(now)
		return h
	}
	wingman := ServerSettings{GameMode: "wingman", MaxPlayers: 4}
	if h := stopped(wingman, wingman.Hash(), false); !h.SettingsApplied || !h.Actions.Start || !h.Actions.ChangeSettings || !h.Actions.ChangePassword {
		t.Fatalf("applied settings must allow start and edits: %+v", h.Actions)
	}
	if h := stopped(wingman, DefaultSettings.Hash(), false); h.SettingsApplied || h.Actions.Start {
		t.Fatal("start must wait for the agent to apply new settings")
	}
	if h := stopped(wingman, wingman.Hash(), true); h.Actions.Start || h.Actions.ChangePassword || !h.Actions.ChangeSettings {
		t.Fatal("a pending password change must block start and another password change")
	}
	legacy := Host{MachineID: "m", Driver: "managed", DesiredState: "stopped", ObservedState: "stopped", LastSeen: &now, Map: "de_mirage", Settings: wingman, WhitelistApplied: true}
	legacy.Project(now)
	if legacy.SettingsApplied || legacy.Actions.Start || legacy.Actions.ChangeSettings {
		t.Fatal("an agent without settings support cannot run non-default settings")
	}
	for _, mode := range GameModes {
		if !(ServerSettings{GameMode: mode.Name, MaxPlayers: mode.MaxPlayers}).Valid() {
			t.Fatalf("%s default slots are invalid", mode.Name)
		}
	}
	if (ServerSettings{GameMode: "surf", MaxPlayers: 10}).Valid() || (ServerSettings{GameMode: "casual", MaxPlayers: 65}).Valid() {
		t.Fatal("accepted unsupported settings")
	}
}

func TestWorkshopSettings(t *testing.T) {
	for id, want := range map[string]bool{"3070284539": true, "1": true, "0": false, "0123": false, "12a": false, "": false, "123456789012345678901": false, "1 2": false, "-1": false} {
		if got := ValidWorkshopID(id); got != want {
			t.Errorf("ValidWorkshopID(%q) = %v, want %v", id, got, want)
		}
	}
	plain := ServerSettings{GameMode: "casual", MaxPlayers: 20}
	workshop := ServerSettings{GameMode: "casual", MaxPlayers: 20, WorkshopMap: "3070284539"}
	if !workshop.Valid() || (ServerSettings{GameMode: "casual", MaxPlayers: 20, WorkshopMap: "workshop/1/x"}).Valid() {
		t.Fatal("Workshop map validation is wrong")
	}
	// Agents built before Workshop support hash settings without the field.
	legacy := sha256.Sum256([]byte("v1\x00casual\x0020"))
	if plain.Hash() != hex.EncodeToString(legacy[:]) {
		t.Fatal("settings without a Workshop map must keep the original hash")
	}
	if plain.Hash() == workshop.Hash() {
		t.Fatal("a Workshop map must change the settings hash")
	}
}

func TestHostnameIsSafeInsideAQuotedCfgValue(t *testing.T) {
	cases := map[string]string{
		"Friday night crew":            "Friday night crew",
		`  Bad "name"; quit \ x  `:     "Bad name quit x",
		"line\nbreak\tand\x00nul":      "line break and nul",
		"Šárka's 🎯 aim":                "Šárka's 🎯 aim",
		"\"\";;":                       "",
		strings.Repeat("ab", 40):       strings.Repeat("ab", 32),
		strings.Repeat("a", 63) + " b": strings.Repeat("a", 63),
	}
	for in, want := range cases {
		if got := Hostname(in); got != want {
			t.Errorf("Hostname(%q) = %q, want %q", in, got, want)
		}
		if got := Hostname(in); got != "" && !ValidHostname(got) {
			t.Errorf("Hostname(%q) produced an invalid value %q", in, got)
		}
	}
	for _, bad := range []string{"", " x", `a"b`, "a;b", "a\nb", "a  b", strings.Repeat("a", 65), "\xff"} {
		if ValidHostname(bad) {
			t.Errorf("ValidHostname accepted %q", bad)
		}
	}
}

func TestModeLabelFollowsThePreset(t *testing.T) {
	wingman := ServerSettings{GameMode: "wingman", MaxPlayers: 4}
	match := "match"
	for _, c := range []struct {
		host Host
		want string
	}{
		{Host{Settings: wingman, ObservedState: "running"}, "Wingman"},
		{Host{Settings: wingman, ObservedState: "running", ActivePreset: "practice"}, "Practice"},
		{Host{Settings: wingman, ObservedState: "stopped", ActivePreset: "practice"}, "Wingman"},
		{Host{Settings: wingman, ObservedState: "stopped", Preset: &match}, "Match"},
		{Host{Settings: ServerSettings{GameMode: "unknown"}}, ""},
	} {
		c.host.Project(time.Now())
		if c.host.Mode != c.want {
			t.Errorf("%+v: mode %q, want %q", c.host, c.host.Mode, c.want)
		}
	}
}
