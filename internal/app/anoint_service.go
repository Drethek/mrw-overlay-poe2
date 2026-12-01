package app

import (
	"context"
	"time"

	"poe2filter/internal/anoint"
	"poe2filter/internal/overlay"
)

// AnointResults is one page of the anoint lookup: the matching notables
// priced from the filter's price snapshot.
type AnointResults struct {
	Results []anoint.Priced `json:"results"`
	// Total is how many notables matched; Results stops at the limit.
	Total       int       `json:"total"`
	DivineEx    float64   `json:"divineEx"`
	League      string    `json:"league"`
	PricedAt    time.Time `json:"pricedAt"`
	TreeVersion string    `json:"treeVersion"`
}

// maxAnointResults keeps one answer small enough to send on every key press;
// a search narrows faster than anyone scrolls 875 rows.
const maxAnointResults = 200

// SearchAnoints finds notables by name or effect ("movement speed", "es",
// "crit") and prices their three emotions. sort is "" (relevance), "cost"
// (cheapest first) or "-cost" (dearest first).
func (s *AppService) SearchAnoints(query, sort string) AnointResults {
	table := anoint.Default()
	snap := s.eng.Prices()
	pricer := anoint.NewPricer(table, snap)
	list := pricer.PriceAll(table.Search(query))
	anoint.Sort(list, sort)
	out := AnointResults{Total: len(list), DivineEx: pricer.DivineEx, TreeVersion: table.Source.TreeVersion}
	if snap != nil {
		out.League, out.PricedAt = snap.League, snap.GeneratedAt
	}
	if len(list) > maxAnointResults {
		list = list[:maxAnointResults]
	}
	out.Results = list
	return out
}

// AnointOfItem prices the anoint of a copied amulet (Alt+E's text), or
// returns nil when the item has none. The trade catalog's "Allocates #"
// option identifies the notable whatever language the game runs in; the
// English "Allocates <Notable>" line is the fallback when the catalog is not
// loaded.
func (s *AppService) AnointOfItem(raw string) *anoint.Priced {
	table := anoint.Default()
	notable, ok := anoint.Notable{}, false
	if catalog, err := s.overlayCatalog.Load(context.Background()); err == nil {
		if item, err := overlay.ParseItem(raw, catalog); err == nil {
			for _, mod := range item.Mods {
				if mod.Type != "enchant" {
					continue
				}
				if notable, ok = table.ByStatID(mod.StatID); ok {
					break
				}
			}
		}
	}
	if !ok {
		if name, found := anoint.ParseAllocates(raw); found {
			notable, ok = table.ByName(name)
		}
	}
	if !ok {
		return nil
	}
	priced := anoint.NewPricer(table, s.eng.Prices()).Price(notable)
	return &priced
}

// toggleAnointLookup opens the market window on its anoint lookup; a second
// press while it is in front hides it, as the market shortcut does.
func (s *AppService) toggleAnointLookup() {
	if s.marketWindow == nil {
		return
	}
	if s.marketWindow.IsVisible() && s.marketWindow.IsFocused() {
		s.marketWindow.Hide()
		return
	}
	s.marketWindow.EmitEvent("market-mode", "anoint")
	s.showMarketWindow()
}
