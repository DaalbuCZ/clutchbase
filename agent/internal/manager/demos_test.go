package manager

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPendingDemoWaitsForAcknowledgedFinishedRecordings(t *testing.T) {
	m, err := New(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	const setup = "ABCDEFGHIJKLMNOPQRSTUVWX23"
	dir, _ := m.Dir("server")
	demos := filepath.Join(dir, "server", "game", "csgo", DemoDir, setup)
	if err := os.MkdirAll(demos, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(m.accessDir("server"), 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	write := func(name string, at time.Time) {
		t.Helper()
		path := filepath.Join(demos, name)
		if err := os.WriteFile(path, []byte("demo"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write("2026-12-11_map1_de_mirage.dem", old)
	write("notes.txt", old)
	write("..hidden.dem", old)
	now := time.Now()
	if _, ok := m.PendingDemo("server", now); ok {
		t.Fatal("offered a demo before the match result was acknowledged")
	}
	if err := os.WriteFile(filepath.Join(m.accessDir("server"), "result-ack-"+setup+".json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	demo, ok := m.PendingDemo("server", now)
	if !ok || demo.SetupID != setup || demo.Name != "2026-12-11_map1_de_mirage.dem" || demo.Size != 4 {
		t.Fatalf("pending: %+v %v", demo, ok)
	}
	write("2026-12-11_map2_de_nuke.dem", now) // still being written
	if err := m.DemoUploaded("server", demo); err != nil {
		t.Fatal(err)
	}
	if next, ok := m.PendingDemo("server", now); ok {
		t.Fatalf("offered a recording still being written or an uploaded one: %+v", next)
	}
	if next, ok := m.PendingDemo("server", now.Add(5*time.Minute)); !ok || next.Name != "2026-12-11_map2_de_nuke.dem" {
		t.Fatalf("second map: %+v %v", next, ok)
	}
	if m.DemoUploaded("server", Demo{SetupID: setup, Name: "../x.dem"}) == nil {
		t.Fatal("marked an invalid demo name")
	}
}

func TestMatchPresetRecordsWithAnExtraGOTVSlot(t *testing.T) {
	in := Instance{Preset: "match", GameMode: "competitive", MaxPlayers: 10}
	if !in.RecordsDemos() || in.launchSlots() != 11 {
		t.Fatalf("match: %v %d", in.RecordsDemos(), in.launchSlots())
	}
	in.MaxPlayers = 64
	if in.launchSlots() != 64 {
		t.Fatal("exceeded the slot limit")
	}
	in = Instance{Preset: "practice", GameMode: "competitive", MaxPlayers: 10}
	if in.RecordsDemos() || in.launchSlots() != 10 {
		t.Fatal("practice servers must not run GOTV")
	}
}
