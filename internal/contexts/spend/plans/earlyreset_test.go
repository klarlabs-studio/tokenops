package plans

import (
	"strconv"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// A weekly Codex window as the app server reports it: 62% used at 09:00,
// due to reset at 18:00 on the 30th. The next reading, an hour later, shows
// the window reset and a new one begun.
var (
	earlyPrevAt    = time.Date(2026, 10, 25, 9, 0, 0, 0, time.UTC)
	earlyOldReset  = time.Date(2026, 10, 30, 18, 0, 0, 0, time.UTC)
	earlyNewAt     = time.Date(2026, 10, 25, 10, 0, 0, 0, time.UTC)
	earlyNewReset  = time.Date(2026, 11, 1, 9, 30, 0, 0, time.UTC)
	weekDuration   = 7 * 24 * time.Hour
	fiveHourLength = 5 * time.Hour
)

func weekly(name string, used float64, at, resets time.Time, d time.Duration) VendorWindow {
	return VendorWindow{Name: name, UsedPct: used, ObservedAt: at, ResetsAt: resets, Duration: d}
}

func TestDetectEarlyReset(t *testing.T) {
	prev := weekly("week", 62, earlyPrevAt, earlyOldReset, weekDuration)
	cases := []struct {
		name        string
		prev, cur   VendorWindow
		planChanged bool
		want        bool
	}{
		{
			name: "window reset five days early",
			prev: prev,
			cur:  weekly("week", 0, earlyNewAt, earlyNewReset, weekDuration),
			want: true,
		},
		{
			name: "normal reset at the reported time",
			prev: weekly("week", 70, earlyOldReset.Add(-time.Hour), earlyOldReset, weekDuration),
			cur:  weekly("week", 0, earlyOldReset.Add(10*time.Minute), earlyOldReset.Add(7*24*time.Hour+10*time.Minute), weekDuration),
		},
		{
			name: "reset within the hour of its reported time is not early",
			prev: weekly("week", 70, earlyOldReset.Add(-2*time.Hour), earlyOldReset, weekDuration),
			cur:  weekly("week", 0, earlyOldReset.Add(-30*time.Minute), earlyOldReset.Add(7*24*time.Hour-30*time.Minute), weekDuration),
		},
		{
			name: "little used before the reset",
			prev: weekly("week", 15, earlyPrevAt, earlyOldReset, weekDuration),
			cur:  weekly("week", 0, earlyNewAt, earlyNewReset, weekDuration),
		},
		{
			name: "still well used after the reset: a usage drop, not a reset",
			prev: prev,
			cur:  weekly("week", 12, earlyNewAt, earlyNewReset, weekDuration),
		},
		{
			name:        "plan changed between the readings",
			prev:        prev,
			cur:         weekly("week", 0, earlyNewAt, earlyNewReset, weekDuration),
			planChanged: true,
		},
		{
			name: "window length changed",
			prev: prev,
			cur:  weekly("week", 0, earlyNewAt, earlyNewReset.Add(-weekDuration+fiveHourLength), fiveHourLength),
		},
		{
			name: "a different window",
			prev: prev,
			cur:  weekly("5h", 0, earlyNewAt, earlyNewReset, weekDuration),
		},
		{
			// Anthropic's reset empties the window and keeps its schedule.
			name: "emptied on the same schedule",
			prev: prev,
			cur:  weekly("week", 0, earlyNewAt, earlyOldReset, weekDuration),
			want: true,
		},
		{
			// Two sessions reporting different shares of one window.
			name: "a share that falls on the same schedule",
			prev: prev,
			cur:  weekly("week", 20, earlyNewAt, earlyOldReset, weekDuration),
		},
		{
			name: "reset moved earlier",
			prev: prev,
			cur:  weekly("week", 0, earlyNewAt, earlyOldReset.Add(-time.Hour), weekDuration),
		},
		{
			name: "reading before the previous one",
			prev: prev,
			cur:  weekly("week", 0, earlyPrevAt.Add(-time.Minute), earlyNewReset, weekDuration),
		},
		{
			name: "no reset time on the new reading",
			prev: prev,
			cur:  weekly("week", 0, earlyNewAt, time.Time{}, weekDuration),
		},
		{
			name: "new window longer than its length",
			prev: prev,
			cur:  weekly("week", 0, earlyNewAt, earlyNewAt.Add(3*weekDuration), weekDuration),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := DetectEarlyReset(tc.prev, tc.cur, tc.planChanged)
			if ok != tc.want {
				t.Fatalf("detected %v, want %v (%+v)", ok, tc.want, got)
			}
		})
	}
}

func TestDetectEarlyResetFields(t *testing.T) {
	got, ok := DetectEarlyReset(weekly("week", 62, earlyPrevAt, earlyOldReset, weekDuration),
		weekly("week", 0, earlyNewAt, earlyNewReset, weekDuration), false)
	if !ok {
		t.Fatal("not detected")
	}
	if got.PrevUsedPct != 62 || !got.PrevResetsAt.Equal(earlyOldReset) || !got.PrevObservedAt.Equal(earlyPrevAt) ||
		!got.ObservedAt.Equal(earlyNewAt) || !got.ResetsAt.Equal(earlyNewReset) || got.Name != "week" {
		t.Errorf("fields %+v", got)
	}
	// The reset came after the previous reading and no sooner than the
	// new one, so at least this early.
	if want := 5*24*time.Hour + 8*time.Hour; got.Earliness() != want {
		t.Errorf("earliness %v, want at least %v", got.Earliness(), want)
	}
}

// readings builds Codex app-server snapshots of the primary window.
func codexReading(at time.Time, used float64, resets time.Time) *eventschema.Envelope {
	return &eventschema.Envelope{Source: "codex-app-server", Timestamp: at, Attributes: map[string]string{
		"plan_type":          "plus",
		"primary_used_pct":   strconv.FormatFloat(used, 'f', 2, 64),
		"primary_window_min": "10080",
		"primary_resets_at":  strconv.FormatInt(resets.Unix(), 10),
	}}
}

func TestEarlyResetsInReadings(t *testing.T) {
	now := earlyNewAt.Add(2 * time.Hour)
	planCheck := func(from, to time.Time) bool { return false }
	cases := []struct {
		name string
		envs []*eventschema.Envelope
		want int
	}{
		{
			name: "one early reset in the readings",
			envs: []*eventschema.Envelope{
				codexReading(earlyPrevAt.Add(-2*time.Hour), 40, earlyOldReset),
				codexReading(earlyPrevAt, 62, earlyOldReset),
				codexReading(earlyNewAt, 0, earlyNewReset),
				codexReading(earlyNewAt.Add(time.Hour), 1, earlyNewReset),
			},
			want: 1,
		},
		{
			name: "readings across a normal reset",
			envs: []*eventschema.Envelope{
				codexReading(earlyOldReset.Add(-3*time.Hour), 70, earlyOldReset),
				codexReading(earlyOldReset.Add(10*time.Minute), 0, earlyOldReset.Add(weekDuration+10*time.Minute)),
			},
		},
		{
			name: "a gap of days with no readings is not read as a reset",
			envs: []*eventschema.Envelope{
				codexReading(earlyOldReset.Add(-6*24*time.Hour), 62, earlyOldReset),
				codexReading(earlyOldReset.Add(3*24*time.Hour), 2, earlyOldReset.Add(4*24*time.Hour)),
			},
		},
		{
			name: "a plan change between readings",
			envs: []*eventschema.Envelope{
				codexReading(earlyPrevAt, 62, earlyOldReset),
				{Source: "codex-app-server", Timestamp: earlyNewAt, Attributes: map[string]string{
					"plan_type": "pro", "primary_used_pct": "0.00", "primary_window_min": "10080",
					"primary_resets_at": strconv.FormatInt(earlyNewReset.Unix(), 10),
				}},
			},
		},
		{
			name: "a reset older than the visibility window",
			envs: []*eventschema.Envelope{
				codexReading(earlyPrevAt, 62, earlyOldReset),
				codexReading(earlyNewAt, 0, earlyNewReset),
			},
			want: 0,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			since := now.Add(-EarlyResetVisibleFor)
			if tc.name == "a reset older than the visibility window" {
				since = earlyNewAt.Add(time.Hour)
			}
			got := EarlyResetsIn(tc.envs, eventschema.ProviderOpenAI, since, now, planCheck)
			if len(got) != tc.want {
				t.Fatalf("got %d early resets, want %d: %+v", len(got), tc.want, got)
			}
		})
	}
}

func TestEarlyResetsInSeesPlanChangeFromHistory(t *testing.T) {
	envs := []*eventschema.Envelope{
		codexReading(earlyPrevAt, 62, earlyOldReset),
		codexReading(earlyNewAt, 0, earlyNewReset),
	}
	now := earlyNewAt.Add(time.Hour)
	changed := func(from, to time.Time) bool { return from.Before(earlyNewAt) && !to.Before(earlyNewAt) }
	if got := EarlyResetsIn(envs, eventschema.ProviderOpenAI, now.Add(-time.Hour*24), now, changed); len(got) != 0 {
		t.Errorf("a switch in the period read as a reset: %+v", got)
	}
}

func TestHistoryChangedBetween(t *testing.T) {
	h := History{{Provider: "openai", Plan: "plus", From: earlyPrevAt}, {Provider: "anthropic", Plan: "max-20x", From: earlyNewAt}}
	if !h.ChangedBetween("openai", earlyPrevAt.Add(-time.Hour), earlyPrevAt.Add(time.Hour)) {
		t.Error("a change inside the span is missed")
	}
	if h.ChangedBetween("openai", earlyPrevAt, earlyNewAt) {
		t.Error("a change at the start of the span counts as inside it")
	}
	if h.ChangedBetween("openai", earlyNewAt, earlyNewAt.Add(time.Hour)) {
		t.Error("another provider's change counts")
	}
}

// withCredits is a reading that also says how many reset credits are banked.
func withCredits(e *eventschema.Envelope, n int) *eventschema.Envelope {
	e.Attributes["allowances_available"] = strconv.Itoa(n)
	return e
}

// Plan advice asks about a month: a reset weeks back is found, not only
// those within the glance's last eight days.
func TestEarlyResetsInLooksAcrossThePeriodAsked(t *testing.T) {
	envs := []*eventschema.Envelope{
		codexReading(earlyPrevAt, 62, earlyOldReset),
		codexReading(earlyNewAt, 0, earlyNewReset),
	}
	now := earlyNewAt.Add(20 * 24 * time.Hour)
	got := EarlyResetsIn(envs, eventschema.ProviderOpenAI, now.Add(-30*24*time.Hour), now, func(time.Time, time.Time) bool { return false })
	if len(got) != 1 {
		t.Fatalf("got %d early resets 20 days back, want 1: %+v", len(got), got)
	}
}

// A reset with one reset credit fewer banked after it is the operator's,
// redeemed; one with the count unchanged, or not reported, is not.
func TestEarlyResetsInTellsARedeemedCredit(t *testing.T) {
	now := earlyNewAt.Add(2 * time.Hour)
	never := func(time.Time, time.Time) bool { return false }
	cases := []struct {
		name         string
		before, then int
		want         bool
	}{
		{"one credit fewer", 3, 2, true},
		{"the same count", 2, 2, false},
		{"not reported", -1, -1, false},
		{"reported by the readings either side", 3, 2, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prev, cur := codexReading(earlyPrevAt, 100, earlyOldReset), codexReading(earlyNewAt, 0, earlyNewReset)
			if tc.before >= 0 {
				prev, cur = withCredits(prev, tc.before), withCredits(cur, tc.then)
			}
			envs := []*eventschema.Envelope{prev, cur}
			if tc.name == "reported by the readings either side" {
				// Codex's session logs read the same window without the count.
				prev, cur = codexReading(earlyPrevAt, 100, earlyOldReset), codexReading(earlyNewAt, 0, earlyNewReset)
				prev.Source, cur.Source = "codex-jsonl", "codex-jsonl"
				envs = []*eventschema.Envelope{
					withCredits(codexReading(earlyPrevAt.Add(-15*time.Minute), 100, earlyOldReset), 3), prev, cur,
					withCredits(codexReading(earlyNewAt.Add(15*time.Minute), 0, earlyNewReset), 2),
				}
			}
			got := EarlyResetsIn(envs, eventschema.ProviderOpenAI, now.Add(-EarlyResetVisibleFor), now, never)
			if len(got) != 1 || got[0].Redeemed != tc.want {
				t.Fatalf("got %+v, want one reset with Redeemed %v", got, tc.want)
			}
		})
	}
}

// An idle Claude Code session repeats an old, lower share between the fresh
// readings: the drop on an unchanged schedule is followed by the window back
// where it was, so it is not a reset. A real reset stays low.
func TestEarlyResetsInIgnoresAStaleReadingOnTheSameSchedule(t *testing.T) {
	reset := earlyNewAt.Add(3 * time.Hour)
	reading := func(at time.Time, used float64) *eventschema.Envelope {
		return &eventschema.Envelope{Source: "claude-code-statusline", Timestamp: at, Attributes: map[string]string{
			"five_hour_used_pct": strconv.FormatFloat(used, 'f', 2, 64),
			"five_hour_reset_at": reset.Format(time.RFC3339),
		}}
	}
	never := func(time.Time, time.Time) bool { return false }
	now := earlyNewAt.Add(time.Hour)
	stale := []*eventschema.Envelope{
		reading(earlyNewAt.Add(-3*time.Minute), 64), reading(earlyNewAt.Add(-2*time.Minute), 76),
		reading(earlyNewAt.Add(-time.Minute), 3), reading(earlyNewAt, 100),
	}
	if got := EarlyResetsIn(stale, eventschema.ProviderAnthropic, now.Add(-EarlyResetVisibleFor), now, never); len(got) != 0 {
		t.Errorf("a stale reading between fresh ones read as %d resets: %+v", len(got), got)
	}
	real := []*eventschema.Envelope{
		reading(earlyNewAt.Add(-2*time.Minute), 76), reading(earlyNewAt.Add(-time.Minute), 3), reading(earlyNewAt, 9),
	}
	if got := EarlyResetsIn(real, eventschema.ProviderAnthropic, now.Add(-EarlyResetVisibleFor), now, never); len(got) != 1 {
		t.Errorf("a reset that stays low read as %d resets, want 1", len(got))
	}
}
