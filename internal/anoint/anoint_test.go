package anoint

import (
	"math"
	"strings"
	"testing"

	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

func names(list []Notable) []string {
	out := make([]string, len(list))
	for i, n := range list {
		out[i] = n.Name
	}
	return out
}

func TestEmbeddedTable(t *testing.T) {
	tab := Default()
	if tab.SchemaVersion != SchemaVersion {
		t.Fatalf("schema %d, want %d", tab.SchemaVersion, SchemaVersion)
	}
	if len(tab.Notables) < 500 {
		t.Fatalf("only %d notables", len(tab.Notables))
	}
	if tab.Source.TreeVersion == "" || tab.Source.Built == "" {
		t.Fatalf("source not recorded: %+v", tab.Source)
	}
	ids := map[int]bool{}
	for _, n := range tab.Notables {
		if n.Name == "" || n.ID <= 0 || len(n.Stats) == 0 {
			t.Errorf("incomplete notable %+v", n)
		}
		if ids[n.ID] {
			t.Errorf("duplicate id %d (%s)", n.ID, n.Name)
		}
		ids[n.ID] = true
		if len(n.Recipe) != 3 {
			t.Errorf("%s: recipe %v", n.Name, n.Recipe)
		}
		for _, k := range n.Recipe {
			if _, ok := tab.Emotion(k); !ok {
				t.Errorf("%s: emotion %q has no item", n.Name, k)
			}
		}
	}
	// The trade site's "Allocates #" option for Thaumaturgic Generator is
	// 56666 (see internal/overlay's parser test): ids must line up with it.
	if n, ok := tab.ByID(56666); !ok || n.Name != "Thaumaturgic Generator" {
		t.Fatalf("56666 = %+v %v", n, ok)
	}
}

// testTable is a small hand-made table, so search and pricing tests do not
// move with game patches.
func testTable(t *testing.T) *Table {
	t.Helper()
	tab, err := Parse([]byte(`{
	 "schema_version": 1,
	 "emotions": [
	  {"key": "Ire", "item": "Diluted Liquid Ire", "tier": "diluted"},
	  {"key": "Paranoia", "item": "Liquid Paranoia", "tier": "liquid"},
	  {"key": "Suffering", "item": "Concentrated Liquid Suffering", "tier": "concentrated"},
	  {"key": "Contempt", "item": "Potent Liquid Contempt", "tier": "potent"}
	 ],
	 "notables": [
	  {"id": 1, "name": "Escape Artist", "stats": ["20% increased Evasion Rating"], "recipe": ["Ire", "Ire", "Paranoia"]},
	  {"id": 2, "name": "Shimmering Aegis", "stats": ["30% increased maximum Energy Shield"], "recipe": ["Paranoia", "Suffering", "Ire"]},
	  {"id": 3, "name": "Fleet Footed", "stats": ["5% increased Movement Speed"], "recipe": ["Suffering", "Paranoia", "Paranoia"]},
	  {"id": 4, "name": "Deadly Precision", "stats": ["25% increased Critical Hit Chance", "10% increased Critical Damage Bonus"], "recipe": ["Ire", "Paranoia", "Suffering"]},
	  {"id": 5, "name": "Augmented Flesh", "stats": ["Grants 2 additional Skill Slots"], "recipe": ["Contempt", "Suffering", "Suffering"]},
	  {"id": 6, "name": "Kaom's Blessing", "stats": ["Offerings have 20% increased Effect"], "recipe": ["Ire", "Suffering", "Contempt"]},
	  {"id": 56666, "name": "Thaumaturgic Generator", "stats": ["Gain 1 Energy Shield per 5 maximum Mana"], "recipe": ["Paranoia", "Ire", "Suffering"]}
	 ]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	return tab
}

func TestSearch(t *testing.T) {
	tab := testTable(t)
	cases := []struct {
		query string
		want  []string // the results, in order
	}{
		{"Fleet Footed", []string{"Fleet Footed"}},
		{"fleet", []string{"Fleet Footed"}},
		{"  FLEET   footed ", []string{"Fleet Footed"}},
		{"movement speed", []string{"Fleet Footed"}},
		{"movement-speed", []string{"Fleet Footed"}},
		{"ms", []string{"Fleet Footed"}},
		// "es" is energy shield, not the start of "Escape Artist" nor the
		// "es" inside "increased".
		{"es", []string{"Shimmering Aegis", "Thaumaturgic Generator"}},
		{"crit", []string{"Deadly Precision"}},
		{"crit damage", []string{"Deadly Precision"}},
		// Name hits rank above stat hits.
		{"aegis", []string{"Shimmering Aegis"}},
		{"energy", []string{"Shimmering Aegis", "Thaumaturgic Generator"}},
		{"generator energy", []string{"Thaumaturgic Generator"}},
		{"kaom's", []string{"Kaom's Blessing"}},
		{"kaom’s blessing", []string{"Kaom's Blessing"}},
		{"skill slots", []string{"Augmented Flesh"}},
		{"nothing like this", nil},
	}
	for _, c := range cases {
		got := names(tab.Search(c.query))
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("Search(%q) = %v, want %v", c.query, got, c.want)
		}
	}
	if got := tab.Search(""); len(got) != len(tab.Notables) || got[0].Name != "Augmented Flesh" {
		t.Errorf("empty query: %v", names(got))
	}
}

func TestSearchEmbeddedExamples(t *testing.T) {
	tab := Default()
	for _, q := range []string{"movement speed", "es", "crit", "Thaumaturgic Generator"} {
		got := tab.Search(q)
		if len(got) == 0 {
			t.Errorf("Search(%q) found nothing", q)
			continue
		}
		hay := strings.ToLower(got[0].Name + " " + strings.Join(got[0].Stats, " "))
		want := map[string]string{"es": "energy shield", "crit": "critical"}[q]
		if want == "" {
			want = strings.ToLower(q)
		}
		if !strings.Contains(hay, want) {
			t.Errorf("Search(%q)[0] = %s %v", q, got[0].Name, got[0].Stats)
		}
	}
}

func snapshot(values map[string]float64, divine float64) *prices.Snapshot {
	snap := &prices.Snapshot{Rates: prices.Rates{DivineEx: divine}}
	for name, v := range values {
		snap.Currency = append(snap.Currency, prices.CurrencyPrice{Name: name, Category: "Delirium", ValueEx: v})
	}
	return snap
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestPriceRecipe(t *testing.T) {
	tab := testTable(t)
	snap := snapshot(map[string]float64{
		"Diluted Liquid Ire":            0.5,
		"Liquid Paranoia":               2,
		"Concentrated Liquid Suffering": 12,
		"Potent Liquid Contempt":        80,
	}, 400)
	p := NewPricer(tab, snap)

	n, _ := tab.ByName("Augmented Flesh")
	got := p.Price(n)
	if !got.Complete || len(got.Missing) != 0 {
		t.Fatalf("complete=%v missing=%v", got.Complete, got.Missing)
	}
	// The repeated emotion is paid twice, in the recipe's order.
	if len(got.Emotions) != 3 || got.Emotions[0].Item != "Potent Liquid Contempt" || got.Emotions[1].Item != "Concentrated Liquid Suffering" || got.Emotions[2].Item != "Concentrated Liquid Suffering" {
		t.Fatalf("emotions %+v", got.Emotions)
	}
	if !near(got.TotalEx, 104) || !near(got.TotalDiv, 104.0/400) {
		t.Fatalf("total %v ex / %v div", got.TotalEx, got.TotalDiv)
	}

	// The list's own Divine Orb price wins over the rates.
	snap.Currency = append(snap.Currency, prices.CurrencyPrice{Name: "Divine Orb", ValueEx: 200})
	if got := NewPricer(tab, snap).Price(n); !near(got.TotalDiv, 104.0/200) {
		t.Fatalf("divine from list: %v", got.TotalDiv)
	}
}

func TestPriceMissingFallback(t *testing.T) {
	tab := testTable(t)
	// No price for Liquid Paranoia; a zero price counts as none.
	snap := snapshot(map[string]float64{"Diluted Liquid Ire": 0.5, "Liquid Paranoia": 0}, 400)
	p := NewPricer(tab, snap)
	n, _ := tab.ByName("Fleet Footed") // Suffering, Paranoia, Paranoia
	got := p.Price(n)
	if got.Complete || got.TotalEx != 0 {
		t.Fatalf("complete=%v total=%v", got.Complete, got.TotalEx)
	}
	if strings.Join(got.Missing, "|") != "Concentrated Liquid Suffering|Liquid Paranoia" {
		t.Fatalf("missing %v", got.Missing)
	}
	for _, e := range got.Emotions {
		if e.Found || e.ValueEx != 0 {
			t.Fatalf("unpriced slot reported a price: %+v", e)
		}
	}

	// Partly priced: the total is what is known, flagged incomplete.
	n, _ = tab.ByName("Escape Artist") // Ire, Ire, Paranoia
	got = p.Price(n)
	if got.Complete || !near(got.TotalEx, 1) || len(got.Missing) != 1 {
		t.Fatalf("partial: %+v", got)
	}

	// No snapshot at all: nothing priced, nothing divided by zero.
	got = NewPricer(tab, nil).Price(n)
	if got.Complete || got.TotalEx != 0 || got.TotalDiv != 0 || len(got.Missing) != 2 {
		t.Fatalf("nil snapshot: %+v", got)
	}
}

func TestSortByCost(t *testing.T) {
	tab := testTable(t)
	snap := snapshot(map[string]float64{
		"Diluted Liquid Ire":            1,
		"Liquid Paranoia":               2,
		"Concentrated Liquid Suffering": 10,
	}, 400) // Contempt unpriced
	p := NewPricer(tab, snap)
	list := p.PriceAll(tab.Search(""))
	Sort(list, "cost")
	var order []string
	for _, x := range list {
		order = append(order, x.Name)
	}
	// Escape Artist 4, Deadly Precision/Shimmering Aegis/Thaumaturgic 13
	// (stable by name), Fleet Footed 14, then the two needing Contempt by
	// what is known of them (11, 20).
	want := "Escape Artist|Deadly Precision|Shimmering Aegis|Thaumaturgic Generator|Fleet Footed|Kaom's Blessing|Augmented Flesh"
	if strings.Join(order, "|") != want {
		t.Fatalf("cost order %v", order)
	}
	Sort(list, "-cost")
	if list[0].Name != "Fleet Footed" || list[len(list)-1].Complete {
		t.Fatalf("dearest first: %s ... last complete=%v", list[0].Name, list[len(list)-1].Complete)
	}
}

func TestParseAllocates(t *testing.T) {
	cases := []struct {
		raw, want string
		ok        bool
	}{
		{"Item Class: Amulets\nRarity: Rare\nEagle Choker\nAbsent Amulet\n--------\nItem Level: 80\n--------\n{ Enhancement }\nAllocates Thaumaturgic Generator — Unscalable Value\n--------\n+3 to Level of all Projectile Skills", "Thaumaturgic Generator", true},
		{"Rarity: Rare\r\nAllocates Kaom's Blessing (enchant)\r\n--------", "Kaom's Blessing", true},
		{"Allocates Fleet Footed", "Fleet Footed", true},
		{"allocates   Deadly Precision  ", "Deadly Precision", true},
		{"Item Class: Amulets\nRarity: Rare\n+20 to maximum Life", "", false},
		{"Allocates ", "", false},
	}
	for _, c := range cases {
		got, ok := ParseAllocates(c.raw)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseAllocates(%q) = %q,%v want %q,%v", c.raw, got, ok, c.want, c.ok)
		}
	}
}

func TestByStatID(t *testing.T) {
	tab := testTable(t)
	if n, ok := tab.ByStatID("enchant.stat_2954116742|56666"); !ok || n.Name != "Thaumaturgic Generator" {
		t.Fatalf("enchant option: %+v %v", n, ok)
	}
	for _, id := range []string{"explicit.stat_2954116742|56666", "enchant.stat_2954116742", "enchant.stat_2954116742|999999", ""} {
		if n, ok := tab.ByStatID(id); ok {
			t.Errorf("ByStatID(%q) = %s", id, n.Name)
		}
	}
	if n, ok := tab.ByName("  thaumaturgic generator "); !ok || n.ID != 56666 {
		t.Fatalf("ByName: %+v %v", n, ok)
	}
}

// The price check finds the anoint through the item parser: the catalog's
// "Allocates #" option carries the passive skill id.
func TestAnointThroughItemParser(t *testing.T) {
	raw := "Item Class: Amulets\nRarity: Rare\nEagle Choker\nAbsent Amulet\n--------\nItem Level: 80\n--------\n{ Enhancement }\nAllocates Thaumaturgic Generator — Unscalable Value\n--------\n+3 to Level of all Projectile Skills"
	catalog := overlay.Catalog{Stats: []overlay.StatGroup{{ID: "enchant", Entries: []overlay.StatEntry{
		{ID: "enchant.stat_2954116742|56666", Text: "Allocates Thaumaturgic Generator", Type: "enchant"},
	}}}}
	item, err := overlay.ParseItem(raw, catalog)
	if err != nil {
		t.Fatal(err)
	}
	var found Notable
	for _, mod := range item.Mods {
		if n, ok := Default().ByStatID(mod.StatID); ok && mod.Type == "enchant" {
			found = n
		}
	}
	if found.Name != "Thaumaturgic Generator" {
		t.Fatalf("mods %+v", item.Mods)
	}
}
