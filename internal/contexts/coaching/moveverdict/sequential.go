package moveverdict

import (
	"cmp"
	"math"
	"slices"
)

// RandomizedCount counts settled early outcomes for one catalog assignment policy.
type RandomizedCount struct {
	Kind string `json:"kind"`
	RandomAssignment
	Moved    int `json:"moved"`
	MovedBad int `json:"moved_bad"`
	Held     int `json:"held"`
	HeldBad  int `json:"held_bad"`
}

// SequentialBelief measures the moved-minus-held bad outcome rate for a single
// randomized cohort. It describes early subagent outcomes in shadow mode.
type SequentialBelief struct {
	RandomizedCount
	Confidence float64 `json:"confidence"`
	Lower      float64 `json:"lower"`
	Upper      float64 `json:"upper"`
	Threshold  float64 `json:"threshold"`
	Verdict    Verdict `json:"verdict"`
}

// JudgeSequential estimates the bad-outcome rate difference in each cohort.
// The bounds are time-uniform per cohort under stable conditional Bernoulli
// rates in both arms. Testing across catalog assignments is a separate matter.
func JudgeSequential(counts []RandomizedCount) []SequentialBelief {
	const confidence = 0.95
	var beliefs []SequentialBelief
	for _, c := range counts {
		if c.MovedBad < 0 || c.MovedBad > c.Moved || c.HeldBad < 0 || c.HeldBad > c.Held {
			continue
		}
		alphaArm := (1 - confidence) / 2
		movedLower, movedUpper := bernoulliSequence(c.Moved, c.MovedBad, alphaArm)
		heldLower, heldUpper := bernoulliSequence(c.Held, c.HeldBad, alphaArm)
		b := SequentialBelief{
			RandomizedCount: c, Confidence: confidence,
			Lower: movedLower - heldUpper, Upper: movedUpper - heldLower,
			Threshold: SubagentPolicy.MinDrop, Verdict: VerdictNotEnoughEvidence,
		}
		if c.Moved > 0 && c.Held > 0 {
			switch {
			case b.Lower > b.Threshold:
				b.Verdict = VerdictDropped
			case b.Upper < b.Threshold:
				b.Verdict = VerdictHolds
			}
		}
		beliefs = append(beliefs, b)
	}
	slices.SortFunc(beliefs, func(a, b SequentialBelief) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.AssignedFrom, b.AssignedFrom),
			cmp.Compare(a.AssignedTo, b.AssignedTo), cmp.Compare(a.HoldoutPercent, b.HoldoutPercent))
	})
	return beliefs
}

// bernoulliSequence inverts a Bernoulli likelihood ratio mixed over a uniform
// Beta(1,1) alternative. Ville's inequality bounds the chance of crossing
// 1/alpha at any look. The two arms use a union bound to cover the difference.
func bernoulliSequence(n, bad int, alpha float64) (float64, float64) {
	if n == 0 {
		return 0, 1
	}
	failures, successes := float64(bad), float64(n-bad)
	a, _ := math.Lgamma(failures + 1)
	b, _ := math.Lgamma(successes + 1)
	ab, _ := math.Lgamma(float64(n) + 2)
	logMixture := a + b - ab
	logLimit := -math.Log(alpha)
	outside := func(p float64) bool {
		ratio := logMixture
		if failures != 0 {
			ratio -= failures * math.Log(p)
		}
		if successes != 0 {
			ratio -= successes * math.Log1p(-p)
		}
		return ratio > logLimit
	}
	rate := failures / float64(n)
	lo, hi := 0.0, rate
	for range 48 {
		mid := (lo + hi) / 2
		if outside(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	lower := lo
	lo, hi = rate, 1
	for range 48 {
		mid := (lo + hi) / 2
		if outside(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return lower, hi
}
