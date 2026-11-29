package speedrun

import (
	"os"
	"testing"
	"time"
)

// TestRealLog reads a real Client.txt (SPEEDRUN_LOG) and prints its runs.
func TestRealLog(t *testing.T) {
	path := os.Getenv("SPEEDRUN_LOG")
	if path == "" {
		t.Skip("SPEEDRUN_LOG not set")
	}
	var b Book
	start := time.Now()
	if _, err := b.Read(path); err != nil {
		t.Fatal(err)
	}
	t.Logf("read in %v, %d others, %d runs", time.Since(start).Round(time.Millisecond), len(b.Others), len(b.Runs))
	stats := map[string]Stats{}
	done := map[string]bool{}
	for _, r := range b.Runs {
		st := r.Stats(nil, time.Now(), false)
		stats[r.ID], done[r.ID] = st, r.Done()
		t.Logf("%s %s (%s) start %s done %v: real %s loadless %s load %s deaths %d level %d events %d",
			r.ID, r.Char, r.Class, r.Start.Format("2006-01-02 15:04"), r.Done(), dur(st.Real), dur(st.Loadless), dur(st.Load), st.Deaths, st.Level, len(r.Events))
		for _, a := range st.Acts {
			t.Logf("    %-3s world %s town %s trial %s hideout %s load %s deaths %d lvl %d split %s",
				a.Act, dur(a.World), dur(a.Town), dur(a.Trial), dur(a.Hideout), dur(a.Load), a.Deaths, a.Level, dur(a.Split))
		}
	}
	best := BestOf(stats, done, "")
	t.Logf("PB %s %s, sum of best %s", best.PB, dur(best.Total), dur(best.SumOfBest))
	if r, pending := b.Current(); r != nil {
		t.Logf("current %s, %d pending", r.ID, len(pending))
	}
}

func dur(s float64) string { return (time.Duration(s) * time.Second).String() }

// TestSeedStore writes the book of SPEEDRUN_LOG into SPEEDRUN_SAVE_DIR.
func TestSeedStore(t *testing.T) {
	path, dir := os.Getenv("SPEEDRUN_LOG"), os.Getenv("SPEEDRUN_SAVE_DIR")
	if path == "" || dir == "" {
		t.Skip("SPEEDRUN_LOG or SPEEDRUN_SAVE_DIR not set")
	}
	s := NewStore(dir)
	if _, err := s.Read(path); err != nil {
		t.Fatal(err)
	}
	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}
}
