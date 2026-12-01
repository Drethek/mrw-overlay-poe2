package ritual

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Plans for a checked reward, given the Tribute the player has.
const (
	PlanBuy   = "buy"
	PlanDefer = "defer"
	// PlanPass is a reward not worth its Tribute (see Thresholds).
	PlanPass = "pass"
	// PlanShort is a reward worth taking that the Tribute left neither
	// buys nor defers.
	PlanShort = "short"
)

// AdviceReroll is the session's advice when no checked reward is worth its
// Tribute: reroll the altar's offers.
const AdviceReroll = "reroll"

// Thresholds say when a priced reward is worth taking: worth at least
// MinValueEx Exalted Orbs and, with its cost read, at least MinPerK
// Exalted Orbs per 1,000 Tribute. Below either it is to pass.
type Thresholds struct {
	MinValueEx float64 `json:"minValueEx"`
	MinPerK    float64 `json:"minPerK"`
}

// DefaultThresholds are overlay.DefaultSettings' (2 ex, 10 ex per 1,000
// Tribute), for tests and callers without settings.
var DefaultThresholds = Thresholds{MinValueEx: 2, MinPerK: 10}

// Entry is one reward checked at the altar.
type Entry struct {
	// Key tells the same reward checked twice: its name, count and cost.
	Key string `json:"key"`
	// Name is the reward's English name; Display the name as the game
	// showed it ("" when the same).
	Name    string `json:"name"`
	Display string `json:"display,omitempty"`
	// Base is the base type of a named item (a rare's, a unique's); ""
	// when the name is the base.
	Base   string `json:"base,omitempty"`
	Rarity string `json:"rarity"`
	// Count is the reward's stack (1 for an item that does not stack).
	Count int `json:"count"`
	// ValueEx is the reward's worth in Exalted Orbs, the whole stack's;
	// Priced is false when the price list does not know it (a rare, a
	// magic item, a unique it does not carry), ValueEx then 0.
	ValueEx float64 `json:"valueEx"`
	Priced  bool    `json:"priced"`
	// Cost and Defer are the Tribute it costs and deferring it costs; 0
	// when not read.
	Cost  int `json:"cost"`
	Defer int `json:"defer"`
	// DeferCost is what deferring it takes: Defer when read, else the
	// game's 10% of Cost (rounded up); 0 without a cost.
	DeferCost int `json:"deferCost"`
	// PerK is ValueEx per 1,000 Tribute; 0 without a price or a cost.
	PerK float64 `json:"perK"`
	// Affordable is set when Cost fits the Tribute the player has; Plan is
	// what to do with it (PlanBuy, PlanDefer, PlanPass; see Plan), "" when
	// that cannot be told.
	Affordable bool   `json:"affordable"`
	Plan       string `json:"plan,omitempty"`
	// Deferred is set by the player once the reward was deferred in the
	// game: it is left out of the plan and the advice (no Buy, Defer or
	// Pass; it no longer competes for this altar's Tribute).
	Deferred bool `json:"deferred"`
	// Bought is set by the player once the reward was bought: like
	// Deferred it leaves the plan and the advice, and its cost came off
	// the Tribute available.
	Bought bool `json:"bought"`
	// Order is when it was checked, the first being 1.
	Order int `json:"order"`
}

// DeferCost is the Tribute deferring a reward takes: the Defer cost read
// off the screen, else 10% of its cost rounded up, as the game charges.
func DeferCost(cost, deferRead int) int {
	if deferRead > 0 {
		return deferRead
	}
	if cost <= 0 {
		return 0
	}
	return (cost + 9) / 10
}

// ValuePerK is a reward's worth per 1,000 Tribute; ok is false without a
// price or a cost, where no ratio can be told.
func ValuePerK(valueEx float64, cost int) (float64, bool) {
	if valueEx <= 0 || cost <= 0 {
		return 0, false
	}
	return valueEx / float64(cost) * 1000, true
}

// EntryKey is the key of a reward: one checked again (the cursor back on
// it) replaces the first check rather than listing it twice.
func EntryKey(name string, count, cost int) string {
	return strings.ToLower(strings.TrimSpace(name)) + "|" + strconv.Itoa(count) + "|" + strconv.Itoa(cost)
}

// Session is the rewards checked at the current altar. It lives in memory
// only and is not safe for concurrent use; the caller guards it.
type Session struct {
	entries   []Entry
	available int
	order     int
	// Place is the game instance the altar stands in ("" when unknown): a
	// check in another one starts a new session.
	Place string
	// Last is when a reward was last checked.
	Last time.Time
}

// Add puts a checked reward in the session, replacing an earlier check of
// the same reward, and returns the entry as stored.
func (s *Session) Add(e Entry, now time.Time) Entry {
	if e.Count < 1 {
		e.Count = 1
	}
	e.Key = EntryKey(e.Name, e.Count, e.Cost)
	e.PerK, _ = ValuePerK(e.ValueEx, e.Cost)
	if !e.Priced {
		e.ValueEx, e.PerK = 0, 0
	}
	s.order++
	e.Order = s.order
	if i := slices.IndexFunc(s.entries, func(o Entry) bool { return o.Key == e.Key }); i >= 0 {
		if e.Defer == 0 {
			e.Defer = s.entries[i].Defer
		}
		e.Deferred, e.Bought = s.entries[i].Deferred, s.entries[i].Bought
		s.entries[i] = e
	} else {
		s.entries = append(s.entries, e)
	}
	s.Last = now
	return e
}

// ToggleDeferred marks the reward of key as deferred in the game, or takes
// the mark off; false when no such reward was checked.
func (s *Session) ToggleDeferred(key string) bool {
	i := slices.IndexFunc(s.entries, func(e Entry) bool { return e.Key == key })
	if i < 0 {
		return false
	}
	e := &s.entries[i]
	if e.Deferred {
		s.undefer(e)
		return true
	}
	if e.Bought {
		s.unbuy(e)
	}
	e.Deferred = true
	if d := DeferCost(e.Cost, e.Defer); d > 0 && s.available > 0 {
		s.available = max(s.available-d, 0)
	}
	return true
}

func (s *Session) undefer(e *Entry) {
	e.Deferred = false
	if d := DeferCost(e.Cost, e.Defer); d > 0 && s.available > 0 {
		s.available += d
	}
}

// ToggleBought marks the reward of key as bought, taking its cost off the
// Tribute available at once (the next reading of the screen confirms it),
// or takes the mark off and gives the cost back; false when no such reward
// was checked.
func (s *Session) ToggleBought(key string) bool {
	i := slices.IndexFunc(s.entries, func(e Entry) bool { return e.Key == key })
	if i < 0 {
		return false
	}
	e := &s.entries[i]
	if e.Bought {
		s.unbuy(e)
		return true
	}
	if e.Deferred {
		s.undefer(e)
	}
	e.Bought = true
	if e.Cost > 0 && s.available > 0 {
		s.available = max(s.available-e.Cost, 0)
	}
	return true
}

func (s *Session) unbuy(e *Entry) {
	e.Bought = false
	if e.Cost > 0 && s.available > 0 {
		s.available += e.Cost
	}
}

// SetAvailable records the Tribute the player has (0 leaves it as it was:
// the header was not read this time).
//
// A reading that is the last one with its leading digits cut off ("158"
// after "12.158": the header half under a tooltip) is a misread, not
// Tribute spent, and is ignored.
func (s *Session) SetAvailable(n int) {
	if n <= 0 {
		return
	}
	if s.available > n && truncated(s.available, n) {
		return
	}
	s.available = n
}

// truncated tells whether n is the trailing digits of full.
func truncated(full, n int) bool {
	a, b := strconv.Itoa(full), strconv.Itoa(n)
	return len(b) < len(a) && strings.HasSuffix(a, b)
}

// Available is the Tribute the player has, 0 when never read.
func (s *Session) Available() int { return s.available }

// Len is the number of rewards checked.
func (s *Session) Len() int { return len(s.entries) }

// Clear empties the session.
func (s *Session) Clear() {
	*s = Session{}
}

// Entries are the checked rewards, best value per Tribute first, each with
// its plan.
func (s *Session) Entries(th Thresholds) []Entry {
	out := slices.Clone(s.entries)
	Sort(out)
	Plan(out, s.available, th)
	return out
}

// Advice is AdviceReroll when rewards were checked and none is worth
// taking: none to buy, defer or wait for (short), at least one to pass. Rewards marked
// deferred or bought have no plan, so they do not count. A reward to check by
// hand (unpriced) or with its cost unread leaves it undecided ("").
func Advice(entries []Entry) string {
	pass := false
	for _, e := range entries {
		switch e.Plan {
		case PlanBuy, PlanDefer, PlanShort:
			return ""
		case PlanPass:
			pass = true
		}
	}
	if pass {
		return AdviceReroll
	}
	return ""
}

// rank sorts a reward into its group: priced with a cost (ranked by value
// per Tribute), priced without a cost, unpriced, then those marked
// deferred.
func rank(e Entry) int {
	switch {
	case e.Deferred || e.Bought:
		return 3
	case e.Priced && e.Cost > 0:
		return 0
	case e.Priced:
		return 1
	}
	return 2
}

// Sort orders rewards by value per 1,000 Tribute, highest first. Rewards
// with no ratio follow: priced ones by worth, then the unpriced; ties go to
// the reward checked first.
func Sort(entries []Entry) {
	slices.SortStableFunc(entries, func(a, b Entry) int {
		if c := cmp.Compare(rank(a), rank(b)); c != 0 {
			return c
		}
		if c := cmp.Compare(b.PerK, a.PerK); c != 0 {
			return c
		}
		if c := cmp.Compare(b.ValueEx, a.ValueEx); c != 0 {
			return c
		}
		return cmp.Compare(a.Order, b.Order)
	})
}

// Plan marks what to do with each reward, the entries sorted (see Sort):
//   - a priced reward below the thresholds is to pass;
//   - going down the list, each other priced reward with its cost read is
//     to buy when the Tribute left covers its cost, else to defer when it
//     covers deferring it (DeferCost), else short; what is bought or
//     deferred comes off the Tribute left for the rewards after it. With
//     the Tribute unknown (0) each is to buy;
//   - a reward with no price or no cost read gets no plan, only
//     Affordable; so does one the player marked deferred or bought.
func Plan(entries []Entry, available int, th Thresholds) {
	left := available
	for i := range entries {
		e := &entries[i]
		e.Plan = ""
		e.DeferCost = DeferCost(e.Cost, e.Defer)
		e.Affordable = available > 0 && e.Cost > 0 && e.Cost <= available
		if !e.Priced || e.Deferred || e.Bought {
			continue
		}
		if e.ValueEx < th.MinValueEx || e.Cost > 0 && e.PerK < th.MinPerK {
			e.Plan = PlanPass
			continue
		}
		switch {
		case e.Cost <= 0:
		case available <= 0:
			e.Plan = PlanBuy
		case e.Cost <= left:
			e.Plan = PlanBuy
			left -= e.Cost
		case e.DeferCost <= left:
			e.Plan = PlanDefer
			left -= e.DeferCost
		default:
			e.Plan = PlanShort
		}
	}
}

// PanelRect places the altar list over the game's client area (physical
// pixels) for a list of w by h physical pixels: by the right edge, under
// the minimap, clear of the Ritual window in the middle. The place is a
// share of the client area, so it holds at 1080p, 1440p, 4K and on
// ultrawide screens alike; a list taller than three quarters of the game
// is cut to that (its page scrolls).
func PanelRect(client image.Rectangle, w, h int) image.Rectangle {
	if client.Empty() || w <= 0 || h <= 0 {
		return image.Rectangle{}
	}
	cw, ch := float64(client.Dx()), float64(client.Dy())
	w = min(w, int(cw*0.9))
	h = min(h, int(ch*0.75))
	x := client.Max.X - w - int(cw*0.015)
	y := client.Min.Y + int(ch*0.2)
	if bottom := client.Max.Y - int(ch*0.02); y+h > bottom {
		y = max(client.Min.Y, bottom-h)
	}
	x = max(client.Min.X, x)
	return image.Rect(x, y, x+w, y+h)
}
