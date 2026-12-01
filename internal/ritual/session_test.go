package ritual

import (
	"image"
	"math"
	"testing"
	"time"

	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

func TestValuePerK(t *testing.T) {
	if v, ok := ValuePerK(50, 2500); !ok || math.Abs(v-20) > 1e-9 {
		t.Fatalf("50 ex for 2,500 Tribute: got %v, %v", v, ok)
	}
	if v, ok := ValuePerK(3, 600); !ok || math.Abs(v-5) > 1e-9 {
		t.Fatalf("3 ex for 600 Tribute: got %v, %v", v, ok)
	}
	for _, c := range []struct {
		value float64
		cost  int
	}{{0, 1000}, {10, 0}, {-1, 100}, {10, -5}} {
		if v, ok := ValuePerK(c.value, c.cost); ok || v != 0 {
			t.Errorf("ValuePerK(%v, %d) = %v, %v; want no ratio", c.value, c.cost, v, ok)
		}
	}
}

func TestSessionSortsByValuePerTribute(t *testing.T) {
	var s Session
	now := time.Now()
	s.Add(Entry{Name: "Greater Orb", ValueEx: 10, Priced: true, Cost: 2000}, now) // 5 / 1k
	s.Add(Entry{Name: "Rare Ring", Rarity: "rare", Cost: 300}, now)               // unpriced
	s.Add(Entry{Name: "Omen", ValueEx: 30, Priced: true, Cost: 1000}, now)        // 30 / 1k
	s.Add(Entry{Name: "Big Unique", ValueEx: 200, Priced: true}, now)             // no cost read
	s.Add(Entry{Name: "Divine Orb", ValueEx: 150, Priced: true, Cost: 7500}, now) // 20 / 1k
	got := s.Entries(Thresholds{})
	want := []string{"Omen", "Divine Orb", "Greater Orb", "Big Unique", "Rare Ring"}
	if len(got) != len(want) {
		t.Fatalf("got %d entries", len(got))
	}
	for i, name := range want {
		if got[i].Name != name {
			t.Fatalf("position %d: got %q, want %q (%+v)", i, got[i].Name, name, got)
		}
	}
	if got[0].PerK != 30 {
		t.Fatalf("Omen per 1k: %v", got[0].PerK)
	}
	if got[4].PerK != 0 || got[4].ValueEx != 0 || got[4].Priced {
		t.Fatalf("unpriced entry must carry no value: %+v", got[4])
	}
}

func TestSessionReplacesSameReward(t *testing.T) {
	var s Session
	now := time.Now()
	s.Add(Entry{Name: "Omen of Light", Count: 1, ValueEx: 5, Priced: true, Cost: 800, Defer: 200}, now)
	s.Add(Entry{Name: "omen of light", Count: 1, ValueEx: 6, Priced: true, Cost: 800}, now)
	s.Add(Entry{Name: "Omen of Light", Count: 1, ValueEx: 6, Priced: true, Cost: 900}, now) // another slot, another cost
	if s.Len() != 2 {
		t.Fatalf("got %d entries, want 2", s.Len())
	}
	for _, e := range s.Entries(Thresholds{}) {
		if e.Cost == 800 && (e.ValueEx != 6 || e.Defer != 200) {
			t.Fatalf("the second check must replace the first, keeping its Defer cost: %+v", e)
		}
	}
	s.Clear()
	if s.Len() != 0 || s.Available() != 0 || len(s.Entries(Thresholds{})) != 0 {
		t.Fatal("Clear must empty the session")
	}
}

func planOf(entries []Entry) (map[string]string, map[string]bool) {
	plans, affordable := map[string]string{}, map[string]bool{}
	for _, e := range entries {
		plans[e.Name], affordable[e.Name] = e.Plan, e.Affordable
	}
	return plans, affordable
}

func priced(entries []Entry) []Entry {
	for i := range entries {
		entries[i].PerK, _ = ValuePerK(entries[i].ValueEx, entries[i].Cost)
	}
	Sort(entries)
	return entries
}

func TestPlanBuyDeferPass(t *testing.T) {
	entries := priced([]Entry{
		{Name: "A", ValueEx: 30, Priced: true, Cost: 1000},  // 30 / 1k
		{Name: "B", ValueEx: 100, Priced: true, Cost: 5000}, // 20 / 1k
		{Name: "C", ValueEx: 20, Priced: true, Cost: 1500},  // 13.3 / 1k
		{Name: "F", ValueEx: 2.8, Priced: true, Cost: 952},  // 2.9 / 1k: pass
		{Name: "G", ValueEx: 1, Priced: true, Cost: 50},     // 20 / 1k but worth 1 ex: pass
		{Name: "D", Cost: 500},                              // unpriced
		{Name: "E", ValueEx: 50, Priced: true},              // cost unread
		{Name: "H", ValueEx: 0.5, Priced: true},             // cost unread, worth too little: pass
	})
	Plan(entries, 3000, DefaultThresholds)
	plans, affordable := planOf(entries)
	// A is bought, leaving 2,000; B costs 5,000: defer; C fits: buy.
	want := map[string]string{"A": PlanBuy, "B": PlanDefer, "C": PlanBuy, "F": PlanPass, "G": PlanPass, "D": "", "E": "", "H": PlanPass}
	for name, plan := range want {
		if plans[name] != plan {
			t.Fatalf("%s: plan %q, want %q (%v)", name, plans[name], plan, plans)
		}
	}
	if !affordable["D"] || affordable["B"] || affordable["E"] {
		t.Fatalf("affordable: %v", affordable)
	}
	if Advice(entries) != "" {
		t.Fatal("rewards worth buying: no reroll")
	}

	// Tribute unknown: what is worth it is to buy, nothing affordable.
	Plan(entries, 0, DefaultThresholds)
	plans, affordable = planOf(entries)
	if plans["A"] != PlanBuy || plans["B"] != PlanBuy || plans["F"] != PlanPass || affordable["A"] {
		t.Fatalf("Tribute unknown: %v %v", plans, affordable)
	}
}

func TestAdviceReroll(t *testing.T) {
	// The screenshot's altar: cheap uniques at ~1,000 Tribute each.
	entries := priced([]Entry{
		{Name: "Feathered Fortress", ValueEx: 2.8, Priced: true, Cost: 952},
		{Name: "Alkem Eira", ValueEx: 2.3, Priced: true, Cost: 1377},
		{Name: "Rare Ring", Rarity: "rare", Cost: 400},
	})
	Plan(entries, 12158, DefaultThresholds)
	if got := Advice(entries); got != AdviceReroll {
		t.Fatalf("nothing worth it: got %q", got)
	}
	// One good reward is enough to keep the offers.
	entries = priced(append(entries, Entry{Name: "Omen of Bartering", ValueEx: 105, Priced: true, Cost: 165}))
	Plan(entries, 12158, DefaultThresholds)
	if got := Advice(entries); got != "" {
		t.Fatalf("a reward to buy: got %q", got)
	}
	// Nothing decided yet (unpriced only): no advice.
	only := []Entry{{Name: "Rare Ring", Cost: 400}}
	Plan(only, 1000, DefaultThresholds)
	if Advice(only) != "" || Advice(nil) != "" {
		t.Fatal("no pass, no reroll")
	}
}

func TestSessionAvailableKeptWhenUnread(t *testing.T) {
	var s Session
	s.SetAvailable(4000)
	s.SetAvailable(0)
	if s.Available() != 4000 {
		t.Fatalf("got %d", s.Available())
	}
}

func testSnapshot() *prices.Snapshot {
	return &prices.Snapshot{
		Rates: prices.Rates{DivineEx: 150, ChaosEx: 0.1},
		Currency: []prices.CurrencyPrice{
			{Name: "Omen of Light", Category: "Omen", ValueEx: 12},
			{Name: "Greater Orb of Transmutation", Category: "Currency", ValueEx: 0.5},
		},
		UniqueBases: map[string]prices.UniqueBase{
			"Gold Ring":    {Uniques: []prices.Unique{{Name: "Andvarius", ValueEx: 40}}},
			"Iron Circlet": {Uniques: []prices.Unique{{Name: "Crown A", ValueEx: 5}, {Name: "Crown B", ValueEx: 90}}},
		},
	}
}

func TestQuoteItem(t *testing.T) {
	snap := testSnapshot()
	cases := []struct {
		name  string
		item  overlay.Item
		value float64
		found bool
	}{
		{"omen", overlay.Item{Rarity: "currency", BaseType: "Omen of Light"}, 12, true},
		{"stack", overlay.Item{Rarity: "currency", BaseType: "Greater Orb of Transmutation", StackSize: 6}, 3, true},
		{"divine from rates", overlay.Item{Rarity: "currency", BaseType: "Divine Orb"}, 150, true},
		{"unique by name", overlay.Item{Rarity: "unique", Name: "Andvarius", BaseType: "Gold Ring"}, 40, true},
		{"unique on another base", overlay.Item{Rarity: "unique", Name: "Andvarius", BaseType: "Renamed Ring"}, 40, true},
		{"unidentified single unique", overlay.Item{Rarity: "unique", BaseType: "Gold Ring", Unidentified: true}, 40, true},
		{"unidentified many uniques", overlay.Item{Rarity: "unique", BaseType: "Iron Circlet", Unidentified: true}, 0, false},
		{"rare", overlay.Item{Rarity: "rare", Name: "Gale Loop", BaseType: "Gold Ring"}, 0, false},
		{"magic", overlay.Item{Rarity: "magic", BaseType: "Gold Ring"}, 0, false},
		{"unknown currency", overlay.Item{Rarity: "currency", BaseType: "Mystery Orb"}, 0, false},
	}
	for _, c := range cases {
		q := QuoteItem(snap, c.item)
		if q.Found != c.found || math.Abs(q.ValueEx-c.value) > 1e-9 {
			t.Errorf("%s: got %+v, want %v %v", c.name, q, c.value, c.found)
		}
	}
	if q := QuoteItem(nil, overlay.Item{Rarity: "currency", BaseType: "Omen of Light"}); q.Found || q.ValueEx != 0 {
		t.Errorf("no snapshot: got %+v", q)
	}
}

func TestPanelRectResolutions(t *testing.T) {
	for _, client := range []image.Rectangle{
		image.Rect(0, 0, 1920, 1080),
		image.Rect(0, 0, 2560, 1440),
		image.Rect(0, 0, 3840, 2160),
		image.Rect(0, 0, 3440, 1440),          // ultrawide
		image.Rect(1920, 0, 1920+2560, 1440),  // second monitor
		image.Rect(100, 50, 100+1280, 50+720), // windowed
	} {
		w, h := client.Dx()/5, client.Dy()/2
		r := PanelRect(client, w, h)
		if !r.In(client) {
			t.Fatalf("%v: %v leaves the game", client, r)
		}
		if r.Dx() != w || r.Dy() != h {
			t.Fatalf("%v: size %v, want %dx%d", client, r.Size(), w, h)
		}
		// By the right edge, in the right half.
		if r.Min.X < client.Min.X+client.Dx()/2 {
			t.Fatalf("%v: %v is not by the right edge", client, r)
		}
		// Same share of the screen at every resolution.
		if top := float64(r.Min.Y-client.Min.Y) / float64(client.Dy()); top < 0.19 || top > 0.21 {
			t.Fatalf("%v: top at %.3f of the height", client, top)
		}
	}
	// Too tall: cut to three quarters, still inside.
	client := image.Rect(0, 0, 1920, 1080)
	r := PanelRect(client, 400, 2000)
	if r.Dy() != 810 || !r.In(client) {
		t.Fatalf("tall list: %v", r)
	}
	if !PanelRect(image.Rectangle{}, 100, 100).Empty() {
		t.Fatal("no game: no place")
	}
}

// The user's altar: Omen and Alpha's Howl deferred in the game, 158
// Tribute left, the rest cheap. With the two marked, nothing left is worth
// it: reroll.
func TestDeferredLeftOutOfPlan(t *testing.T) {
	var s Session
	now := time.Now()
	s.SetAvailable(158)
	omen := s.Add(Entry{Name: "Omen of Bartering", ValueEx: 105, Priced: true, Cost: 165}, now)
	howl := s.Add(Entry{Name: "Alpha's Howl", ValueEx: 300, Priced: true, Cost: 4000}, now)
	s.Add(Entry{Name: "Feathered Fortress", ValueEx: 2.8, Priced: true, Cost: 952}, now)
	th := Thresholds{MinValueEx: 100, MinPerK: 10}
	if Advice(s.Entries(th)) != "" {
		t.Fatal("Omen and Howl still to defer: no reroll yet")
	}
	if !s.ToggleDeferred(omen.Key) || !s.ToggleDeferred(howl.Key) {
		t.Fatal("toggle")
	}
	entries := s.Entries(th)
	for _, e := range entries {
		if e.Deferred && e.Plan != "" {
			t.Fatalf("a deferred reward gets no plan: %+v", e)
		}
	}
	if got := Advice(entries); got != AdviceReroll {
		t.Fatalf("only Pass left: got %q", got)
	}
	// Checked again, it stays deferred; toggled again, it counts again.
	s.Add(Entry{Name: "Omen of Bartering", ValueEx: 110, Priced: true, Cost: 165}, now)
	for _, e := range s.Entries(th) {
		if e.Key == omen.Key && !e.Deferred {
			t.Fatal("re-check dropped the mark")
		}
	}
	s.ToggleDeferred(omen.Key)
	if Advice(s.Entries(th)) != "" {
		t.Fatal("Omen back in play: no reroll")
	}
	if s.ToggleDeferred("nope") {
		t.Fatal("unknown key")
	}
}

func TestSetAvailableIgnoresCutDigits(t *testing.T) {
	var s Session
	s.SetAvailable(12158)
	s.SetAvailable(158) // "12." lost under the tooltip
	if s.Available() != 12158 {
		t.Fatalf("got %d", s.Available())
	}
	s.SetAvailable(11993) // 165 spent
	if s.Available() != 11993 {
		t.Fatalf("got %d", s.Available())
	}
	s.SetAvailable(13000) // more after a map
	if s.Available() != 13000 {
		t.Fatalf("got %d", s.Available())
	}
}

// Buying the Omen and the Howl at 12,158 Tribute: their costs come off at
// once, they leave the plan, and with only Pass left the list says reroll.
func TestBoughtTakesCostOff(t *testing.T) {
	var s Session
	now := time.Now()
	s.SetAvailable(12158)
	omen := s.Add(Entry{Name: "Omen of Bartering", ValueEx: 105, Priced: true, Cost: 165}, now)
	howl := s.Add(Entry{Name: "Alpha's Howl", ValueEx: 470, Priced: true, Cost: 6882}, now)
	s.Add(Entry{Name: "Skysliver", ValueEx: 14, Priced: true, Cost: 3920}, now)
	th := Thresholds{MinValueEx: 2, MinPerK: 10}
	s.ToggleBought(omen.Key)
	s.ToggleBought(howl.Key)
	if s.Available() != 12158-165-6882 {
		t.Fatalf("available %d", s.Available())
	}
	entries := s.Entries(th)
	if entries[len(entries)-1].Bought == false || entries[0].Name != "Skysliver" {
		t.Fatalf("bought rewards go last: %+v", entries)
	}
	if Advice(entries) != AdviceReroll {
		t.Fatalf("only Pass left: %q", Advice(entries))
	}
	// Undone: the cost comes back.
	s.ToggleBought(howl.Key)
	if s.Available() != 12158-165 {
		t.Fatalf("after undo: %d", s.Available())
	}
	// Deferring a bought reward undoes the purchase and takes the defer
	// cost (10% of 165, rounded up) instead.
	s.ToggleDeferred(omen.Key)
	if s.Available() != 12158-17 {
		t.Fatalf("after defer: %d", s.Available())
	}
	s.ToggleDeferred(omen.Key)
	if s.Available() != 12158 {
		t.Fatalf("after undefer: %d", s.Available())
	}
	// The next reading after the purchase (11,993) is not taken for a
	// misread.
	s.ToggleBought(omen.Key)
	s.SetAvailable(11993)
	if s.Available() != 11993 {
		t.Fatalf("reading after buy: %d", s.Available())
	}
}

// Deferring costs 10% of the cost in PoE 2: with 158 Tribute the Omen (165)
// can be deferred for 17, the Howl (6,882) neither bought nor deferred
// (689); a Defer cost read off the screen wins over the 10%.
func TestPlanDeferNeedsDeferCost(t *testing.T) {
	if DeferCost(165, 0) != 17 || DeferCost(6882, 0) != 689 || DeferCost(1000, 0) != 100 || DeferCost(1000, 120) != 120 || DeferCost(0, 0) != 0 {
		t.Fatal("DeferCost")
	}
	entries := priced([]Entry{
		{Name: "Omen of Bartering", ValueEx: 105, Priced: true, Cost: 165},
		{Name: "Alpha's Howl", ValueEx: 470, Priced: true, Cost: 6882},
		{Name: "Skysliver", ValueEx: 14, Priced: true, Cost: 3920},
	})
	Plan(entries, 158, DefaultThresholds)
	plans, _ := planOf(entries)
	if plans["Omen of Bartering"] != PlanDefer || plans["Alpha's Howl"] != PlanShort || plans["Skysliver"] != PlanPass {
		t.Fatalf("plans: %v", plans)
	}
	if Advice(entries) != "" {
		t.Fatal("a reward worth waiting for: no reroll")
	}
	// Defers come off what is left: 30 Tribute defers the Omen (17) but
	// then not a second 20-Tribute defer.
	two := priced([]Entry{
		{Name: "A", ValueEx: 100, Priced: true, Cost: 165},
		{Name: "B", ValueEx: 50, Priced: true, Cost: 200},
	})
	Plan(two, 30, DefaultThresholds)
	plans, _ = planOf(two)
	if plans["A"] != PlanDefer || plans["B"] != PlanShort {
		t.Fatalf("plans: %v", plans)
	}
}
