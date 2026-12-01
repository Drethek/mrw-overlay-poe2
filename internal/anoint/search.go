package anoint

import (
	"slices"
	"strings"
	"unicode"
)

// aliases are the shorthands players type, each standing for the words the
// stat lines use. A token with an alias matches only through it: "es" alone
// would otherwise be found inside "increased" and "less".
var aliases = map[string][]string{
	"es":        {"energy shield"},
	"crit":      {"critical"},
	"ms":        {"movement speed"},
	"movespeed": {"movement speed"},
	"as":        {"attack speed"},
	"cs":        {"cast speed"},
	"aoe":       {"area of effect"},
	"dot":       {"damage over time"},
	"hp":        {"life"},
	"regen":     {"regenerat"},
	"res":       {"resistance"},
	"resist":    {"resistance"},
	"ele":       {"elemental"},
	"phys":      {"physical"},
	"str":       {"strength"},
	"dex":       {"dexterity"},
	"int":       {"intelligence"},
	"cdr":       {"cooldown recovery"},
}

// Search returns the notables matching the query, best first: a name that
// is the query, starts with it or contains it, then stat text that contains
// the whole query, then notables where every word of the query (or its
// alias) appears in the name or the stats. An empty query lists every
// notable by name.
func (t *Table) Search(query string) []Notable {
	q := normalize(query)
	if q == "" {
		out := slices.Clone(t.Notables)
		slices.SortStableFunc(out, func(a, b Notable) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		return out
	}
	tokens := strings.Fields(q)
	type hit struct {
		index, score int
	}
	var hits []hit
	for i := range t.Notables {
		if s := t.score(i, q, tokens); s > 0 {
			hits = append(hits, hit{i, s})
		}
	}
	slices.SortStableFunc(hits, func(a, b hit) int {
		if a.score != b.score {
			return b.score - a.score
		}
		return strings.Compare(t.names[a.index], t.names[b.index])
	})
	out := make([]Notable, len(hits))
	for i, h := range hits {
		out[i] = t.Notables[h.index]
	}
	return out
}

func (t *Table) score(i int, q string, tokens []string) int {
	name, text := t.names[i], t.texts[i]
	// A lone shorthand ("es", "ms") is meant as its alias, not as the start
	// of a name.
	_, shorthand := aliases[q]
	switch {
	case name == q:
		return 1000
	case shorthand:
	case strings.HasPrefix(name, q):
		return 800
	case len(q) > 2 && strings.Contains(name, q):
		return 600
	case len(q) > 2 && strings.Contains(text, q):
		return 400
	}
	score := 100
	for _, tok := range tokens {
		inName, inText := matches(name, tok), matches(text, tok)
		if !inName && !inText {
			return 0
		}
		if inName {
			score += 20
		}
	}
	return score
}

// matches tells whether a token (or its alias) appears in hay. Short tokens
// without an alias must be whole words, so "of" does not match "offence".
func matches(hay, tok string) bool {
	if alts, ok := aliases[tok]; ok {
		for _, a := range alts {
			if strings.Contains(hay, a) {
				return true
			}
		}
		return containsWord(hay, tok)
	}
	if len(tok) <= 2 {
		return containsWord(hay, tok)
	}
	return strings.Contains(hay, tok)
}

// containsWord finds tok in hay with no letter or digit on either side.
func containsWord(hay, tok string) bool {
	for start := 0; ; {
		i := strings.Index(hay[start:], tok)
		if i < 0 {
			return false
		}
		i += start
		end := i + len(tok)
		before := i == 0 || !isWordByte(hay[i-1])
		after := end == len(hay) || !isWordByte(hay[end])
		if before && after {
			return true
		}
		start = i + 1
	}
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b >= 0x80
}

// normalize lower-cases the query and turns punctuation into spaces, so
// "movement-speed," and "Movement Speed" search alike. Apostrophes stay
// (the typographic one becomes the plain one), so "kaom's" finds
// "Kaom's Blessing".
func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r == '\'' || r == '’':
			b.WriteRune('\'')
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '%' || r == '+':
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
