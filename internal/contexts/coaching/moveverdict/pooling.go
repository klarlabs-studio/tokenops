package moveverdict

import "slices"

// PooledTaskBound describes human-assessed task outcomes for one kind. Sibling
// kinds inform the prior; the likelihood counts only the named kind's outcomes.
type PooledTaskBound struct {
	RandomizedCount
	SiblingMoved      int     `json:"sibling_moved"`
	SiblingMovedBad   int     `json:"sibling_moved_bad"`
	SiblingHeld       int     `json:"sibling_held"`
	SiblingHeldBad    int     `json:"sibling_held_bad"`
	NominalConfidence float64 `json:"nominal_confidence"`
	Lower             float64 `json:"lower"`
	Upper             float64 `json:"upper"`
}

// PoolTaskBounds borrows across kinds for the exact assignment and holdout
// rate. For each arm, sibling counts select one of five fixed beta priors.
// Giving each candidate alpha/5 protects against switching priors across
// looks, even when sibling and target outcomes are dependent. The remaining
// assumption is a stable conditional Bernoulli rate among the observed
// adjudications in each target arm. The coverage argument applies to
// cumulative looks within each cohort. A rolling window of selectively
// assessed tasks supports descriptive use.
func PoolTaskBounds(counts []RandomizedCount) []PooledTaskBound {
	const confidence = 0.95
	byPair := map[RandomAssignment]RandomizedCount{}
	for _, c := range counts {
		if c.valid() {
			total := byPair[c.RandomAssignment]
			total.Moved += c.Moved
			total.MovedBad += c.MovedBad
			total.Held += c.Held
			total.HeldBad += c.HeldBad
			byPair[c.RandomAssignment] = total
		}
	}
	var out []PooledTaskBound
	for _, c := range counts {
		if !c.valid() {
			continue
		}
		t := byPair[c.RandomAssignment]
		moved, movedBad := t.Moved-c.Moved, t.MovedBad-c.MovedBad
		held, heldBad := t.Held-c.Held, t.HeldBad-c.HeldBad
		if moved == 0 || held == 0 {
			continue
		}
		movedLower, movedUpper := siblingSequence(c.Moved, c.MovedBad, moved, movedBad, (1-confidence)/2)
		heldLower, heldUpper := siblingSequence(c.Held, c.HeldBad, held, heldBad, (1-confidence)/2)
		out = append(out, PooledTaskBound{
			RandomizedCount: c, SiblingMoved: moved, SiblingMovedBad: movedBad, SiblingHeld: held, SiblingHeldBad: heldBad,
			NominalConfidence: confidence, Lower: movedLower - heldUpper, Upper: movedUpper - heldLower,
		})
	}
	slices.SortFunc(out, func(a, b PooledTaskBound) int {
		return compareRandomized(a.RandomizedCount, b.RandomizedCount)
	})
	return out
}

func siblingSequence(n, bad, siblingN, siblingBad int, alpha float64) (float64, float64) {
	// Use a uniform prior at the middle bucket, and mildly informative
	// priors for the four other centers. The grid is fixed in advance.
	priors := [][2]float64{{1, 9}, {3, 7}, {1, 1}, {7, 3}, {9, 1}}
	rate := float64(siblingBad) / float64(siblingN)
	bucket := min(int(rate*float64(len(priors))), len(priors)-1)
	prior := priors[bucket]
	return betaBernoulliSequence(n, bad, alpha/float64(len(priors)), prior[0], prior[1])
}
