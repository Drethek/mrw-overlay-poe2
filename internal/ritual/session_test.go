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
	got := s.Entries()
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
	for _, e := range s.Entries() {
		if e.Cost == 800 && (e.ValueEx != 6 || e.Defer != 200) {
			t.Fatalf("the second check must replace the first, keeping its Defer cost: %+v", e)
		}
	}
	s.Clear()
	if s.Len() != 0 || s.Available() != 0 || len(s.Entries()) != 0 {
		t.Fatal("Clear must empty the session")
	}
}

func TestPlanBuyDefer(t *testing.T) {
	entries := []Entry{
		{Name: "A", ValueEx: 30, Priced: true, Cost: 1000},
		{Name: "B", ValueEx: 100, Priced: true, Cost: 5000},
		{Name: "C", ValueEx: 10, Priced: true, Cost: 1500},
		{Name: "D", Cost: 500}, // unpriced
		{Name: "E", ValueEx: 50, Priced: true},
	}
	for i := range entries {
		entries[i].PerK, _ = ValuePerK(entries[i].ValueEx, entries[i].Cost)
	}
	Sort(entries)
	Plan(entries, 3000)
	plans := map[string]string{}
	affordable := map[string]bool{}
	for _, e := range entries {
		plans[e.Name], affordable[e.Name] = e.Plan, e.Affordable
	}
	// A (30/1k) is bought, leaving 2,000; B (20/1k) costs 5,000: defer;
	// C (6.7/1k) fits the 2,000 left: buy.
	if plans["A"] != PlanBuy || plans["B"] != PlanDefer || plans["C"] != PlanBuy {
		t.Fatalf("plans: %v", plans)
	}
	if plans["D"] != "" || plans["E"] != "" {
		t.Fatalf("unpriced or uncosted rewards get no plan: %v", plans)
	}
	if !affordable["D"] || affordable["B"] || affordable["E"] {
		t.Fatalf("affordable: %v", affordable)
	}

	Plan(entries, 0)
	for _, e := range entries {
		if e.Plan != "" || e.Affordable {
			t.Fatalf("Tribute unknown: no plan expected, got %+v", e)
		}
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
