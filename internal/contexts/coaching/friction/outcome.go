package friction

import (
	"math"
	"math/rand/v2"
	"sort"
	"time"
)

// Verdict is whether a class failed less after the operator said it was
// fixed.
type Verdict string

// The verdicts.
const (
	// TooEarly: not two whole weeks yet, or too few calls since to tell.
	TooEarly Verdict = "too_early"
	// Fell: clearly less than half as often. Not proof of why.
	Fell Verdict = "fell"
	// NotFallen: enough calls to tell, and no clear fall.
	NotFallen Verdict = "not_fallen"
	// NotMeasured: the two periods cannot be compared.
	NotMeasured Verdict = "not_measured"
)

// Why an outcome is NotMeasured.
const (
	// ReasonNoBaseline: no failure was counted before the fix.
	ReasonNoBaseline = "no_baseline"
	// ReasonDetection: the class was detected by other rules on some days.
	ReasonDetection = "detection_changed"
	// ReasonUnknown: the class stopped and unknown failures rose, which
	// is what a reworded message looks like.
	ReasonUnknown = "unknown_failures_rose"
)

const (
	// JudgeDays is the length of the period before the fix and the
	// shortest one after it.
	JudgeDays = 14
	// minExpected is how many failures the old rate must have given after
	// the fix: with fewer, none is no news.
	minExpected = 10
	// maxRatio is what the upper bound of the rate ratio must be under.
	maxRatio = 0.5
	// resamples and upperRank give the 95% upper bound.
	resamples = 2000
	upperRank = resamples * 95 / 100
	// minUnknown and unknownRise are the rise in unknown failures that
	// casts doubt on a class that stopped.
	minUnknown  = 5
	unknownRise = 2
)

// Period is one side of the comparison.
type Period struct {
	From, To string
	// Failures among Calls calls of the class's tool.
	Calls, Failures int
	// Model is the model with the most turns.
	Model string
}

// Rate is the failures per 1,000 calls.
func (p Period) Rate() float64 {
	if p.Calls == 0 {
		return 0
	}
	return 1000 * float64(p.Failures) / float64(p.Calls)
}

// Days is how many days p spans; none when it ends before it starts.
func (p Period) Days() int {
	from, err1 := time.Parse(dateLayout, p.From)
	to, err2 := time.Parse(dateLayout, p.To)
	if err1 != nil || err2 != nil || to.Before(from) {
		return 0
	}
	return int(to.Sub(from).Hours()/24) + 1
}

// CallsNeeded is how many calls it takes, at p's rate, for a fall to show.
func (p Period) CallsNeeded() int {
	if p.Failures == 0 {
		return 0
	}
	return int(math.Ceil(minExpected * float64(p.Calls) / float64(p.Failures)))
}

// Outcome is what became of a class after a fix.
type Outcome struct {
	Verdict       Verdict
	Before, After Period
	// Reason says why a NotMeasured outcome is one.
	Reason string
}

// Judge compares how often c failed, in repo for a class counted per
// repository, in the two weeks before the day it was fixed and in those
// after. That day is on neither side. The verdict is reached on the first
// day with enough to go on and does not change after it: a test repeated
// every day would sooner or later find a fall by chance.
func Judge(days []Day, c Class, repo string, fixed, now time.Time) Outcome {
	day := func(n int) string { return DateOf(fixed.UTC().AddDate(0, 0, n)) }
	before := collect(days, c, repo, day(-JudgeDays), day(-1))
	yesterday := DateOf(now.UTC().AddDate(0, 0, -1))
	out := Outcome{Verdict: TooEarly, Before: before.period}
	if yesterday < day(JudgeDays) {
		out.After = collect(days, c, repo, day(1), yesterday).period
		return out
	}
	after := collect(days, c, repo, day(1), day(JudgeDays))
	if before.period.Failures == 0 {
		out.After, out.Verdict, out.Reason = after.period, NotMeasured, ReasonNoBaseline
		return out
	}
	for n := JudgeDays; before.period.Rate()*float64(after.period.Calls)/1000 < minExpected; {
		n++
		if day(n) > yesterday {
			out.After = after.period
			return out
		}
		after = collect(days, c, repo, day(1), day(n))
	}
	out.After = after.period
	switch {
	case before.otherRules || after.otherRules:
		out.Verdict, out.Reason = NotMeasured, ReasonDetection
	case after.period.Failures == 0 && after.unknown >= minUnknown &&
		after.unknownRate() > unknownRise*before.unknownRate():
		out.Verdict, out.Reason = NotMeasured, ReasonUnknown
	case ratioBound(before.sessions, after.sessions) < maxRatio:
		out.Verdict = Fell
	default:
		out.Verdict = NotFallen
	}
	return out
}

// sessionCount is one session's calls and failures in a period.
type sessionCount struct{ calls, failures int }

type collected struct {
	period   Period
	sessions []sessionCount
	// otherRules is whether a day was counted by other rules than today's.
	otherRules bool
	// unknown failures among all calls.
	unknown, calls int
}

func (c collected) unknownRate() float64 {
	if c.calls == 0 {
		return 0
	}
	return float64(c.unknown) / float64(c.calls)
}

func collect(days []Day, c Class, repo, from, to string) collected {
	out := collected{period: Period{From: from, To: to}}
	bySession := map[string]*sessionCount{}
	models := map[string]int{}
	name, unknown := c.String(), Unknown.String()
	for _, d := range days {
		if d.Date < from || d.Date > to {
			continue
		}
		out.otherRules = out.otherRules || d.Revisions[name] != c.Revision()
		for m, n := range d.Models {
			models[m] += n
		}
		for _, r := range d.Rows {
			out.unknown += r.Failures[unknown]
			out.calls += r.Calls
			if c.PerRepository() && r.Repo != repo {
				continue
			}
			s := bySession[r.Session]
			if s == nil {
				s = &sessionCount{}
				bySession[r.Session] = s
			}
			s.calls += callsOf(c, r)
			s.failures += r.Failures[name]
		}
	}
	// In a fixed order, so the resampling gives the same answer each time.
	ids := make([]string, 0, len(bySession))
	for id := range bySession {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		s := *bySession[id]
		out.sessions = append(out.sessions, s)
		out.period.Calls += s.calls
		out.period.Failures += s.failures
	}
	for m, n := range models {
		if best := models[out.period.Model]; n > best || n == best && m < out.period.Model {
			out.period.Model = m
		}
	}
	return out
}

// ratioBound is the 95% upper bound of the failure rate after over the
// one before. Whole sessions are resampled, because a session's failures
// come together: taken call by call, one bad session looks like proof.
func ratioBound(before, after []sessionCount) float64 {
	if len(before) == 0 || len(after) == 0 {
		return math.Inf(1)
	}
	rng := rand.New(rand.NewPCG(23, 1115)) //nolint:gosec // a repeatable sample, not a secret
	rate := func(s []sessionCount) float64 {
		var calls, failures int
		for range s {
			x := s[rng.IntN(len(s))]
			calls += x.calls
			failures += x.failures
		}
		if calls == 0 {
			return 0
		}
		return float64(failures) / float64(calls)
	}
	ratios := make([]float64, resamples)
	for i := range ratios {
		b, a := rate(before), rate(after)
		if b == 0 {
			ratios[i] = math.Inf(1)
			continue
		}
		ratios[i] = a / b
	}
	sort.Float64s(ratios)
	return ratios[upperRank]
}
