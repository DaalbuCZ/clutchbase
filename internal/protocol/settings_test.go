package protocol

import (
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
