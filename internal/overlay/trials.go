package overlay

import (
	_ "embed"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"
	"sync"
)

// trialsJSON lists the modifiers of the two Ascendancy trials the danger
// warnings know: Trial of the Sekhemas Afflictions and Boons, and Trial of
// Chaos modifiers and wagers. See docs/trial-warnings.md for its schema and
// how to refresh it after a patch.
//
//go:embed data/trials.json
var trialsJSON []byte

// The warning tiers a trial modifier can be given. TrialIgnore draws
// nothing.
const (
	TrialDanger  = "danger"
	TrialCaution = "caution"
	TrialHelpful = "helpful"
	TrialIgnore  = "ignore"
)

// TrialTiers are the tiers, worst first.
var TrialTiers = []string{TrialDanger, TrialCaution, TrialHelpful, TrialIgnore}

// TrialModifier is one modifier as the game names it. Trial is "sekhemas"
// or "chaos"; Kind is "affliction" or "boon" in the Sekhemas, "debuff",
// "monster", "hazard" or "wager" in the Trial of Chaos. Rank is "minor" or
// "major" for the Sekhemas, the numerals a Trial of Chaos family comes in
// ("I-V"), or "". Effect is a short summary for the label, not the game's
// exact wording. Default is the tier a player who changed nothing gets.
// Aliases are other spellings to match (an older name, a shortened one).
type TrialModifier struct {
	ID      string   `json:"id"`
	Trial   string   `json:"trial"`
	Kind    string   `json:"kind"`
	Name    string   `json:"name"`
	Rank    string   `json:"rank"`
	Effect  string   `json:"effect"`
	Default string   `json:"default"`
	Aliases []string `json:"aliases,omitempty"`
}

var trialModifiers = sync.OnceValue(func() []TrialModifier {
	var table struct {
		Modifiers []TrialModifier `json:"modifiers"`
	}
	_ = json.Unmarshal(trialsJSON, &table)
	return table.Modifiers
})

// TrialModifiers is the whole list, for the settings page.
func TrialModifiers() []TrialModifier {
	return slices.Clone(trialModifiers())
}

// TrialTier is the tier the player gave a modifier, else its default.
func TrialTier(m TrialModifier, overrides map[string]string) string {
	if t, ok := overrides[m.ID]; ok && slices.Contains(TrialTiers, t) {
		return t
	}
	if slices.Contains(TrialTiers, m.Default) {
		return m.Default
	}
	return TrialCaution
}

// TrialMatch is a modifier found on the screen: its box is the text read
// for it, in the pixels the lines came in. Numeral is the rank read after a
// Trial of Chaos name ("III"), "" when none was. Text is what was read.
type TrialMatch struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Trial   string  `json:"trial"`
	Kind    string  `json:"kind"`
	Effect  string  `json:"effect"`
	Tier    string  `json:"tier"`
	Numeral string  `json:"numeral"`
	Text    string  `json:"text"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	W       float64 `json:"w"`
	H       float64 `json:"h"`
}

// trialNumeralRE is a rank after a Trial of Chaos name, as the recognizer
// may read it ("III", "Ill", "1V", "|I").
var trialNumeralRE = regexp.MustCompile(`^[IiLl1|]{1,3}[Vv]?$|^[Vv][IiLl1|]{0,3}$`)

// trialNumeralFold turns a misread numeral back into roman letters.
var trialNumeralFold = strings.NewReplacer("l", "I", "L", "I", "i", "I", "1", "I", "|", "I", "v", "V")

// splitTrialNumeral takes a rank numeral off the end of a line.
func splitTrialNumeral(text string) (string, string) {
	fields := strings.Fields(text)
	if len(fields) < 2 || !trialNumeralRE.MatchString(fields[len(fields)-1]) {
		return text, ""
	}
	return strings.Join(fields[:len(fields)-1], " "), trialNumeralFold.Replace(fields[len(fields)-1])
}

// trialKey is a line as trial names are matched: ocrKey's capitals and
// digits, so case, spaces, apostrophes ("Garukhan’s", "Garukhans") and the
// recognizer's stray marks do not count.
func trialKey(text string) string {
	return ocrKey(text)
}

type trialName struct {
	key string
	mod int
}

var trialNames = sync.OnceValue(func() []trialName {
	var out []trialName
	for i, m := range trialModifiers() {
		for _, name := range append([]string{m.Name}, m.Aliases...) {
			if key := trialKey(name); len(key) >= 4 {
				out = append(out, trialName{key, i})
			}
		}
	}
	// Longer names first: "Wager of Chaos" must not take a line that reads
	// a longer name holding it.
	slices.SortStableFunc(out, func(a, b trialName) int { return len(b.key) - len(a.key) })
	return out
})

// trialSlack is how far past a name a line may run and still be that name:
// a word the game prints with it ("Affliction", a cost) or the noise of an
// icon beside it, but not a sentence that merely mentions it.
const trialSlack = 14

// matchTrialKey names the modifier a line's key holds, or -1. The whole
// line is tried first; then the name anywhere in it, one misread letter in
// seven forgiven (none under seven letters).
func matchTrialKey(key string) int {
	if len(key) < 4 {
		return -1
	}
	names := trialNames()
	for _, n := range names {
		if n.key == key {
			return n.mod
		}
	}
	best, bestCost := -1, math.MaxInt
	for _, n := range names {
		if len(key) > len(n.key)+trialSlack {
			continue
		}
		allowed := len(n.key) / 7
		if len(key) < len(n.key)-allowed {
			continue
		}
		d := windowDistance(n.key, key, allowed)
		if d > allowed {
			continue
		}
		// Fewer misreads win; at the same count, the longer name.
		cost := d*100 - len(n.key)
		if cost < bestCost {
			best, bestCost = n.mod, cost
		}
	}
	return best
}

// windowDistance is the least edit distance between name and a piece of
// text of about its length (a letter more or fewer per misread allowed).
func windowDistance(name, text string, allowed int) int {
	best := math.MaxInt
	for size := len(name) - allowed; size <= len(name)+allowed; size++ {
		if size <= 0 || size > len(text) {
			continue
		}
		for start := 0; start+size <= len(text); start++ {
			piece := text[start : start+size]
			if allowed == 0 {
				if piece == name {
					return 0
				}
				continue
			}
			if d := editDistance(name, piece); d < best {
				best = d
			}
		}
	}
	return best
}

// FindTrialModifiers picks the trial modifiers out of the text read off the
// screen and gives each its tier (overrides by modifier id, else the
// default). A name the game wraps onto two lines is matched across them.
// Modifiers set to TrialIgnore are left out.
func FindTrialModifiers(lines []OcrLine, overrides map[string]string) []TrialMatch {
	mods := trialModifiers()
	matched := make([]bool, len(lines))
	var out []TrialMatch
	add := func(mod int, text, numeral string, x, y, w, h float64) {
		m := mods[mod]
		tier := TrialTier(m, overrides)
		if tier == TrialIgnore {
			return
		}
		if m.Trial != "chaos" {
			numeral = ""
		}
		out = append(out, TrialMatch{ID: m.ID, Name: m.Name, Trial: m.Trial, Kind: m.Kind, Effect: m.Effect, Tier: tier,
			Numeral: numeral, Text: text, X: x, Y: y, W: w, H: h})
	}
	for i, line := range lines {
		name, numeral := splitTrialNumeral(line.Text)
		if mod := matchTrialKey(trialKey(name)); mod >= 0 {
			matched[i] = true
			add(mod, line.Text, numeral, line.X, line.Y, line.W, line.H)
		}
	}
	for i, line := range lines {
		if matched[i] {
			continue
		}
		j := wrappedLine(lines, i)
		if j < 0 || matched[j] {
			continue
		}
		text := line.Text + " " + lines[j].Text
		name, numeral := splitTrialNumeral(text)
		if mod := matchTrialKey(trialKey(name)); mod >= 0 {
			matched[i], matched[j] = true, true
			x0, y0 := min(line.X, lines[j].X), min(line.Y, lines[j].Y)
			x1, y1 := max(line.X+line.W, lines[j].X+lines[j].W), max(line.Y+line.H, lines[j].Y+lines[j].H)
			add(mod, text, numeral, x0, y0, x1-x0, y1-y0)
		}
	}
	slices.SortStableFunc(out, func(a, b TrialMatch) int {
		if a.Y != b.Y {
			return int(math.Copysign(1, a.Y-b.Y))
		}
		return int(math.Copysign(1, a.X-b.X))
	})
	return out
}

// wrappedLine is the line right under lines[i] that carries on its text: a
// gap of at most one line height, and the two overlapping across (a wrapped
// title is centred or left-aligned, never off to the side); -1 when none.
func wrappedLine(lines []OcrLine, i int) int {
	a := lines[i]
	best, bestGap := -1, math.Inf(1)
	for j, b := range lines {
		if j == i || b.H <= 0 || a.H <= 0 {
			continue
		}
		gap := b.Y - (a.Y + a.H)
		if gap < -0.3*a.H || gap > 1.2*a.H || math.Abs(b.H-a.H) > 0.5*a.H {
			continue
		}
		overlap := min(a.X+a.W, b.X+b.W) - max(a.X, b.X)
		if overlap < 0.3*min(a.W, b.W) {
			continue
		}
		if gap < bestGap {
			best, bestGap = j, gap
		}
	}
	return best
}
