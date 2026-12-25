package friction

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"
)

var fixedAt = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)

// world is days around fixedAt with sessions a day of 100 Bash calls each,
// failing at before(day) until the fix and after(day) from then on.
func world(from, to, sessions int, failures func(day int) int) []Day {
	var out []Day
	for d := from; d <= to; d++ {
		day := Day{Date: DateOf(fixedAt.AddDate(0, 0, d)), Revisions: map[string]int{}, Models: map[string]int{"m1": 10}}
		for c := None + 1; c < numClasses; c++ {
			day.Revisions[c.String()] = c.Revision()
		}
		for s := range sessions {
			day.Rows = append(day.Rows, Row{Repo: "o/r", Session: fmt.Sprintf("%d-%d", d, s), Calls: 100, Bash: 100,
				Failures: map[string]int{BlockedWait.String(): failures(d)}})
		}
		out = append(out, day)
	}
	return out
}

func judgeAt(days []Day, after int) Outcome {
	return Judge(days, BlockedWait, "", fixedAt, fixedAt.AddDate(0, 0, after))
}

func step(before, after int) func(int) int {
	return func(d int) int {
		if d < 0 {
			return before
		}
		return after
	}
}

func TestJudge(t *testing.T) {
	const g = 15 // the first day with 14 whole days behind it
	for _, tc := range []struct {
		name string
		days []Day
		at   int
		want Verdict
	}{
		{"fell", world(-14, 20, 4, step(2, 0)), g, Fell},
		{"as before", world(-14, 20, 4, step(2, 2)), g, NotFallen},
		{"a third less is no clear fall", world(-14, 20, 4, step(3, 2)), g, NotFallen},
		{"worse", world(-14, 20, 4, step(1, 3)), g, NotFallen},
		{"thirteen days", world(-14, 20, 4, step(2, 0)), g - 1, TooEarly},
		// Fewer sessions also means fewer failures.
		{"hardly any work since", append(world(-14, -1, 4, step(2, 0)), world(14, 14, 1, step(2, 0))...), g, TooEarly},
		{"nothing counted before", world(0, 20, 4, step(2, 0)), g, NotMeasured},
		{"no failure before", world(-14, 20, 4, step(0, 0)), g, NotMeasured},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := judgeAt(tc.days, tc.at); got.Verdict != tc.want {
				t.Errorf("verdict = %q (%+v), want %q", got.Verdict, got, tc.want)
			}
		})
	}
}

// The day of the fix is on neither side, and later days do not change a
// verdict that had enough to go on.
func TestTheVerdictIsReachedOnce(t *testing.T) {
	days := world(-14, 60, 4, func(d int) int {
		switch {
		case d < 0:
			return 2
		case d == 0:
			return 90
		case d <= 14:
			return 0
		}
		return 50
	})
	first := judgeAt(days, 15)
	if first.Verdict != Fell || first.After.Failures != 0 || first.Before.Failures != 14*4*2 {
		t.Fatalf("outcome = %+v", first)
	}
	if later := judgeAt(days, 50); later != first {
		t.Errorf("later = %+v, first %+v", later, first)
	}
}

// With too few calls in two weeks, the days after are read on until ten
// failures would have been expected.
func TestAQuietPeriodIsReadOn(t *testing.T) {
	days := append(world(-14, -1, 4, step(2, 0)), world(1, 40, 1, step(2, 0))...)
	for i := range days {
		if days[i].Date > DateOf(fixedAt) {
			days[i].Rows[0].Bash, days[i].Rows[0].Calls = 25, 25
		}
	}
	if got := judgeAt(days, 18); got.Verdict != TooEarly {
		t.Errorf("after 17 days: %+v", got)
	}
	if got := judgeAt(days, 25); got.Verdict != Fell || got.After.To != DateOf(fixedAt.AddDate(0, 0, 20)) {
		t.Errorf("after 24 days: %+v", got)
	}
}

func TestAChangedDetectionIsNotMeasured(t *testing.T) {
	for _, ago := range []int{-3, 5} {
		days := world(-14, 20, 4, step(2, 0))
		for i := range days {
			if days[i].Date == DateOf(fixedAt.AddDate(0, 0, ago)) {
				days[i].Revisions[BlockedWait.String()]++
			}
		}
		if got := judgeAt(days, 15); got.Verdict != NotMeasured || got.Reason != ReasonDetection {
			t.Errorf("rules changed on day %d: %+v", ago, got)
		}
	}
	// The class went quiet and unknown failures rose: a reworded message.
	days := world(-14, 20, 4, step(2, 0))
	for i := range days {
		if days[i].Date > DateOf(fixedAt) {
			days[i].Rows[0].Failures[Unknown.String()] = 2
		}
	}
	if got := judgeAt(days, 15); got.Verdict != NotMeasured || got.Reason != ReasonUnknown {
		t.Errorf("unknown rose: %+v", got)
	}
}

func TestTheOutcomeNamesTheModels(t *testing.T) {
	days := world(-14, 20, 4, step(2, 0))
	for i := range days {
		if days[i].Date > DateOf(fixedAt.AddDate(0, 0, 3)) {
			days[i].Models = map[string]int{"m1": 1, "m2": 30}
		}
	}
	if got := judgeAt(days, 15); got.Before.Model != "m1" || got.After.Model != "m2" {
		t.Errorf("models = %q, %q", got.Before.Model, got.After.Model)
	}
}

// Where nothing changed, "fell" must be rare; where the mistake all but
// went, it must be found. Sessions differ as real ones do: most have no
// failure, a few have many.
func TestJudgeIsRarelyFooled(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	simulate := func(after float64) int {
		fell := 0
		for range 150 {
			days := world(-14, 20, 5, func(d int) int {
				rate := 1.0
				if d > 0 {
					rate = after
				}
				if rng.Float64() < 0.7 {
					return 0
				}
				return int(rng.ExpFloat64() * 7 * rate)
			})
			if judgeAt(days, 15).Verdict == Fell {
				fell++
			}
		}
		return fell
	}
	if n := simulate(1); n > 7 { // 5% of 150
		t.Errorf("no change read as fallen in %d of 150", n)
	}
	if n := simulate(0.1); n < 120 {
		t.Errorf("a fall to a tenth found in only %d of 150", n)
	}
}
