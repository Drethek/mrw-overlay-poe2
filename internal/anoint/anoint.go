// Package anoint knows which three Liquid Emotions anoint each passive
// notable on an amulet, and what that costs at today's prices.
//
// The table (data/anoints.json) is built from the passive tree by
// build/anoint/build_anoints.py; that script's header documents the schema
// and how to refresh it after a game patch.
package anoint

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

//go:embed data/anoints.json
var anointsJSON []byte

// SchemaVersion is the anoints.json layout this package reads.
const SchemaVersion = 1

// Emotion maps a recipe word ("Ire") to the item traded for it.
type Emotion struct {
	Key  string `json:"key"`
	Item string `json:"item"`
	Tier string `json:"tier"`
}

// Notable is one passive an amulet can be anointed with. ID is the passive
// skill id, which is also the option the trade site's "Allocates #" enchant
// uses. Recipe keeps the bench order and repeats.
type Notable struct {
	ID     int      `json:"id"`
	Name   string   `json:"name"`
	Stats  []string `json:"stats"`
	Recipe []string `json:"recipe"`
}

// Source says where the table came from.
type Source struct {
	URL         string `json:"url"`
	TreeVersion string `json:"tree_version"`
	Built       string `json:"built"`
	License     string `json:"license"`
}

// Table is the parsed anoints.json.
type Table struct {
	SchemaVersion int       `json:"schema_version"`
	Source        Source    `json:"source"`
	Emotions      []Emotion `json:"emotions"`
	Notables      []Notable `json:"notables"`

	byID     map[int]int
	byName   map[string]int
	emotions map[string]Emotion
	// haystacks are the lower-cased name and stat text of each notable,
	// prepared once for Search.
	names, texts []string
}

// Parse reads an anoints.json document.
func Parse(raw []byte) (*Table, error) {
	t := &Table{}
	if err := json.Unmarshal(raw, t); err != nil {
		return nil, err
	}
	t.index()
	return t, nil
}

func (t *Table) index() {
	t.byID = make(map[int]int, len(t.Notables))
	t.byName = make(map[string]int, len(t.Notables))
	t.emotions = make(map[string]Emotion, len(t.Emotions))
	t.names = make([]string, len(t.Notables))
	t.texts = make([]string, len(t.Notables))
	for _, e := range t.Emotions {
		t.emotions[strings.ToLower(e.Key)] = e
	}
	for i, n := range t.Notables {
		t.byID[n.ID] = i
		key := strings.ToLower(n.Name)
		if _, dup := t.byName[key]; !dup {
			t.byName[key] = i
		}
		t.names[i] = key
		t.texts[i] = strings.ToLower(strings.Join(n.Stats, "\n"))
	}
}

// Default is the table embedded in the app, parsed on first use.
var Default = sync.OnceValue(func() *Table {
	t, err := Parse(anointsJSON)
	if err != nil {
		// The embedded file is checked by the tests; an empty table keeps
		// the rest of the app working if it ever is not.
		t = &Table{}
		t.index()
	}
	return t
})

// ByID finds a notable by its passive skill id.
func (t *Table) ByID(id int) (Notable, bool) {
	i, ok := t.byID[id]
	if !ok {
		return Notable{}, false
	}
	return t.Notables[i], true
}

// ByName finds a notable by name, ignoring case and surrounding space.
func (t *Table) ByName(name string) (Notable, bool) {
	i, ok := t.byName[strings.ToLower(strings.TrimSpace(name))]
	if !ok {
		return Notable{}, false
	}
	return t.Notables[i], true
}

// Emotion returns the traded item for a recipe word.
func (t *Table) Emotion(key string) (Emotion, bool) {
	e, ok := t.emotions[strings.ToLower(key)]
	return e, ok
}

// optionRE takes the option off a trade stat id: "enchant.stat_2954116742|56666".
var optionRE = regexp.MustCompile(`\|(\d+)$`)

// ByStatID finds the notable an "Allocates #" enchant stat id points at.
func (t *Table) ByStatID(statID string) (Notable, bool) {
	if !strings.HasPrefix(statID, "enchant.") {
		return Notable{}, false
	}
	m := optionRE.FindStringSubmatch(statID)
	if m == nil {
		return Notable{}, false
	}
	id, err := strconv.Atoi(m[1])
	if err != nil {
		return Notable{}, false
	}
	return t.ByID(id)
}

// allocatesRE matches the anoint line of a copied amulet. Advanced copy
// (Ctrl+Alt+C) adds " — Unscalable Value"; some copies add "(enchant)".
var allocatesRE = regexp.MustCompile(`(?i)^Allocates\s+(.+?)(?:\s+—.*)?(?:\s*\((?:enchant|enchanted)\))?\s*$`)

// ParseAllocates returns the notable name of the first "Allocates <Notable>"
// line in copied item text.
func ParseAllocates(raw string) (string, bool) {
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if m := allocatesRE.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			if name := strings.TrimSpace(m[1]); name != "" {
				return name, true
			}
		}
	}
	return "", false
}
