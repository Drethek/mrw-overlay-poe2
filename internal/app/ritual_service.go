package app

import (
	"context"
	"image"
	"log"
	"sync"
	"time"

	"poe2filter/internal/overlay"
	"poe2filter/internal/ritual"
)

// The altar list's page size at 100% UI size, in window pixels.
const (
	ritualWidth  = 400
	ritualHeight = 560
)

// ritualIdleReset is how long a session outlives its last check: a Ritual
// altar is spent within minutes, and the next altar starts a new list even
// where the game log cannot tell the instances apart.
const ritualIdleReset = 20 * time.Minute

// RitualView is what the altar list shows: the rewards checked at the
// current altar, best value per 1,000 Tribute first, the Tribute the player
// has (0 when never read), the Divine rate for the amounts and the key of
// the reward just checked. Message is "noItem" when no reward was read
// under the cursor and "error" when the screen could not be read; the list
// stays as it was then. Seq changes with every check.
type RitualView struct {
	Entries   []ritual.Entry `json:"entries"`
	Available int            `json:"available"`
	DivineEx  float64        `json:"divineEx"`
	Last      string         `json:"last"`
	// Advice is ritual.AdviceReroll when no checked reward is worth its
	// Tribute (every one a Pass), else "".
	Advice string `json:"advice"`
	// MinValueEx and MinPerK are the thresholds a Pass is judged by.
	MinValueEx float64 `json:"minValueEx"`
	MinPerK    float64 `json:"minPerK"`
	Message    string  `json:"message"`
	Hotkey     string  `json:"hotkey"`
	Seq        int     `json:"seq"`
}

type ritualState struct {
	mu sync.Mutex
	// placed is the game client area the list was last laid over: once
	// shown, the window keeps where and how big the player left it until
	// the game's area changes.
	placed image.Rectangle
	// watching is set while Escape is polled for the list on screen.
	watching bool
	session  ritual.Session
	last     string
	message  string
	seq      int
}

// GetRitualView returns the altar list, for a window that opens after the
// check.
func (s *AppService) GetRitualView() RitualView {
	s.ritual.mu.Lock()
	defer s.ritual.mu.Unlock()
	return s.ritualViewLocked()
}

// ResetRitualSession empties the altar list (its "Clear altar" button).
func (s *AppService) ResetRitualSession() RitualView {
	s.ritual.mu.Lock()
	s.ritual.session.Clear()
	s.ritual.last, s.ritual.message = "", ""
	s.ritual.seq++
	view := s.ritualViewLocked()
	s.ritual.mu.Unlock()
	if s.app != nil {
		s.app.Event.Emit("ritual-view", view)
	}
	s.ritualFocusBack()
	return view
}

// ToggleRitualDeferred marks a reward of the altar list as deferred in the
// game (or takes the mark off): it then leaves the Buy/Defer/Pass plan and
// the reroll advice.
func (s *AppService) ToggleRitualDeferred(key string) RitualView {
	s.ritual.mu.Lock()
	if s.ritual.session.ToggleDeferred(key) {
		s.ritual.seq++
	}
	view := s.ritualViewLocked()
	s.ritual.mu.Unlock()
	if s.app != nil {
		s.app.Event.Emit("ritual-view", view)
	}
	s.ritualFocusBack()
	return view
}

// ToggleRitualBought marks a reward of the altar list as bought (or takes
// the mark off): its cost comes off the Tribute available at once, and it
// leaves the Buy/Defer/Pass plan and the reroll advice.
func (s *AppService) ToggleRitualBought(key string) RitualView {
	s.ritual.mu.Lock()
	if s.ritual.session.ToggleBought(key) {
		s.ritual.seq++
	}
	view := s.ritualViewLocked()
	s.ritual.mu.Unlock()
	if s.app != nil {
		s.app.Event.Emit("ritual-view", view)
	}
	s.ritualFocusBack()
	return view
}

// ritualFocusBack returns the keys to the game after a click on the list,
// should Windows have given them to it.
func (s *AppService) ritualFocusBack() {
	if s.ritualWindow != nil {
		giveFocusBack(s.ritualWindow)
	}
}

// HideRitual hides the altar list; the rewards checked stay for the next
// check at the same altar.
func (s *AppService) HideRitual() {
	if s.ritualWindow != nil {
		s.ritualWindow.Hide()
	}
}

func (s *AppService) ritualViewLocked() RitualView {
	s.overlayMu.RLock()
	hotkey := s.overlaySettings.RitualHotkey
	th := ritual.Thresholds{MinValueEx: s.overlaySettings.RitualMinValueEx, MinPerK: s.overlaySettings.RitualMinPerK}
	s.overlayMu.RUnlock()
	divine := 0.0
	if s.eng != nil {
		divine = overlay.QuoteCurrency(s.eng.Prices(), "Divine Orb").DivineEx
	}
	entries := s.ritual.session.Entries(th)
	return RitualView{
		Entries:    entries,
		Advice:     ritual.Advice(entries),
		MinValueEx: th.MinValueEx,
		MinPerK:    th.MinPerK,
		Available:  s.ritual.session.Available(),
		DivineEx:   divine,
		Last:       s.ritual.last,
		Message:    s.ritual.message,
		Hotkey:     hotkey,
		Seq:        s.ritual.seq,
	}
}

// captureRitual checks the Ritual reward under the cursor: the game copies
// it as for the price check (the screen's text stands in when it copies
// nothing), the screen is read once for its Tribute cost and the Tribute
// the player has, and the reward joins the altar list with its worth per
// 1,000 Tribute. Nothing is read between presses.
func (s *AppService) captureRitual() {
	s.overlayMu.RLock()
	enabled := s.overlaySettings.Enabled
	s.overlayMu.RUnlock()
	if !enabled || s.ritualWindow == nil {
		return
	}
	entry, tribute, message := s.readRitualReward()
	place := ""
	if path, _ := s.gameLog.Load().(string); path != "" {
		if a, ok := overlay.CurrentArea(path); ok {
			place = a.ID + "|" + a.Seed
		}
	}
	now := time.Now()
	s.ritual.mu.Lock()
	st := &s.ritual
	if st.session.Len() > 0 && (place != "" && st.session.Place != "" && place != st.session.Place || now.Sub(st.session.Last) > ritualIdleReset) {
		// Another instance, or long after the last check: another altar.
		st.session.Clear()
		st.last = ""
	}
	if place != "" {
		st.session.Place = place
	}
	st.message = message
	if message == "" {
		st.last = st.session.Add(entry, now).Key
		st.session.SetAvailable(tribute.Available)
	}
	st.seq++
	view := s.ritualViewLocked()
	s.ritual.mu.Unlock()
	s.app.Event.Emit("ritual-view", view)
	s.showRitualWindow()
}

// readRitualReward reads the hovered reward and its Tribute figures;
// message is set ("noItem", "error") when no reward could be read.
func (s *AppService) readRitualReward() (ritual.Entry, ritual.Tribute, string) {
	raw, copyErr := s.copyHoveredItem()
	if copyErr != nil {
		log.Printf("ritual: copy: %v", copyErr)
	}
	// One read of the screen, while the tooltip is still up: the cost, the
	// header's Tribute, and the reward itself when the game copied nothing.
	lines, x, y, readErr := overlay.ReadGameText()
	if readErr != nil {
		log.Printf("ritual: screen text: %v", readErr)
	}
	catalog, err := s.overlayCatalog.Load(context.Background())
	if err != nil {
		log.Printf("ritual: catalog: %v", err)
		return ritual.Entry{}, ritual.Tribute{}, "error"
	}
	shown := ""
	if raw == "" && readErr == nil {
		raw, shown, _ = itemFromLines(catalog, lines, x, y)
	}
	if raw == "" {
		if readErr != nil && copyErr != nil {
			return ritual.Entry{}, ritual.Tribute{}, "error"
		}
		return ritual.Entry{}, ritual.Tribute{}, "noItem"
	}
	item, err := overlay.ParseItemWith(raw, catalog, overlay.ParseOptions{SignedIn: s.overlayClient.SignedIn()})
	if err != nil {
		return ritual.Entry{}, ritual.Tribute{}, "noItem"
	}
	// A client that writes the cost into the copied text is believed
	// first; the screen fills in what it lacks.
	tribute := ritual.ReadTributeText(raw)
	if readErr == nil {
		client, _ := overlay.GameClient()
		seen := ritual.ReadTributeIn(lines, float64(x), float64(y), client)
		if tribute.Cost == 0 {
			tribute.Cost = seen.Cost
		}
		if tribute.Defer == 0 {
			tribute.Defer = seen.Defer
		}
		tribute.Available = seen.Available
	}
	q := ritual.QuoteItem(s.eng.Prices(), item)
	entry := ritual.Entry{
		Name: item.BaseType, Rarity: item.Rarity, Count: q.Count,
		ValueEx: q.ValueEx, Priced: q.Found, Cost: tribute.Cost, Defer: tribute.Defer,
	}
	display := item.DisplayBase
	if item.Name != "" {
		entry.Name, entry.Base = item.Name, item.BaseType
		display = item.DisplayName
	}
	if shown != "" {
		display = shown
	}
	if display != entry.Name {
		entry.Display = display
	}
	return entry, tribute, ""
}

// showRitualWindow brings up the altar list without taking the focus from
// the game. Already on screen, it is left as it is: the page takes the new
// list from the "ritual-view" event, so it updates in place. The first
// time (or once the game window changed) it is sized to the UI size and
// laid over the game by its right edge (see ritual.PanelRect); after that
// it keeps the place and size the player gave it (dragged by its header,
// resized by its edges). Without the game it opens in the middle of the
// screen.
func (s *AppService) showRitualWindow() {
	w := s.ritualWindow
	if w == nil {
		return
	}
	if w.IsVisible() {
		giveFocusBack(w)
		return
	}
	s.overlayMu.RLock()
	settings := s.overlaySettings
	s.overlayMu.RUnlock()
	area := s.windowArea()
	scale := clampScale(float64(settings.UIScale)/100*autoScale(settings, area), 0.5, 2.0)
	s.setWindowZoom(w, scale)
	dpi := area.dpi
	if dpi <= 0 {
		dpi = 1
	}
	hwnd := uintptr(w.NativeWindow())
	client, ok := overlay.GameClient()
	s.ritual.mu.Lock()
	keep := ok && s.ritual.placed == client
	s.ritual.placed = client
	s.ritual.mu.Unlock()
	r := ritual.PanelRect(client, int(ritualWidth*scale*dpi), int(ritualHeight*scale*dpi))
	switch {
	case keep:
		// Shown as the player left it.
		if b, ok := overlay.WindowRect(hwnd); ok {
			r = b
		}
	case !ok || r.Empty():
		w.SetSize(int(ritualWidth*scale), int(ritualHeight*scale))
		w.Center()
		r, _ = overlay.WindowRect(hwnd)
	}
	// Out of its own screen reads: the list must not be read as the
	// tooltip it may cover.
	overlay.ExcludeFromCapture(hwnd, true)
	showOver(w, r)
	giveFocusBack(w)
	go s.hideRitualOnEscape()
}

// hideRitualOnEscape hides the altar list when Escape is pressed in the
// game (which also closes the Ritual window there). The list never has the
// focus, so it cannot see the key itself; the key is polled only while the
// list is on screen, and a press already down when it appears counts only
// once released.
func (s *AppService) hideRitualOnEscape() {
	s.ritual.mu.Lock()
	if s.ritual.watching {
		s.ritual.mu.Unlock()
		return
	}
	s.ritual.watching = true
	s.ritual.mu.Unlock()
	defer func() {
		s.ritual.mu.Lock()
		s.ritual.watching = false
		s.ritual.mu.Unlock()
	}()
	held, start := overlay.EscapeDown(), time.Now()
	for range time.Tick(50 * time.Millisecond) {
		w := s.ritualWindow
		if w == nil || !w.IsVisible() && time.Since(start) > time.Second {
			return
		}
		down := overlay.EscapeDown()
		if down && !held && overlay.IsGameWindow(overlay.ForegroundWindow()) {
			w.Hide()
			return
		}
		held = down
	}
}
