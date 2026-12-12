package protocol

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWhitelistPolicyAndWireFormat(t *testing.T) {
	now := time.Now()
	ids := []string{"76561198154367261"}
	h := Host{Map: "de_mirage", MachineID: "machine", CanWhitelist: true, DesiredState: "stopped", ObservedState: "stopped", LastSeen: &now, Whitelist: ids}
	h.Project(now)
	if h.Actions.Start || !h.Actions.ChangeWhitelist || h.WhitelistApplied {
		t.Fatal("unapplied roster allowed start")
	}
	h.WhitelistHash = WhitelistHash(ids)
	h.Project(now)
	if !h.Actions.Start || !h.WhitelistApplied {
		t.Fatal("matching acknowledgement did not allow start")
	}
	for _, change := range []func(*Host){
		func(h *Host) { h.CanWhitelist = false },
		func(h *Host) { h.LastSeen = nil },
		func(h *Host) { h.WhitelistHash = WhitelistHash([]string{}) },
	} {
		next := h
		change(&next)
		next.Project(now)
		if next.Actions.Start || next.WhitelistApplied {
			t.Fatal("unsafe roster acknowledgement")
		}
	}
	disabled := []string{}
	data, err := json.Marshal(Desired{Whitelist: &disabled})
	if err != nil || !strings.Contains(string(data), `"whitelist":[]`) {
		t.Fatalf("lost explicit disable: %s %v", data, err)
	}
	for _, invalid := range [][]string{{"76561197960265728"}, {"76561202255233024"}, {"76561198154367261;quit"}, {"76561198154367261", "76561198154367261"}, make([]string, 257)} {
		if ValidateWhitelist(invalid) == nil {
			t.Fatal("accepted invalid roster")
		}
	}
}

func TestSkinSetItemValidation(t *testing.T) {
	player := PlayerSkins{SteamID: "76561198154367261", CTKnife: &SkinPaint{DefIndex: 507}, TGloves: &SkinPaint{DefIndex: 5030, Paint: 10048, Wear: 0.1}, CTAgent: "agents/models/ctm_st6/ctm_st6_variantj.vmdl"}
	if set := (&SkinSet{Players: []PlayerSkins{player}}); !set.Valid() || player.Empty() {
		t.Fatal("valid items rejected")
	}
	for _, bad := range []func(*PlayerSkins){
		func(p *PlayerSkins) { p.TGloves = &SkinPaint{DefIndex: 5030} }, // gloves need a finish
		func(p *PlayerSkins) { p.CTAgent = "../../cfg/server.cfg" },
		func(p *PlayerSkins) { p.TAgent = "agents/models/x/y.vmdl\n" },
		func(p *PlayerSkins) { p.CTKnife = &SkinPaint{DefIndex: 507, Seed: 1001} },
	} {
		copy := player
		bad(&copy)
		if (&SkinSet{Players: []PlayerSkins{copy}}).Valid() {
			t.Fatalf("accepted %+v", copy)
		}
	}
	if !(PlayerSkins{SteamID: "76561198154367261"}).Empty() {
		t.Fatal("empty player not empty")
	}
}

// The ClutchbaseAccess plugin tests parse this exact JSON.
func TestPlayerSkinsWireFormat(t *testing.T) {
	player := PlayerSkins{SteamID: "76561198154367261", CTKnife: &SkinPaint{DefIndex: 507}, TKnife: &SkinPaint{DefIndex: 508, Paint: 38, Seed: 7, Wear: 0.03},
		TGloves: &SkinPaint{DefIndex: 5030, Paint: 10048, Wear: 0.1}, CTAgent: "agents/models/ctm_st6/ctm_st6_variantj.vmdl"}
	data, _ := json.Marshal(player)
	want := `{"steamId":"76561198154367261","ctKnife":{"d":507,"p":0,"s":0,"w":0},"tKnife":{"d":508,"p":38,"s":7,"w":0.03},"tGloves":{"d":5030,"p":10048,"s":0,"w":0.1},"ctAgent":"agents/models/ctm_st6/ctm_st6_variantj.vmdl"}`
	if string(data) != want {
		t.Fatalf("%s", data)
	}
}

// Drops are announcements: they never change the loadout hash, and the plugin
// tests parse this exact JSON.
func TestSkinDropsStayOutOfTheHash(t *testing.T) {
	player := PlayerSkins{SteamID: "76561198154367261", CTKnife: &SkinPaint{DefIndex: 507}}
	drop := SkinDrop{ID: 4, At: 1765530000, SteamID: "76561198154367261", Name: "★ Karambit | Doppler (Phase 2)", Rarity: "knife", Gift: true}
	plain, announced := SkinSet{Players: []PlayerSkins{player}}, SkinSet{Players: []PlayerSkins{player}, Drops: []SkinDrop{drop}}
	if !announced.Valid() || plain.Hash() != announced.Hash() {
		t.Fatal("drops changed the loadout hash")
	}
	data, _ := json.Marshal(drop)
	if want := `{"id":4,"at":1765530000,"steamId":"76561198154367261","name":"★ Karambit | Doppler (Phase 2)","rarity":"knife","gift":true}`; string(data) != want {
		t.Fatalf("%s", data)
	}
	for _, bad := range []func(*SkinDrop){
		func(d *SkinDrop) { d.ID = 0 },
		func(d *SkinDrop) { d.SteamID = "76561198154367261;quit" },
		func(d *SkinDrop) { d.Name = "AK-47\x01 | Redline" },
		func(d *SkinDrop) { d.Name = "" },
		func(d *SkinDrop) { d.Rarity = "legendary" },
	} {
		copy := drop
		bad(&copy)
		if (&SkinSet{Drops: []SkinDrop{copy}}).Valid() {
			t.Fatalf("accepted %+v", copy)
		}
	}
	if (&SkinSet{Drops: make([]SkinDrop, MaxSkinDrops+1)}).Valid() {
		t.Fatal("accepted too many drops")
	}
}
