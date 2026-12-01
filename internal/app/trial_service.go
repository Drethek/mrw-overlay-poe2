package app

import (
	"log"
	"sync"
	"time"

	"poe2filter/internal/overlay"
)

// The trial warnings follow the Expedition labels' lifecycle: one read per
// press of the shortcut, nothing watched in between, and the marks gone at
// a click, Escape, a second press or trialShowFor.
const trialShowFor = 30 * time.Second

// TrialView is what the warning window shows: the modifiers found, in
// physical pixels of the game's client area. Message is "notFound" when
// none was read, "error" when the screen could not be read. Seq changes
// with every read.
type TrialView struct {
	Matches []overlay.TrialMatch `json:"matches"`
	Message string               `json:"message"`
	Seq     int                  `json:"seq"`
}

type trialState struct {
	mu    sync.Mutex
	view  TrialView
	up    bool
	timer *time.Timer
}

// TrialModifiers lists the trial modifiers the warnings know, for the
// settings page.
func (s *AppService) TrialModifiers() []overlay.TrialModifier {
	return overlay.TrialModifiers()
}

// GetTrialView returns the marks on screen, for a window that opens after
// the read; once they are hidden it returns none.
func (s *AppService) GetTrialView() TrialView {
	s.trial.mu.Lock()
	defer s.trial.mu.Unlock()
	if !s.trial.up {
		return TrialView{Seq: s.trial.view.Seq}
	}
	return s.trial.view
}

func (s *AppService) trialShowing() bool {
	s.trial.mu.Lock()
	up := s.trial.up
	s.trial.mu.Unlock()
	return up && s.trialWindow != nil && s.trialWindow.IsVisible()
}

// captureTrial reads the screen once and marks the trial modifiers on it;
// pressed again while they show, it hides them.
func (s *AppService) captureTrial() {
	s.overlayMu.RLock()
	enabled := s.overlaySettings.Enabled
	overrides := s.overlaySettings.TrialTiers
	s.overlayMu.RUnlock()
	if !enabled || s.trialWindow == nil {
		return
	}
	if s.trialShowing() {
		s.hideTrial()
		return
	}
	var view TrialView
	lines, client, err := overlay.ReadClientText()
	switch {
	case err != nil:
		log.Printf("trial: screen text: %v", err)
		view.Message = "error"
	default:
		view.Matches = overlay.FindTrialModifiers(lines, overrides)
		if len(view.Matches) == 0 {
			view.Message = "notFound"
		}
	}
	s.trial.mu.Lock()
	view.Seq = s.trial.view.Seq + 1
	s.trial.view = view
	s.trial.up = true
	if s.trial.timer != nil {
		s.trial.timer.Stop()
	}
	showFor := trialShowFor
	if view.Message != "" {
		showFor = expeditionNoticeFor
	}
	s.trial.timer = time.AfterFunc(showFor, s.hideTrial)
	s.trial.mu.Unlock()
	s.app.Event.Emit("trial-view", view)
	if client.Empty() {
		return
	}
	showOver(s.trialWindow, client)
	giveFocusBack(s.trialWindow)
	go s.hideTrialOnClick(view.Seq)
}

// hideTrialOnClick hides the marks of read seq at the next click or Escape,
// as the Expedition labels do (the window lets clicks through, so the
// buttons are polled only while it shows).
func (s *AppService) hideTrialOnClick(seq int) {
	held := overlay.ClickOrEscape()
	shown, start := false, time.Now()
	for range time.Tick(30 * time.Millisecond) {
		s.trial.mu.Lock()
		current := s.trial.view.Seq == seq
		s.trial.mu.Unlock()
		visible := s.trialShowing()
		shown = shown || visible
		if !current || !visible && (shown || time.Since(start) > time.Second) {
			return
		}
		down := overlay.ClickOrEscape()
		if down && !held {
			s.hideTrial()
			return
		}
		held = down
	}
}

// hideTrial takes the marks off the screen: the page drops them at once and
// the window goes a moment later, unless a newer read came up by then (see
// expeditionClearFor).
func (s *AppService) hideTrial() {
	s.trial.mu.Lock()
	if !s.trial.up {
		s.trial.mu.Unlock()
		return
	}
	s.trial.up = false
	seq := s.trial.view.Seq
	s.trial.mu.Unlock()
	if s.app != nil {
		s.app.Event.Emit("trial-clear", seq)
	}
	time.AfterFunc(expeditionClearFor, func() {
		s.trial.mu.Lock()
		superseded := s.trial.up
		s.trial.mu.Unlock()
		if !superseded && s.trialWindow != nil && s.trialWindow.IsVisible() {
			s.trialWindow.Hide()
		}
	})
}
