package overlay

import (
	"slices"
	"testing"
)

func TestTrialDataIsWellFormed(t *testing.T) {
	mods := TrialModifiers()
	if len(mods) < 50 {
		t.Fatalf("only %d trial modifiers loaded", len(mods))
	}
	ids, keys := map[string]bool{}, map[string]string{}
	for _, m := range mods {
		if m.ID == "" || m.Name == "" || (m.Trial != "sekhemas" && m.Trial != "chaos") {
			t.Errorf("bad entry %+v", m)
		}
		if ids[m.ID] {
			t.Errorf("id %s twice", m.ID)
		}
		ids[m.ID] = true
		if !slices.Contains(TrialTiers, m.Default) {
			t.Errorf("%s: default tier %q", m.ID, m.Default)
		}
		// Two names alike once normalised could not be told apart on screen.
		if other, ok := keys[trialKey(m.Name)]; ok {
			t.Errorf("%s and %s read the same", m.ID, other)
		}
		keys[trialKey(m.Name)] = m.ID
	}
}

func TestTrialNormalization(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Garukhan's Favour", "GARUKHANSFAVOUR"},
		{"GARUKHAN’S FAVOUR", "GARUKHANSFAVOUR"},
		{"  worn   sandals. ", "WORNSANDALS"},
		{"Tradition's Demand", "TRADITIONSDEMAND"},
	} {
		if got := trialKey(tc.in); got != tc.want {
			t.Errorf("trialKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, tc := range []struct{ in, name, numeral string }{
		{"Reduced Recovery III", "Reduced Recovery", "III"},
		{"Reduced Recovery Ill", "Reduced Recovery", "III"},
		{"Drought 1V", "Drought", "IV"},
		{"Deadly Monsters V", "Deadly Monsters", "V"},
		{"Worn Sandals", "Worn Sandals", ""},
	} {
		name, numeral := splitTrialNumeral(tc.in)
		if name != tc.name || numeral != tc.numeral {
			t.Errorf("splitTrialNumeral(%q) = %q, %q", tc.in, name, numeral)
		}
	}
}

func TestTrialFuzzyMatching(t *testing.T) {
	cases := []struct {
		read string
		want string // id, "" for no match
	}{
		{"Worn Sandals", "sekhemas.worn_sandals"},
		{"WORN SANDALS", "sekhemas.worn_sandals"},
		{"Worn Sanda1s", "sekhemas.worn_sandals"},                // l read as 1
		{"Shattered Shie1d", "sekhemas.shattered_shield"},        // l read as 1
		{"Sharpened Arrovvhead", "sekhemas.sharpened_arrowhead"}, // w read as vv
		{"Garukhans Favour", "sekhemas.garukhans_favour"},        // apostrophe dropped
		{"Honed Claws Affliction", "sekhemas.honed_claws"},       // a word after it
		{"» Iron Manacles", "sekhemas.iron_manacles"},            // an icon before it
		{"Reduced Recoverv II", "chaos.reduced_recovery"},
		{"Damaged Defences IV", "chaos.damaged_defences"},
		{"Escalating Damage Taken Ill", "chaos.escalating_damage_taken"},
		{"Wager of Ruin", "chaos.wager_of_ruin"},
		// Not modifiers.
		{"Sacred Water", ""},
		{"Trial of the Sekhemas", ""},
		{"Monsters deal 30% more Damage", ""},
		{"Ruin", ""},
		// A sentence that only mentions a name is not that modifier.
		{"Lose all Sacred Water on floor completion when you pick Winter Drought later", ""},
	}
	mods := trialModifiers()
	for _, tc := range cases {
		name, _ := splitTrialNumeral(tc.read)
		got := ""
		if i := matchTrialKey(trialKey(name)); i >= 0 {
			got = mods[i].ID
		}
		if got != tc.want {
			t.Errorf("%q matched %q, want %q", tc.read, got, tc.want)
		}
	}
}

func TestFindTrialModifiersOnScreen(t *testing.T) {
	lines := []OcrLine{
		{Text: "Choose a Modifier", X: 800, Y: 100, W: 300, H: 30},
		{Text: "Reduced Recovery Ill", X: 400, Y: 300, W: 260, H: 24},
		{Text: "20% less Recovery", X: 400, Y: 330, W: 200, H: 20},
		{Text: "Monster Speed I", X: 800, Y: 300, W: 220, H: 24},
		// A name wrapped onto two lines.
		{Text: "Escalating Damage", X: 1200, Y: 300, W: 230, H: 24},
		{Text: "Taken II", X: 1250, Y: 328, W: 110, H: 24},
		// Ignored by default: drawn only when the player asks for it.
		{Text: "Wager of Mystery", X: 400, Y: 700, W: 220, H: 24},
	}
	got := FindTrialModifiers(lines, nil)
	want := []struct{ id, tier, numeral string }{
		{"chaos.reduced_recovery", TrialDanger, "III"},
		{"chaos.monster_speed", TrialCaution, "I"},
		{"chaos.escalating_damage_taken", TrialDanger, "II"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d matches: %+v", len(got), got)
	}
	for i, w := range want {
		if got[i].ID != w.id || got[i].Tier != w.tier || got[i].Numeral != w.numeral {
			t.Errorf("match %d = %+v, want %+v", i, got[i], w)
		}
	}
	wrapped := got[2]
	if wrapped.X != 1200 || wrapped.Y != 300 || wrapped.W != 230 || wrapped.H != 52 {
		t.Errorf("wrapped box = %v,%v %vx%v", wrapped.X, wrapped.Y, wrapped.W, wrapped.H)
	}

	// The player's own tiers win: Monster Speed off, the wager on.
	got = FindTrialModifiers(lines, map[string]string{"chaos.monster_speed": TrialIgnore, "chaos.wager_of_mystery": TrialHelpful})
	ids := map[string]string{}
	for _, m := range got {
		ids[m.ID] = m.Tier
	}
	if _, ok := ids["chaos.monster_speed"]; ok {
		t.Error("an ignored modifier was drawn")
	}
	if ids["chaos.wager_of_mystery"] != TrialHelpful {
		t.Errorf("override not applied: %v", ids)
	}
}

func TestTrialTierClassification(t *testing.T) {
	byID := map[string]TrialModifier{}
	for _, m := range TrialModifiers() {
		byID[m.ID] = m
	}
	// The shipped build-breaker presets.
	for _, id := range []string{
		"sekhemas.shattered_shield", "sekhemas.iron_manacles", "sekhemas.sharpened_arrowhead",
		"sekhemas.haemorrhage", "sekhemas.worn_sandals", "sekhemas.honed_claws",
		"chaos.reduced_recovery", "chaos.damaged_defences", "chaos.reduced_resistances", "chaos.deadly_monsters",
	} {
		m, ok := byID[id]
		if !ok {
			t.Fatalf("%s missing", id)
		}
		if got := TrialTier(m, nil); got != TrialDanger {
			t.Errorf("%s defaults to %s", id, got)
		}
	}
	for _, id := range []string{"sekhemas.garukhans_favour", "sekhemas.earned_honour", "sekhemas.moments_peace"} {
		if got := TrialTier(byID[id], nil); got != TrialHelpful {
			t.Errorf("%s defaults to %s", id, got)
		}
	}
	m := byID["sekhemas.worn_sandals"]
	if got := TrialTier(m, map[string]string{m.ID: TrialCaution}); got != TrialCaution {
		t.Errorf("override: %s", got)
	}
	// A tier this build does not know falls back to the default.
	if got := TrialTier(m, map[string]string{m.ID: "purple"}); got != TrialDanger {
		t.Errorf("bad override: %s", got)
	}
	if got := TrialTier(TrialModifier{Default: "?"}, nil); got != TrialCaution {
		t.Errorf("unknown default: %s", got)
	}
}
