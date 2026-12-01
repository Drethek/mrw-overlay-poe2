package anoint

import (
	"cmp"
	"slices"
	"strings"

	"poe2filter/internal/prices"
)

// EmotionPrice is one slot of a recipe with today's price of its emotion.
// Found is false when the price list does not carry the emotion.
type EmotionPrice struct {
	Key     string  `json:"key"`
	Item    string  `json:"item"`
	Tier    string  `json:"tier"`
	ValueEx float64 `json:"valueEx"`
	Found   bool    `json:"found"`
}

// Priced is a notable with the cost of anointing it. Emotions follow the
// recipe, one entry per emotion taken (a repeated emotion appears twice).
// TotalEx adds up the emotions that have a price; Complete is false when
// one or more do not (listed in Missing), so TotalEx is then a lower bound.
type Priced struct {
	Notable
	Emotions []EmotionPrice `json:"emotions"`
	TotalEx  float64        `json:"totalEx"`
	TotalDiv float64        `json:"totalDiv"`
	Complete bool           `json:"complete"`
	Missing  []string       `json:"missing,omitempty"`
}

// Pricer prices recipes from one price snapshot. Build it once per request:
// it indexes the snapshot's bulk prices by name.
type Pricer struct {
	table    *Table
	values   map[string]float64
	DivineEx float64
}

// NewPricer indexes snap (which may be nil: every emotion is then unpriced).
func NewPricer(t *Table, snap *prices.Snapshot) *Pricer {
	p := &Pricer{table: t, values: map[string]float64{}}
	if snap == nil {
		return p
	}
	p.DivineEx = snap.Rates.DivineEx
	for _, c := range snap.Currency {
		if c.ValueEx <= 0 {
			continue
		}
		key := strings.ToLower(c.Name)
		p.values[key] = c.ValueEx
		// Convert with the list's own Divine price when it has one, as the
		// price check does: the rates may come from another market.
		if key == "divine orb" {
			p.DivineEx = c.ValueEx
		}
	}
	return p
}

// Price works out what anointing n costs.
func (p *Pricer) Price(n Notable) Priced {
	out := Priced{Notable: n, Complete: true, Emotions: make([]EmotionPrice, 0, len(n.Recipe))}
	for _, key := range n.Recipe {
		e, ok := p.table.Emotion(key)
		if !ok {
			e = Emotion{Key: key, Item: key}
		}
		slot := EmotionPrice{Key: e.Key, Item: e.Item, Tier: e.Tier}
		if v, ok := p.values[strings.ToLower(e.Item)]; ok {
			slot.ValueEx, slot.Found = v, true
			out.TotalEx += v
		} else {
			out.Complete = false
			if !slices.Contains(out.Missing, e.Item) {
				out.Missing = append(out.Missing, e.Item)
			}
		}
		out.Emotions = append(out.Emotions, slot)
	}
	if len(n.Recipe) == 0 {
		out.Complete = false
	}
	if p.DivineEx > 0 {
		out.TotalDiv = out.TotalEx / p.DivineEx
	}
	return out
}

// PriceAll prices every notable, keeping their order.
func (p *Pricer) PriceAll(list []Notable) []Priced {
	out := make([]Priced, len(list))
	for i, n := range list {
		out[i] = p.Price(n)
	}
	return out
}

// Sort orders priced notables: "cost" cheapest first, "-cost" dearest first;
// anything else keeps the order given (the search's relevance). Notables
// with an incomplete price go last either way, since their total is only a
// lower bound.
func Sort(list []Priced, by string) {
	var dir int
	switch by {
	case "cost":
		dir = 1
	case "-cost":
		dir = -1
	default:
		return
	}
	slices.SortStableFunc(list, func(a, b Priced) int {
		if a.Complete != b.Complete {
			if a.Complete {
				return -1
			}
			return 1
		}
		return dir * cmp.Compare(a.TotalEx, b.TotalEx)
	})
}
