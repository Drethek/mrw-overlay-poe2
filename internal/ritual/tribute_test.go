package ritual

import (
	"image"
	"testing"

	"poe2filter/internal/overlay"
)

func TestParseAmountNoisy(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"1,250", 1250, true},
		{"1.250", 1250, true},
		{"1 250", 1250, true},
		{"1'250", 1250, true},
		{"l,25O", 1250, true},  // l for 1, O for 0
		{"I2OO", 1200, true},   // I for 1, O for 0
		{"3S0", 350, true},     // S for 5
		{"12.5k", 12500, true}, // thousands suffix
		{"4k", 4000, true},
		{"  845 ", 845, true},
		{"Cost: 2,10O", 2100, true},
		{"2 1250", 1250, true}, // the Tribute icon misread as "2" before the amount
		{"2 1,250", 1250, true},
		{"", 0, false},
		{"Tribute", 0, false},     // a word is never a number
		{"OIL", 0, false},         // letters alone are not digits
		{"0", 0, false},           // nothing costs no Tribute
		{"99999999999", 0, false}, // runs two numbers together
	}
	for _, c := range cases {
		got, ok := ParseAmount(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestLineWordsTolerant(t *testing.T) {
	cases := map[string]int{
		"Tribute Cost: 1,250":      wordTribute | wordCost,
		"TR1BUTE 845":              wordTribute,
		"Tribut: 845":              wordTribute,
		"C0ST 400":                 wordCost,
		"Defer: 120":               wordDefer,
		"DEFERS 120":               wordDefer,
		"Divine Orb":               0,
		"+58 to all Attributes":    0,
		"+12 to Attribute":         0,
		"20% increased Cast Speed": 0,
		"Most of your damage":      0,
		"Lost 2 charges":           0,
		"1,250":                    0,
	}
	for in, want := range cases {
		if got := lineWords(in); got != want {
			t.Errorf("lineWords(%q) = %b, want %b", in, got, want)
		}
	}
}

// A 1440p Ritual window: the header with the player's Tribute at the top,
// the hovered reward's tooltip beside the cursor with its cost and the Defer
// cost under it.
func TestReadTributeTooltipAndHeader(t *testing.T) {
	lines := []overlay.OcrLine{
		{Text: "RITUAL", X: 1150, Y: 180, W: 260, H: 40},
		{Text: "Tribute: 4,82O", X: 1120, Y: 240, W: 320, H: 30},
		{Text: "OMEN OF LIGHT", X: 1500, Y: 600, W: 320, H: 32},
		{Text: "Stack Size: 1/10", X: 1500, Y: 650, W: 260, H: 26},
		{Text: "Cost: l,25O Tribute", X: 1500, Y: 780, W: 300, H: 26},
		{Text: "Defer: 3OO", X: 1500, Y: 815, W: 200, H: 26},
	}
	got := ReadTribute(lines, 1450, 620)
	want := Tribute{Cost: 1250, Defer: 300, Available: 4820}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// The amount boxed apart from its word by the Tribute icon between them.
func TestReadTributeAmountBesideWord(t *testing.T) {
	lines := []overlay.OcrLine{
		{Text: "Tribute Cost", X: 900, Y: 500, W: 150, H: 20},
		{Text: "1,840", X: 1080, Y: 501, W: 60, H: 19},
		{Text: "9,999", X: 1080, Y: 560, W: 60, H: 19}, // another row
	}
	got := ReadTribute(lines, 950, 450)
	if got.Cost != 1840 || got.Defer != 0 || got.Available != 0 {
		t.Fatalf("got %+v", got)
	}
}

// Without a cost line nothing is taken for the cost: the header's Tribute
// is what the player has, never a price.
func TestReadTributeWithoutCostWord(t *testing.T) {
	lines := []overlay.OcrLine{
		{Text: "Tribute 6,000", X: 600, Y: 100, W: 200, H: 22},
	}
	got := ReadTribute(lines, 690, 480)
	if got != (Tribute{Available: 6000}) {
		t.Fatalf("got %+v", got)
	}
}

// PoE 2's real layouts at 2560x1440 (from in-game screenshots): the
// tooltip ends with "Cost:" and "<n>x [icon] Tribute" under it; the header
// writes "12.158 Tribute" with a dot for thousands, and a tooltip may open
// over it, its "Cost:" on the header's row.
func TestReadTributeRealLayouts(t *testing.T) {
	header := overlay.OcrLine{Text: "12.158 TRIBUTE", X: 762, Y: 290, W: 220, H: 28}
	cases := []struct {
		name   string
		lines  []overlay.OcrLine
		cx, cy float64
		want   Tribute
	}{
		{"unique, tooltip in the middle", []overlay.OcrLine{
			header,
			{Text: "FEATHERED FORTRESS", X: 1150, Y: 12, W: 280, H: 30},
			{Text: "+20 to Strength", X: 1190, Y: 312, W: 190, H: 24},
			{Text: "+29% to Cold Resistance", X: 1150, Y: 400, W: 270, H: 24},
			{Text: "COST:", X: 1250, Y: 512, W: 60, H: 24},
			{Text: "952X @ TRIBUTE", X: 1195, Y: 547, W: 170, H: 24},
		}, 700, 700, Tribute{Cost: 952, Available: 12158}},
		{"omen, tooltip over the header", []overlay.OcrLine{
			{Text: "OMEN OF BARTERING", X: 450, Y: 52, W: 280, H: 30},
			{Text: "Stack Size: 1/10", X: 500, Y: 104, W: 170, H: 24},
			{Text: "COST:", X: 555, Y: 286, W: 60, H: 24},
			header,
			{Text: "165x TRIBUTE", X: 495, Y: 320, W: 180, H: 24},
		}, 590, 420, Tribute{Cost: 165, Available: 12158}},
		{"dot thousands in the cost", []overlay.OcrLine{
			header,
			{Text: "ALKEM EIRA", X: 400, Y: 350, W: 200, H: 30},
			{Text: "+57 to maximum Mana", X: 350, Y: 666, W: 260, H: 24},
			{Text: "COST:", X: 450, Y: 778, W: 60, H: 24},
			{Text: "1.377X TRIBUTE", X: 380, Y: 812, W: 200, H: 24},
		}, 480, 880, Tribute{Cost: 1377, Available: 12158}},
		{"icon read as a letter, x lost", []overlay.OcrLine{
			header,
			{Text: "Cost:", X: 450, Y: 778, W: 60, H: 24},
			{Text: "1.377 ® Tribute", X: 380, Y: 812, W: 200, H: 24},
		}, 480, 880, Tribute{Cost: 1377, Available: 12158}},
	}
	for _, c := range cases {
		if got := ReadTribute(c.lines, c.cx, c.cy); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestReadTributeTextCostLine(t *testing.T) {
	got := ReadTributeText("Rarity: Unique\nFeathered Fortress\nCrescent Targe\n--------\n+58 to all Attributes\n--------\nCost:\n952x Tribute\n")
	if got.Cost != 952 {
		t.Fatalf("got %+v", got)
	}
}

func TestReadTributeNothing(t *testing.T) {
	lines := []overlay.OcrLine{{Text: "Divine Orb", X: 10, Y: 10, W: 100, H: 20}, {Text: "Stack Size: 1/20", X: 10, Y: 40, W: 120, H: 20}}
	if got := ReadTribute(lines, 0, 0); got != (Tribute{}) {
		t.Fatalf("got %+v", got)
	}
}

func TestReadTributeText(t *testing.T) {
	text := "Item Class: Stackable Currency\r\nRarity: Currency\r\nDivine Orb\r\n--------\r\nStack Size: 1/20\r\n--------\r\nTribute Cost: 2,400\r\nDefer Cost: 600\r\n"
	got := ReadTributeText(text)
	if got.Cost != 2400 || got.Defer != 600 || got.Available != 0 {
		t.Fatalf("got %+v", got)
	}
	if got := ReadTributeText("Item Class: Rings\nRarity: Rare\nGale Loop\nRuby Ring\n"); got != (Tribute{}) {
		t.Fatalf("plain item: got %+v", got)
	}
}

// A unique's tooltip: its modifiers name Attributes and Cast Speed beside
// numbers, and must not be read as the cost; the header alone is never the
// cost either.
func TestReadTributeIgnoresModifiersAndHeader(t *testing.T) {
	lines := []overlay.OcrLine{
		{Text: "Tribute: 12,158", X: 1120, Y: 240, W: 320, H: 30},
		{Text: "FROSTBREATH", X: 1500, Y: 600, W: 300, H: 32},
		{Text: "+58 to all Attributes", X: 1500, Y: 700, W: 300, H: 26},
		{Text: "20% increased Cast Speed", X: 1500, Y: 730, W: 320, H: 26},
		{Text: "+1 to Level of all Minion Skills", X: 1500, Y: 760, W: 360, H: 26},
	}
	got := ReadTribute(lines, 1450, 620)
	if got != (Tribute{Available: 12158}) {
		t.Fatalf("got %+v, want only the header's Tribute", got)
	}
}

// The screenshots' bottom-centre counter (2560x1440): "12.158" above the
// skill bar wins over a header half under the tooltip ("158 TRIBUTE"); the
// life and mana figures and skill keys beside it are not taken.
func TestReadTributeInBottomCounter(t *testing.T) {
	client := image.Rect(0, 0, 2560, 1440)
	lines := []overlay.OcrLine{
		{Text: "158 TRIBUTE", X: 840, Y: 290, W: 140, H: 28}, // header, "12." under the tooltip
		{Text: "COST:", X: 555, Y: 286, W: 60, H: 24},
		{Text: "165x TRIBUTE", X: 495, Y: 320, W: 180, H: 24},
		{Text: "1.783/1.783", X: 160, Y: 1055, W: 110, H: 22},
		{Text: "12.158", X: 1235, Y: 1374, W: 90, H: 30},
		{Text: "5/5", X: 1710, Y: 1355, W: 30, H: 20},
		{Text: "1", X: 340, Y: 1410, W: 10, H: 16},
	}
	got := ReadTributeIn(lines, 590, 420, client)
	if got.Cost != 165 || got.Available != 12158 {
		t.Fatalf("got %+v", got)
	}
	// No counter on screen: the header's reading stands.
	if got := ReadTributeIn(lines[:3], 590, 420, client); got.Available != 158 {
		t.Fatalf("header only: got %+v", got)
	}
	// No client area known: as ReadTribute.
	if got := ReadTributeIn(lines, 590, 420, image.Rectangle{}); got.Available != 158 {
		t.Fatalf("no client: got %+v", got)
	}
}
