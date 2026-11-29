package speedrun

import (
	"fmt"
	"slices"
	"time"
)

// Event is one thing of a run, in the order the log wrote it.
type Event struct {
	At   time.Time `json:"at"`
	Kind string    `json:"k"`
	// Area is the area entered (EventArea).
	Area string `json:"a,omitempty"`
	// Level is the level reached (EventLevel).
	Level int `json:"n,omitempty"`
	// Secs is the length of a loading screen (EventLoad).
	Secs float64 `json:"s,omitempty"`
}

// Kinds of event.
const (
	EventArea  = "area"  // an area was entered: its time runs from here
	EventLoad  = "load"  // the loading screen of the area entered ended
	EventDeath = "death" // the character died in the area it was in
	EventLevel = "level" // the character reached a level
	EventStop  = "stop"  // the game closed or the character was left: no time runs
)

// Run is one character's campaign, from its first step into the campaign's
// first area to the first area past the campaign (End; zero while it runs).
type Run struct {
	ID     string    `json:"id"`
	Char   string    `json:"char"`
	Class  string    `json:"class,omitempty"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end,omitzero"`
	Events []Event   `json:"events"`
}

// Done tells whether the run reached the end of the campaign.
func (r *Run) Done() bool { return !r.End.IsZero() }

// LastAt is when the run's character was last seen in it.
func (r *Run) LastAt() time.Time {
	if n := len(r.Events); n > 0 {
		return r.Events[n-1].At
	}
	return r.Start
}

// lastAct is the act of the latest campaign area the run entered.
func (r *Run) lastAct() (act, area string) {
	for i := len(r.Events) - 1; i >= 0; i-- {
		if e := r.Events[i]; e.Kind == EventArea {
			if a := ActOf(e.Area); a != "" {
				return a, e.Area
			}
		}
	}
	return "", ""
}

// lastArea is the latest area the run entered.
func (r *Run) lastArea() string {
	for i := len(r.Events) - 1; i >= 0; i-- {
		if e := r.Events[i]; e.Kind == EventArea {
			return e.Area
		}
	}
	return ""
}

// Pos is where the reading of the log stopped: the file, the offset of the
// next line and the time of the last line read.
type Pos struct {
	Path   string    `json:"path"`
	Offset int64     `json:"offset"`
	Last   time.Time `json:"last,omitzero"`
}

// Slice is the stretch of the log since the game last started or went back
// to the character selection: one character plays it all. Char is that
// character once a level or death of its own names it; Buf holds the
// stretch's events that no run took yet.
type Slice struct {
	Char string  `json:"char,omitempty"`
	Buf  []Event `json:"buf,omitempty"`
}

// maxBuf bounds the events a slice keeps unclaimed (a long play of a
// character past the campaign that never levels).
const maxBuf = 4000

// guessWithin is how recent a run must be for a slice no level or death
// named to be taken for its character's.
const guessWithin = 7 * 24 * time.Hour

// Book is every run read from the log, and where the reading stands.
type Book struct {
	Pos    Pos      `json:"pos"`
	Others []string `json:"others"`
	Runs   []*Run   `json:"runs"`
	Slice  Slice    `json:"slice"`
	// Skip leaves out the lines up to this time: the log was read again
	// from its start (cleared, or another file), and its runs up to here
	// are already in the book.
	Skip time.Time `json:"skip,omitzero"`

	others map[string]bool
}

func (b *Book) isOther(name string) bool {
	if b.others == nil {
		b.others = make(map[string]bool, len(b.Others))
		for _, n := range b.Others {
			b.others[n] = true
		}
	}
	return b.others[name]
}

// addOther marks name as another player's: any run taken for it was not
// the player's, and is dropped.
func (b *Book) addOther(name string) {
	if b.isOther(name) {
		return
	}
	b.others[name] = true
	b.Others = append(b.Others, name)
	b.Runs = slices.DeleteFunc(b.Runs, func(r *Run) bool { return r.Char == name })
	if b.Slice.Char == name {
		b.Slice.Char = ""
	}
}

// active is name's run that has not ended, the latest one.
func (b *Book) active(name string) *Run {
	for i := len(b.Runs) - 1; i >= 0; i-- {
		if r := b.Runs[i]; r.Char == name && !r.Done() {
			return r
		}
	}
	return nil
}

func (b *Book) hasRun(name string) bool {
	return slices.ContainsFunc(b.Runs, func(r *Run) bool { return r.Char == name })
}

// give adds e to name's run: the one that runs, or a new one when e is the
// character's first step into the campaign. It tells whether a run took e.
func (b *Book) give(name string, e Event) bool {
	r := b.active(name)
	if r == nil {
		if e.Kind != EventArea || e.Area != StartArea || b.hasRun(name) {
			return false
		}
		r = &Run{ID: fmt.Sprintf("%s-%d", name, e.At.Unix()), Char: name, Start: e.At}
		b.Runs = append(b.Runs, r)
	}
	r.Events = append(r.Events, e)
	if e.Kind == EventArea && EndsCampaign(e.Area) {
		r.End = e.At
	}
	return true
}

// event adds e to the slice: to its character's run when it is known,
// else kept until it is.
func (b *Book) event(e Event) {
	if c := b.Slice.Char; c != "" && b.give(c, e) {
		return
	}
	if e.Kind == EventStop && len(b.Slice.Buf) == 0 {
		return
	}
	b.Slice.Buf = append(b.Slice.Buf, e)
	if n := len(b.Slice.Buf); n > maxBuf {
		b.Slice.Buf = slices.Delete(b.Slice.Buf, 0, n-maxBuf)
	}
}

// named is a level or death of name, the player's own: the slice is that
// character's. Its kept events go to its run. A name already set stays
// unless its character has no run and name's has (a party member levelled
// before the player and was not yet known for one).
func (b *Book) named(name string) {
	cur := b.Slice.Char
	if cur == name {
		return
	}
	if cur != "" && (b.active(cur) != nil || b.active(name) == nil && !b.startsRun()) {
		return
	}
	b.Slice.Char = name
	b.flush(name)
}

// startsRun tells whether the slice's kept events begin a run.
func (b *Book) startsRun() bool {
	return slices.ContainsFunc(b.Slice.Buf, func(e Event) bool { return e.Kind == EventArea && e.Area == StartArea })
}

// flush gives the slice's kept events to name's run; those it does not
// take stay kept.
func (b *Book) flush(name string) {
	buf := b.Slice.Buf
	b.Slice.Buf = nil
	for _, e := range buf {
		if !b.give(name, e) {
			b.Slice.Buf = append(b.Slice.Buf, e)
		}
	}
}

// guess is the run a slice that never named its character most likely
// belongs to. A character comes back where it left off: the slice's first
// area is a campaign area, the run's last one or one of the act it was in.
// The run that left off in that very area wins; else the only one in that
// act. Nil when no run, or more than one, fits.
func (b *Book) guess(buf []Event) *Run {
	i := slices.IndexFunc(buf, func(e Event) bool { return e.Kind == EventArea })
	if i < 0 {
		return nil
	}
	first := buf[i]
	act := ActOf(first.Area)
	if act == "" || KindOf(first.Area) != KindWorld {
		// Hideouts are the account's, and every character comes back
		// to the towns: one logging in there may be any of them.
		return nil
	}
	if slices.ContainsFunc(buf, func(e Event) bool { return e.Kind == EventArea && EndsCampaign(e.Area) }) {
		// A character past the campaign; a guess never ends a run.
		return nil
	}
	var exact, same []*Run
	for _, r := range b.Runs {
		if r.Done() || first.At.Before(r.LastAt()) || first.At.Sub(r.LastAt()) > guessWithin {
			continue
		}
		if r.lastArea() == first.Area {
			exact = append(exact, r)
		} else if a, _ := r.lastAct(); a == act {
			same = append(same, r)
		}
	}
	switch {
	case len(exact) == 1:
		return exact[0]
	case len(exact) == 0 && len(same) == 1:
		return same[0]
	}
	return nil
}

// endSlice closes the slice at at: no time runs past it. A slice whose
// character no line named goes to the run that most likely played it.
func (b *Book) endSlice(at time.Time) {
	stop := Event{At: at, Kind: EventStop}
	if c := b.Slice.Char; c != "" {
		b.give(c, stop)
	} else if len(b.Slice.Buf) > 0 {
		if r := b.guess(b.Slice.Buf); r != nil {
			for _, e := range b.Slice.Buf {
				b.give(r.Char, e)
			}
			b.give(r.Char, stop)
		}
	}
	b.Slice = Slice{}
}

// feed takes one line of the log; prev is the time of the line before it.
func (b *Book) feed(l line, prev time.Time) {
	if l.kind == lineOther {
		b.addOther(l.name)
		return
	}
	if !b.Skip.IsZero() && !l.at.After(b.Skip) {
		return
	}
	switch l.kind {
	case lineOpen:
		// The game did not say it closed (it may have crashed): its time
		// ends with its last line.
		if prev.IsZero() || prev.After(l.at) {
			prev = l.at
		}
		b.endSlice(prev)
	case lineClose, lineLogin:
		b.endSlice(l.at)
	case lineArea:
		b.event(Event{At: l.at, Kind: EventArea, Area: l.area})
	case lineLoad:
		b.event(Event{At: l.at, Kind: EventLoad, Secs: l.secs})
	case lineLevel, lineSlain:
		if b.isOther(l.name) {
			return
		}
		b.named(l.name)
		if b.Slice.Char != l.name {
			return
		}
		e := Event{At: l.at, Kind: EventDeath}
		if l.kind == lineLevel {
			e = Event{At: l.at, Kind: EventLevel, Level: l.level}
		}
		if b.give(l.name, e) && l.class != "" {
			b.active(l.name).Class = l.class
		}
	}
}

// latest is name's latest run.
func (b *Book) latest(name string) *Run {
	for i := len(b.Runs) - 1; i >= 0; i-- {
		if b.Runs[i].Char == name {
			return b.Runs[i]
		}
	}
	return nil
}

// Delete forgets the run with id; its character starts no new run.
func (b *Book) Delete(id string) bool {
	n := len(b.Runs)
	b.Runs = slices.DeleteFunc(b.Runs, func(r *Run) bool { return r.ID == id })
	return len(b.Runs) != n
}

// Current is the run of the character playing now, with the events of the
// slice no run took yet (Pending; the slice's character is not named yet).
// A slice that begins a new character's campaign gives a new run not yet
// kept (no Char). Nil when no run fits.
func (b *Book) Current() (r *Run, pending []Event) {
	if c := b.Slice.Char; c != "" {
		if r := b.active(c); r != nil {
			return r, nil
		}
		if r := b.latest(c); r != nil && len(b.Slice.Buf) == 0 {
			return r, nil
		}
	}
	buf := b.Slice.Buf
	for i, e := range buf {
		if e.Kind == EventArea && e.Area == StartArea {
			return &Run{ID: "new", Start: e.At}, buf[i:]
		}
	}
	if len(buf) > 0 {
		if r := b.guess(buf); r != nil {
			return r, buf
		}
	}
	return nil, nil
}
