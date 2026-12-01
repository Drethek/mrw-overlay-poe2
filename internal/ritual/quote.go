package ritual

import (
	"strings"

	"poe2filter/internal/overlay"
	"poe2filter/internal/prices"
)

// Quote is a reward's worth from the price list the filter already keeps.
type Quote struct {
	// ValueEx is the whole stack's worth in Exalted Orbs; Found is false
	// when the list has no price for it, ValueEx then 0.
	ValueEx float64 `json:"valueEx"`
	Found   bool    `json:"found"`
	// Count is the stack the worth is for (1 for an item that does not
	// stack).
	Count int `json:"count"`
}

// QuoteItem prices a Ritual reward from the snapshot: currency, omens,
// runes, gems and other stackables by name (times the stack); a unique by
// its name, or an unidentified one when its base drops a single unique. A
// rare or magic item has no list price: its worth is in its modifiers, so
// it is left unpriced for the player to check rather than shown as 0.
func QuoteItem(snap *prices.Snapshot, item overlay.Item) Quote {
	q := Quote{Count: max(1, item.StackSize)}
	if snap == nil {
		return q
	}
	switch item.Rarity {
	case "magic", "rare":
		return q
	case "unique":
		if v, ok := uniqueValue(snap, item); ok {
			q.ValueEx, q.Found = v, true
		}
		return q
	}
	for _, name := range []string{item.BaseType, item.Name} {
		if name == "" {
			continue
		}
		if c := overlay.QuoteCurrency(snap, name); c.Found && c.ValueEx > 0 {
			q.ValueEx, q.Found = c.ValueEx*float64(q.Count), true
			return q
		}
	}
	return q
}

// uniqueValue is the price of a unique: by name, looked up on its base
// first. An unidentified unique is priced only when its base drops one
// unique; otherwise it could be any of them.
func uniqueValue(snap *prices.Snapshot, item overlay.Item) (float64, bool) {
	if item.Unidentified || item.Name == "" {
		base, ok := snap.UniqueBases[item.BaseType]
		if !ok || len(base.Uniques) != 1 || base.Uniques[0].ValueEx <= 0 {
			return 0, false
		}
		return base.Uniques[0].ValueEx, true
	}
	if base, ok := snap.UniqueBases[item.BaseType]; ok {
		for _, u := range base.Uniques {
			if strings.EqualFold(u.Name, item.Name) && u.ValueEx > 0 {
				return u.ValueEx, true
			}
		}
	}
	// Base unknown or renamed: the name alone, the highest price if it
	// shows on more than one base (the map has no order).
	best := 0.0
	for _, base := range snap.UniqueBases {
		for _, u := range base.Uniques {
			if strings.EqualFold(u.Name, item.Name) && u.ValueEx > best {
				best = u.ValueEx
			}
		}
	}
	return best, best > 0
}
