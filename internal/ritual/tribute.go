// Package ritual weighs the rewards of a Ritual altar against their Tribute
// cost: the Tribute figures read off the screen (the hovered reward's cost,
// its Defer cost, the Tribute the player has), the worth of a reward per
// 1,000 Tribute, and the list of rewards checked at the current altar.
//
// Everything here is pure: the screen is read by the caller (once, on a
// shortcut), so nothing in the package polls or keeps a goroutine.
package ritual

import (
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

// candidate is a line that names a Tribute figure, with its amount.
type candidate struct {
	line   overlay.OcrLine
	kinds  int
	amount int
}

// ReadTribute finds the Tribute figures among the lines read off the game
// (screen pixels) with the cursor at cursorX, cursorY.
//
// The Tribute the player has is the topmost line naming Tribute without a
// cost (the altar's header). The hovered reward's cost is the line naming a
// cost nearest the cursor (the tooltip opens beside it); without a "cost"
// word, the nearest other line naming Tribute, never the header. A line
// naming Defer is the Defer cost.
// The amount may stand on the line itself or, after the Tribute icon, as a
// line of its own on the same row.
func ReadTribute(lines []overlay.OcrLine, cursorX, cursorY float64) Tribute {
	var found []candidate
	for i, line := range lines {
		kinds := lineWords(line.Text)
		if kinds == 0 {
			continue
		}
		n, ok := ParseAmount(stripWords(line.Text))
		if !ok {
			n, ok = amountBeside(lines, i)
		}
		if ok {
			found = append(found, candidate{line, kinds, n})
		}
	}
	var t Tribute
	// The header: the topmost line naming Tribute but no cost. It is the
	// Tribute the player has and never a reward's cost, even when no cost
	// was read (a wrong cost would rank the list wrong; none shows as
	// such).
	header := -1
	for i, c := range found {
		if c.kinds&wordTribute == 0 || c.kinds&(wordCost|wordDefer) != 0 {
			continue
		}
		if header < 0 || c.line.Y < found[header].line.Y {
			header = i
		}
	}
	costAt, deferAt := -1, -1
	for pass := 0; pass < 2 && costAt < 0; pass++ {
		best := math.Inf(1)
		for i, c := range found {
			if c.kinds&wordDefer != 0 || i == header {
				continue
			}
			// First pass: lines naming a cost; then any Tribute line.
			if pass == 0 && c.kinds&wordCost == 0 {
				continue
			}
			if d := distance(c.line, cursorX, cursorY); d < best {
				best, costAt = d, i
			}
		}
	}
	best := math.Inf(1)
	for i, c := range found {
		if c.kinds&wordDefer == 0 {
			continue
		}
		if d := distance(c.line, cursorX, cursorY); d < best {
			best, deferAt = d, i
		}
	}
	if costAt >= 0 {
		t.Cost = found[costAt].amount
	}
	if deferAt >= 0 {
		t.Defer = found[deferAt].amount
	}
	if header >= 0 {
		t.Available = found[header].amount
	}
	return t
}

// ReadTributeText finds the cost figures in item text copied from the
// game, for a client that writes them there ("Tribute Cost: 1,250"). It has
// no geometry, so the Tribute the player has is never taken from it.
func ReadTributeText(text string) Tribute {
	var t Tribute
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		kinds := lineWords(line)
		if kinds&(wordTribute|wordDefer) == 0 {
			continue
		}
		n, ok := ParseAmount(stripWords(line))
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
