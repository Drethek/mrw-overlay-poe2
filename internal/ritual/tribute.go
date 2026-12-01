// Package ritual weighs the rewards of a Ritual altar against their Tribute
// cost: the Tribute figures read off the screen (the hovered reward's cost,
// its Defer cost, the Tribute the player has), the worth of a reward per
// 1,000 Tribute, and the list of rewards checked at the current altar.
//
// Everything here is pure: the screen is read by the caller (once, on a
// shortcut), so nothing in the package polls or keeps a goroutine.
package ritual

import (
	"image"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"poe2filter/internal/overlay"
)

// Tribute is what was read of a reward's price at the altar. A zero field
// was not read.
type Tribute struct {
	// Cost is the Tribute the hovered reward costs.
	Cost int `json:"cost"`
	// Defer is the Tribute deferring it costs, when the game shows it.
	Defer int `json:"defer"`
	// Available is the Tribute the player has, from the altar's header.
	Available int `json:"available"`
}

// maxTribute bounds a believable amount: a misread that runs two numbers
// together is dropped rather than shown as a price.
const maxTribute = 10_000_000

// amountRE finds an amount in a line: digits, or the letters the
// recognizer reads for them, with thousands separators ("1,250", "1.250",
// "1 250", "l,25O") and an optional "k" ("12.5k").
var amountRE = regexp.MustCompile(`[0-9OoIl|SBZ][0-9OoIl|SBZ.,' \x{00A0}\x{202F}]*[0-9OoIl|SBZ]\s*[kK]?\b|[0-9]\s*[kK]?\b`)

// ocrDigit maps what the recognizer reads in the game's numbers to digits.
// Only a run that already holds a real digit is mapped, so a word is never
// turned into a number.
var ocrDigit = strings.NewReplacer("O", "0", "o", "0", "I", "1", "l", "1", "|", "1", "S", "5", "B", "8", "Z", "2")

// ParseAmount reads a Tribute amount out of OCR text: the first run of
// digits in it, tolerant of separators, misread digits and a "k" suffix.
// ok is false when the text holds no believable amount.
func ParseAmount(text string) (int, bool) {
	for _, m := range amountRE.FindAllString(text, -1) {
		if n, ok := amount(m); ok {
			return n, true
		}
	}
	return 0, false
}

func amount(run string) (int, bool) {
	run = strings.TrimSpace(run)
	if !strings.ContainsAny(run, "0123456789") {
		return 0, false
	}
	thousands := false
	if last := run[len(run)-1]; last == 'k' || last == 'K' {
		thousands = true
		run = strings.TrimSpace(run[:len(run)-1])
	}
	run = ocrDigit.Replace(run)
	if thousands {
		// "12.5k" or "12,5k": the separator is a decimal point here.
		f, err := strconv.ParseFloat(strings.NewReplacer(",", ".", " ", "", "'", "").Replace(run), 64)
		if err != nil || f <= 0 {
			return 0, false
		}
		return checked(int(math.Round(f * 1000)))
	}
	// A space may part thousands ("1 250") or two numbers; groups after
	// the first must be three digits.
	groups := strings.FieldsFunc(run, func(r rune) bool { return r == ',' || r == '.' || r == '\'' || unicode.IsSpace(r) })
	if len(groups) == 0 {
		return 0, false
	}
	digits := groups[0]
	for i, g := range groups[1:] {
		if len(g) != 3 {
			// A lone digit before a longer number is the icon misread
			// ("2 1250", "2 1,250"): the number after it is the amount.
			if len(digits) == 1 {
				if n, ok := amount(strings.Join(groups[i+1:], ",")); ok {
					return n, true
				}
			}
			break
		}
		digits += g
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0, false
	}
	return checked(n)
}

func checked(n int) (int, bool) {
	if n <= 0 || n > maxTribute {
		return 0, false
	}
	return n, true
}

// word kinds a Tribute line may carry.
const (
	wordTribute = 1 << iota
	wordCost
	wordDefer
)

// fold is a line's text as its words are matched: capitals, the letters
// the recognizer confuses with digits written as letters.
var fold = strings.NewReplacer("0", "O", "1", "I", "|", "I", "5", "S", "8", "B")

// lineWords tells which of the Tribute words a line holds. The recognizer's
// digit-for-letter misreads are folded back ("TR1BUTE", "C0ST"), and only
// TRIBUTE, long enough to stay apart from other words, is forgiven one more
// misread letter ("TRIBUT"). Item modifiers must not pass for these words:
// "Attributes" is two letters from "Tributes", "Cast" and "Most" one from
// "Cost", and a unique's tooltip is full of them.
func lineWords(text string) int {
	kinds := 0
	for _, field := range strings.FieldsFunc(strings.ToUpper(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '|'
	}) {
		w := fold.Replace(field)
		switch {
		case strings.Contains(w, "ATTRIB"):
		case near(w, "TRIBUTE", 1) || near(w, "TRIBUTES", 1):
			kinds |= wordTribute
		case w == "DEFER" || w == "DEFERS" || w == "DEFERRED" || near(w, "DEFERRING", 1):
			kinds |= wordDefer
		case w == "COST" || w == "COSTS":
			kinds |= wordCost
		}
	}
	return kinds
}

func near(word, want string, allowed int) bool {
	if abs(len(word)-len(want)) > allowed {
		return false
	}
	return editDistance(word, want) <= allowed
}

// multiplierRE is the cost as the Ritual tooltip writes it, the amount
// with an "x" before the Tribute icon: "952x", "1.250x", "165 x".
var multiplierRE = regexp.MustCompile(`(?:^|[^0-9A-Za-z])([0-9OoIl|SBZ.,']*[0-9][0-9OoIl|SBZ.,']*)\s?[xX×](?:[^A-Za-z]|$)`)

// multiplied is the amount of a line written as a cost ("952x Tribute").
func multiplied(text string) (int, bool) {
	for _, m := range multiplierRE.FindAllStringSubmatch(text, -1) {
		if n, ok := amount(m[1]); ok {
			return n, true
		}
	}
	return 0, false
}

// lineAmount is a line's amount, the "x" of a cost taken off ("952x").
func lineAmount(text string) (int, bool) {
	if n, ok := multiplied(text); ok {
		return n, true
	}
	return ParseAmount(stripWords(text))
}

// ReadTribute finds the Tribute figures among the lines read off the game
// (screen pixels) with the cursor at cursorX, cursorY.
//
// PoE 2's Ritual tooltip ends with a "Cost:" line and, under it, the
// amount with an "x" and the Tribute icon: "952x Tribute". The altar's
// header writes what the player has with no "x": "12.158 Tribute". So the
// cost is, in that order of trust, the nearest line to the cursor written
// "<n>x Tribute"; the line right under a "Cost:" line; a "Cost" line with
// its amount on it. The Tribute the player has is the topmost other line
// naming Tribute with an amount: it is never taken as a cost, even when no
// cost was read (a wrong cost would rank the list wrong; none shows as
// such). A line naming Defer is the Defer cost.
func ReadTribute(lines []overlay.OcrLine, cursorX, cursorY float64) Tribute {
	kinds := make([]int, len(lines))
	for i, line := range lines {
		kinds[i] = lineWords(line.Text)
	}
	var t Tribute
	costAt := -1
	nearest := func(ok func(i int) (int, bool)) {
		best := math.Inf(1)
		for i, line := range lines {
			if kinds[i]&wordDefer != 0 {
				continue
			}
			n, found := ok(i)
			if !found {
				continue
			}
			if d := distance(line, cursorX, cursorY); d < best {
				best, costAt, t.Cost = d, i, n
			}
		}
	}
	// "952x Tribute": the cost's own shape.
	nearest(func(i int) (int, bool) {
		if kinds[i]&wordTribute == 0 {
			return 0, false
		}
		return multiplied(lines[i].Text)
	})
	// The line under "Cost:", the Tribute word or its "x" misread.
	if costAt < 0 {
		nearest(func(i int) (int, bool) {
			if !underCost(lines, kinds, i) {
				return 0, false
			}
			if n, ok := multiplied(lines[i].Text); ok {
				return n, true
			}
			if kinds[i]&wordTribute != 0 {
				return ParseAmount(stripWords(lines[i].Text))
			}
			return 0, false
		})
	}
	// "Cost: 952 Tribute" on one line, or its amount boxed apart.
	if costAt < 0 {
		nearest(func(i int) (int, bool) {
			if kinds[i]&wordCost == 0 {
				return 0, false
			}
			if n, ok := ParseAmount(stripWords(lines[i].Text)); ok {
				return n, true
			}
			return amountBeside(lines, i)
		})
	}
	best := math.Inf(1)
	for i, line := range lines {
		if kinds[i]&wordDefer == 0 {
			continue
		}
		n, ok := lineAmount(line.Text)
		if !ok {
			n, ok = amountBeside(lines, i)
		}
		if d := distance(line, cursorX, cursorY); ok && d < best {
			best, t.Defer = d, n
		}
	}
	top := math.Inf(1)
	for i, line := range lines {
		if i == costAt || kinds[i]&wordTribute == 0 || kinds[i]&wordDefer != 0 {
			continue
		}
		if _, ok := multiplied(line.Text); ok || underCost(lines, kinds, i) {
			continue // a cost, of this reward or another tooltip's
		}
		n, ok := ParseAmount(stripWords(line.Text))
		if !ok {
			n, ok = amountBeside(lines, i)
		}
		if ok && line.Y < top {
			top, t.Available = line.Y, n
		}
	}
	return t
}

// ReadTributeIn is ReadTribute with the game's client area (screen
// pixels) known. The Tribute the player has is then taken first from the
// counter at the bottom centre of the screen, above the skill bar: a bare
// number ("12.158") in large type that no tooltip covers. The header beside
// the reroll button is often half under the hovered reward's tooltip and
// loses digits ("158" for "12.158"); it is used only without the counter.
func ReadTributeIn(lines []overlay.OcrLine, cursorX, cursorY float64, client image.Rectangle) Tribute {
	t := ReadTribute(lines, cursorX, cursorY)
	if n, ok := bottomCounter(lines, client); ok {
		t.Available = n
	}
	return t
}

// bottomCounter is the Tribute counter at the bottom centre of the client
// area: a line of digits and separators only, centred within 6% of the
// width from the middle, in the bottom 15% of the height; the lowest such.
func bottomCounter(lines []overlay.OcrLine, client image.Rectangle) (int, bool) {
	if client.Empty() {
		return 0, false
	}
	midX := float64(client.Min.X+client.Max.X) / 2
	w, h := float64(client.Dx()), float64(client.Dy())
	best, bestY, found := 0, math.Inf(-1), false
	for _, l := range lines {
		cx, cy := l.X+l.W/2, l.Y+l.H/2
		if math.Abs(cx-midX) > 0.06*w || cy < float64(client.Min.Y)+0.85*h || cy > float64(client.Max.Y) {
			continue
		}
		if strings.TrimFunc(l.Text, func(r rune) bool {
			return unicode.IsDigit(r) || r == '.' || r == ',' || r == '\'' || unicode.IsSpace(r)
		}) != "" {
			continue // a word, a "1.783/1.783", a skill key
		}
		if n, ok := ParseAmount(l.Text); ok && cy > bestY {
			best, bestY, found = n, cy, true
		}
	}
	return best, found
}

// underCost tells a line standing right under a "Cost" line that carries
// no amount itself: the tooltip's cost amount.
func underCost(lines []overlay.OcrLine, kinds []int, i int) bool {
	l := lines[i]
	for j, c := range lines {
		if j == i || kinds[j]&wordCost == 0 {
			continue
		}
		if _, ok := ParseAmount(stripWords(c.Text)); ok {
			continue
		}
		gap := l.Y - (c.Y + c.H)
		if gap < -0.3*c.H || gap > 1.5*c.H {
			continue
		}
		// Centred under it, or starting near its left edge.
		if math.Abs((l.X+l.W/2)-(c.X+c.W/2)) <= max(l.W, c.W) || math.Abs(l.X-c.X) <= 3*c.H {
			return true
		}
	}
	return false
}

// ReadTributeText finds the cost figures in item text copied from the
// game, for a client that writes them there ("Cost:" then "952x Tribute",
// or "Tribute Cost: 1,250"). It has no geometry, so the Tribute the player
// has is never taken from it.
func ReadTributeText(text string) Tribute {
	var t Tribute
	afterCost := false
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		kinds := lineWords(line)
		under := afterCost
		afterCost = false
		if kinds&wordCost != 0 {
			if _, ok := ParseAmount(stripWords(line)); !ok {
				afterCost = true
				continue
			}
		}
		if kinds&(wordTribute|wordDefer) == 0 && !under {
			continue
		}
		n, ok := lineAmount(line)
		if !ok {
			continue
		}
		switch {
		case kinds&wordDefer != 0:
			if t.Defer == 0 {
				t.Defer = n
			}
		case t.Cost == 0:
			t.Cost = n
		}
	}
	return t
}

// stripWords takes the letters off a line, leaving what may be its amount,
// so "TRIBUTE" never lends its I to the number. A run of letters that holds
// a digit is kept: it is a misread number ("l,25O").
func stripWords(text string) string {
	var b strings.Builder
	for _, field := range strings.Fields(text) {
		if !strings.ContainsAny(field, "0123456789") && isWord(field) {
			b.WriteString(" ")
			continue
		}
		b.WriteString(" " + field)
	}
	return b.String()
}

// isWord tells a field of letters (and the punctuation around them) from a
// number: three letters or more, or a short field without digits.
func isWord(field string) bool {
	letters := 0
	for _, r := range field {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	return letters >= 2 || letters == len([]rune(field))
}

// amountBeside is a number standing alone on the row of lines[i], to its
// right: the game draws the Tribute icon between the word and the amount,
// and the recognizer may box them apart.
func amountBeside(lines []overlay.OcrLine, i int) (int, bool) {
	l := lines[i]
	best, bestGap, found := 0, math.Inf(1), false
	for j, o := range lines {
		if j == i || math.Abs((o.Y+o.H/2)-(l.Y+l.H/2)) > 0.6*l.H {
			continue
		}
		gap := o.X - l.Right()
		if gap < -0.5*l.H || gap > 15*l.H {
			continue
		}
		if lineWords(o.Text) != 0 {
			continue
		}
		if n, ok := ParseAmount(o.Text); ok && gap < bestGap {
			best, bestGap, found = n, gap, true
		}
	}
	return best, found
}

// distance weighs a line's gap to the cursor; the tooltip's lines lie
// under one another, so height and width count alike here.
func distance(l overlay.OcrLine, x, y float64) float64 {
	return math.Hypot(l.X+l.W/2-x, l.Y+l.H/2-y)
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
