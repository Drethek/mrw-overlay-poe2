package speedrun

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// logLines builds a Client.txt from "mm:ss text" lines, all on one day.
type logLines []string

func (l logLines) text() string {
	var b strings.Builder
	for _, s := range l {
		at, text, _ := strings.Cut(s, " ")
		ts := "2026/12/11 20:" + at
		switch {
		case text == "open":
			fmt.Fprintf(&b, "%s ***** LOG FILE OPENING *****\n", ts)
		case text == "close":
			fmt.Fprintf(&b, "%s 1 a [INFO Client 1] Closing game gracefully\n", ts)
		case text == "login":
			fmt.Fprintf(&b, "%s 1 a [INFO Client 1] Async connecting to fra.login.pathofexile2.com:21267\n", ts)
		case strings.HasPrefix(text, "area "):
			fmt.Fprintf(&b, "%s 1 a [DEBUG Client 1] Generating level 1 area \"%s\" with seed 1\n", ts, strings.TrimPrefix(text, "area "))
		case strings.HasPrefix(text, "load "):
			fmt.Fprintf(&b, "%s 1 a [INFO Client 1] [LOADING SCREEN] (Somewhere) Duration = %s seconds\n", ts, strings.TrimPrefix(text, "load "))
		default:
			fmt.Fprintf(&b, "%s 1 a [INFO Client 1] : %s\n", ts, text)
		}
	}
	return b.String()
}

func readLog(t *testing.T, b *Book, lines logLines) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "Client.txt")
	if err := os.WriteFile(path, []byte(lines.text()), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Read(path); err != nil {
		t.Fatal(err)
	}
	return path
}

func appendLog(t *testing.T, b *Book, path string, lines logLines) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(lines.text()); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err := b.Read(path); err != nil {
		t.Fatal(err)
	}
}

func TestRunFromStartToEnd(t *testing.T) {
	var b Book
	readLog(t, &b, logLines{
		"00:00 open",
		"00:05 login",
		"00:10 area G1_1",
		"00:12 load 2",
		"01:00 Hero (Witch) is now level 2",
		"02:00 Friend (Monk) is now level 9", // a party member, seen joining later
		"03:10 area G1_town",
		"03:11 load 1",
		"04:10 area HideoutShrine",
		"05:10 area G1_2",
		"05:30 Hero has been slain.",
		"06:10 area G2_1",
		"06:20 Friend has joined the area.",
		"08:10 area G3_10",
		"09:10 area G3_1",
		"10:10 area MapWaywardIsle",
	})
	if len(b.Runs) != 1 {
		t.Fatalf("runs %d, want 1", len(b.Runs))
	}
	r := b.Runs[0]
	if r.Char != "Hero" || r.Class != "Witch" || !r.Done() {
		t.Fatalf("run %+v", r)
	}
	st := r.Stats(nil, time.Now(), false)
	// 00:10 → 10:10, ten minutes, three of them loading.
	if st.Real != 600 || st.Load != 3 || st.Loadless != 597 || st.Deaths != 1 || st.Level != 2 {
		t.Fatalf("stats %+v", st)
	}
	want := []ActStats{
		{Act: "G1", World: 180 + 60, Town: 60, Hideout: 60, Load: 3, Deaths: 1, DeathAreas: map[string]int{"G1_2": 1}, Level: 2, Split: 357, SplitReal: 360},
		{Act: "G2", World: 120, Split: 477, SplitReal: 480},
		{Act: "G3", World: 60, Trial: 60, Split: 597, SplitReal: 600},
	}
	if fmt.Sprint(st.Acts) != fmt.Sprint(want) {
		t.Fatalf("acts\n got %+v\nwant %+v", st.Acts, want)
	}
}

func TestPartyMemberIsNotThePlayer(t *testing.T) {
	var b Book
	readLog(t, &b, logLines{
		"00:00 open",
		"00:10 area G1_1",
		"00:20 Friend (Monk) is now level 2",
		"00:30 Hero (Witch) is now level 2",
		"00:40 Friend has left the area.",
	})
	if len(b.Runs) != 1 || b.Runs[0].Char != "Hero" {
		t.Fatalf("runs %+v", b.Runs)
	}
}

func TestSliceWithoutNameGoesOnWhereItLeftOff(t *testing.T) {
	var b Book
	path := readLog(t, &b, logLines{
		"00:00 open",
		"00:10 area G1_1",
		"00:20 Hero (Witch) is now level 2",
		"01:10 area G1_2",
		"02:10 close",
	})
	// Back the next day in the same act: no level, no death.
	appendLog(t, &b, path, logLines{
		"10:00 open",
		"10:10 area G1_2",
		"12:10 area G1_3",
		"13:10 close",
	})
	st := b.Runs[0].Stats(nil, time.Now(), false)
	if st.Real != 120+180 {
		t.Fatalf("real %v, want 300", st.Real)
	}
	// A slice that starts in the hideout may be any character's.
	appendLog(t, &b, path, logLines{
		"20:00 open",
		"20:10 area HideoutShrine",
		"21:10 area MapWaywardIsle",
		"22:10 close",
	})
	if b.Runs[0].Done() {
		t.Fatal("a slice from the hideout ended the run")
	}
	// Nor one from a campaign area that then goes into a map.
	appendLog(t, &b, path, logLines{
		"30:00 open",
		"30:10 area G1_3",
		"31:10 area MapWaywardIsle",
		"32:10 close",
	})
	if b.Runs[0].Done() {
		t.Fatal("a guessed slice ended the run")
	}
}

// Another character, past the campaign, logs in at the town the run was
// left in: its time is not the run's, and the run shows no more.
func TestOtherCharacterInTheSameTown(t *testing.T) {
	var b Book
	path := readLog(t, &b, logLines{
		"00:00 open",
		"00:05 login",
		"00:10 area G1_1",
		"00:20 Hero (Ranger) is now level 2",
		"01:10 area G1_town",
		"05:00 login",
		"05:10 area G1_town",
		"05:20 area HideoutShrine",
	})
	if r, pending := b.Current(); r != nil {
		t.Fatalf("current %s with %d pending, want none", r.ID, len(pending))
	}
	appendLog(t, &b, path, logLines{"30:00 close"})
	st := b.Runs[0].Stats(nil, time.Now(), false)
	if st.Real != 290 {
		t.Fatalf("real %v, want 290", st.Real)
	}
	// Back on the run's character: it shows again once named.
	appendLog(t, &b, path, logLines{
		"40:00 open",
		"40:05 login",
		"40:10 area G1_town",
		"41:10 Hero has been slain.",
	})
	if r, _ := b.Current(); r == nil || r.Char != "Hero" {
		t.Fatalf("current %+v, want Hero's run", r)
	}
}

func TestCharacterSelectionSplitsTheLog(t *testing.T) {
	var b Book
	readLog(t, &b, logLines{
		"00:00 open",
		"00:10 area G1_1",
		"00:20 Hero (Witch) is now level 2",
		"01:10 login",
		"01:20 area G1_1",
		"01:30 Other (Monk) is now level 2",
		"02:20 area G1_2",
		"02:30 Hero (Witch) is now level 3", // not this slice's: ignored
	})
	if len(b.Runs) != 2 {
		t.Fatalf("runs %d, want 2", len(b.Runs))
	}
	hero, other := b.Runs[0].Stats(nil, time.Now(), false), b.Runs[1].Stats(nil, time.Now(), false)
	if hero.Real != 60 || hero.Level != 2 {
		t.Fatalf("hero %+v", hero)
	}
	if other.Real != 60 || b.Runs[1].Char != "Other" {
		t.Fatalf("other %+v", other)
	}
}

func TestCurrentRunAndLiveClock(t *testing.T) {
	var b Book
	path := readLog(t, &b, logLines{
		"00:00 open",
		"00:10 area G1_1",
	})
	r, pending := b.Current()
	if r == nil || r.ID != "new" || len(pending) != 1 {
		t.Fatalf("current %+v %d", r, len(pending))
	}
	appendLog(t, &b, path, logLines{"00:30 Hero (Witch) is now level 2"})
	r, pending = b.Current()
	if r == nil || r.Char != "Hero" || len(pending) != 0 {
		t.Fatalf("current %+v %d", r, len(pending))
	}
	now := r.Start.Add(90 * time.Second)
	st := r.Stats(pending, now, true)
	if !st.Live || st.Real != 90 {
		t.Fatalf("live %+v", st)
	}
	if st := r.Stats(pending, now, false); st.Live || st.Real != 0 {
		t.Fatalf("not live %+v", st)
	}
}

func TestReadAgainSkipsWhatIsKept(t *testing.T) {
	var b Book
	path := readLog(t, &b, logLines{
		"00:00 open",
		"00:10 area G1_1",
		"00:20 Hero (Witch) is now level 2",
		"01:10 area G1_2",
		"02:10 close",
	})
	// The log was cleared and the game wrote a new one.
	if err := os.WriteFile(path, []byte(logLines{
		"05:00 open",
		"05:10 area G1_2",
		"05:20 Hero (Witch) is now level 3",
		"06:10 close",
	}.text()), 0o644); err != nil {
		t.Fatal(err)
	}
	b.Pos.Offset = 1 << 20 // past the new log's end
	if _, err := b.Read(path); err != nil {
		t.Fatal(err)
	}
	st := b.Runs[0].Stats(nil, time.Now(), false)
	if len(b.Runs) != 1 || st.Real != 120+60 || st.Level != 3 {
		t.Fatalf("runs %d, stats %+v", len(b.Runs), st)
	}
}

func TestBestOf(t *testing.T) {
	stats := map[string]Stats{
		"a": {Loadless: 300, Acts: []ActStats{{Act: "G1", Split: 100}, {Act: "G2", Split: 300}}},
		"b": {Loadless: 280, Acts: []ActStats{{Act: "G1", Split: 120}, {Act: "G2", Split: 280}}},
		"c": {Loadless: 50, Acts: []ActStats{{Act: "G1", Split: 50}, {Act: "G2"}}},
	}
	best := BestOf(stats, map[string]bool{"a": true, "b": true}, "")
	if best.PB != "b" || best.Total != 280 {
		t.Fatalf("pb %+v", best)
	}
	if best.Gold["G1"] != 50 || best.Gold["G2"] != 160 || best.SumOfBest != 210 {
		t.Fatalf("gold %+v", best)
	}
	if best.Splits["G1"] != 120 || best.Splits["G2"] != 280 {
		t.Fatalf("splits %+v", best.Splits)
	}
	if b := BestOf(stats, map[string]bool{"a": true, "b": true}, "b"); b.PB != "a" {
		t.Fatalf("skip %+v", b)
	}
}

func TestAreaKinds(t *testing.T) {
	for id, want := range map[string][2]string{
		"G1_town":           {"G1", KindTown},
		"P2_Town":           {"P2", KindTown},
		"G3_10":             {"G3", KindTrial},
		"Sanctum_4_Foyer_1": {"", KindTrial},
		"HideoutShrine":     {"", KindHideout},
		"G4_5_1":            {"G4", KindWorld},
		"G10_2":             {"G10", KindWorld},
		"Abyss_Intro":       {"", KindWorld},
	} {
		if ActOf(id) != want[0] || KindOf(id) != want[1] {
			t.Errorf("%s: act %q kind %q, want %v", id, ActOf(id), KindOf(id), want)
		}
	}
	for _, id := range []string{"MapWaywardIsle", "G_Endgame_Town"} {
		if !EndsCampaign(id) {
			t.Errorf("%s does not end the campaign", id)
		}
	}
	if EndsCampaign("G1_town") {
		t.Error("G1_town ends the campaign")
	}
}
