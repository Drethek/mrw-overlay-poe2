package speedrun

import (
	"slices"
	"time"
)

// The run's times. Each area's time runs from when it was entered to when
// the next one was, or the game closed or the character was left; it goes
// to the area's act (hideouts, trials and what opens from a campaign area
// go to the act the character was in). A loading screen is part of the
// time of the area it loads, and is also counted on its own: the clock
// without loading screens is the run's time less them.
//
// A split is the run's clock when the character first entered the next
// act, or, for the last act, reached the end of the campaign.

// ActStats is one act of a run. Times are in seconds.
type ActStats struct {
	Act     string  `json:"act"`
	World   float64 `json:"world"`
	Town    float64 `json:"town"`
	Trial   float64 `json:"trial"`
	Hideout float64 `json:"hideout"`
	Load    float64 `json:"load"`
	Deaths  int     `json:"deaths"`
	// DeathAreas counts the deaths by area id.
	DeathAreas map[string]int `json:"deathAreas,omitempty"`
	// Level is the highest level the character reached in the act.
	Level int `json:"level"`
	// Split and SplitReal are the run's clock, without and with loading
	// screens, when the act was left for a new one (zero while it was not).
	Split     float64 `json:"split"`
	SplitReal float64 `json:"splitReal"`
}

// Total is the act's time, loading screens included.
func (a ActStats) Total() float64 { return a.World + a.Town + a.Trial + a.Hideout }

// Stats is a run's times. Acts come in the order they were first entered.
type Stats struct {
	Real     float64    `json:"real"`
	Loadless float64    `json:"loadless"`
	Load     float64    `json:"load"`
	Deaths   int        `json:"deaths"`
	Level    int        `json:"level"`
	Acts     []ActStats `json:"acts"`
	// Area and Act are where the character last was (Act: its last
	// campaign act).
	Area string `json:"area"`
	Act  string `json:"act"`
	// Live tells that the clock runs at the time the stats were made: the
	// character is in an area.
	Live bool `json:"live"`
}

// Stats are the run's times with extra events after its own (a slice no
// line named yet), as they stand at now. With live, an area still entered
// counts up to now; without, the times end at the last event.
func (r *Run) Stats(extra []Event, now time.Time, live bool) Stats {
	var st Stats
	idx := map[string]int{}
	act := func(key string) *ActStats {
		i, ok := idx[key]
		if !ok {
			i = len(st.Acts)
			idx[key] = i
			st.Acts = append(st.Acts, ActStats{Act: key})
		}
		return &st.Acts[i]
	}
	var (
		cur    string // the area entered ("" when no time runs)
		curAct string // the act its time goes to
		since  time.Time
		ended  bool
	)
	split := func() {
		if n := len(st.Acts); n > 0 {
			a := &st.Acts[n-1]
			a.Split, a.SplitReal = st.Real-st.Load, st.Real
		}
	}
	stopAt := func(at time.Time) {
		if cur == "" {
			return
		}
		d := at.Sub(since).Seconds()
		if d < 0 {
			d = 0
		}
		a := act(curAct)
		switch KindOf(cur) {
		case KindTown:
			a.Town += d
		case KindTrial:
			a.Trial += d
		case KindHideout:
			a.Hideout += d
		default:
			a.World += d
		}
		st.Real += d
		cur = ""
	}
	events := r.Events
	if len(extra) > 0 {
		events = append(slices.Clip(events), extra...)
	}
	for _, e := range events {
		if ended {
			break
		}
		switch e.Kind {
		case EventArea:
			stopAt(e.At)
			if EndsCampaign(e.Area) {
				split()
				ended = true
				break
			}
			if key := ActOf(e.Area); key != "" {
				if _, seen := idx[key]; !seen {
					split()
					act(key)
				}
				st.Act = key
			}
			if st.Act == "" {
				continue
			}
			cur, curAct, since, st.Area = e.Area, st.Act, e.At, e.Area
		case EventStop:
			stopAt(e.At)
		case EventLoad:
			if st.Act != "" {
				act(st.Act).Load += e.Secs
				st.Load += e.Secs
			}
		case EventDeath:
			if st.Act != "" {
				a := act(st.Act)
				a.Deaths++
				st.Deaths++
				if st.Area != "" {
					if a.DeathAreas == nil {
						a.DeathAreas = map[string]int{}
					}
					a.DeathAreas[st.Area]++
				}
			}
		case EventLevel:
			st.Level = max(st.Level, e.Level)
			if st.Act != "" {
				a := act(st.Act)
				a.Level = max(a.Level, e.Level)
			}
		}
	}
	if cur != "" && !ended {
		if live && now.After(since) {
			st.Live = true
			stopAt(now)
		} else {
			stopAt(since)
		}
	}
	// A loading screen may end after the run's clock stops (the game was
	// closed while loading); it never counts for more than the time.
	st.Load = min(st.Load, st.Real)
	st.Loadless = st.Real - st.Load
	return st
}

// Best is what a run is set against: the best finished run (the shortest
// without loading screens) and each act's best segment.
type Best struct {
	// PB is the best finished run's id; "" when no run has finished.
	PB string `json:"pb"`
	// Splits are the best run's splits by act, without loading screens.
	Splits map[string]float64 `json:"splits"`
	// Total is the best run's time without loading screens.
	Total float64 `json:"total"`
	// Gold is each act's shortest segment (its split less the split before
	// it in the same run) in any run, without loading screens.
	Gold map[string]float64 `json:"gold"`
	// SumOfBest is the sum of the gold segments of the acts the best run
	// went through: the best time its route allows.
	SumOfBest float64 `json:"sumOfBest"`
}

// BestOf finds the best of stats (by run id), leaving out the run skip.
func BestOf(stats map[string]Stats, done map[string]bool, skip string) Best {
	b := Best{Splits: map[string]float64{}, Gold: map[string]float64{}}
	ids := make([]string, 0, len(stats))
	for id := range stats {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		if id == skip {
			continue
		}
		st := stats[id]
		prev := 0.0
		for _, a := range st.Acts {
			if a.Split <= 0 {
				break
			}
			seg := a.Split - prev
			if g, ok := b.Gold[a.Act]; !ok || seg < g {
				b.Gold[a.Act] = seg
			}
			prev = a.Split
		}
		if done[id] && st.Loadless > 0 && (b.PB == "" || st.Loadless < b.Total) {
			b.PB, b.Total = id, st.Loadless
		}
	}
	if b.PB != "" {
		for _, a := range stats[b.PB].Acts {
			if a.Split > 0 {
				b.Splits[a.Act] = a.Split
				b.SumOfBest += b.Gold[a.Act]
			}
		}
	}
	return b
}
