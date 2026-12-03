package moveverdict

import (
	"math/rand/v2"
	"testing"
)

func TestJudgeSequential(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		moved, movedBad, held int
		heldBad               int
		want                  Verdict
	}{
		{name: "missing holdouts", moved: 1000, movedBad: 1000, want: VerdictNotEnoughEvidence},
		{name: "wide bounds", moved: 30, movedBad: 8, held: 4, heldBad: 1, want: VerdictNotEnoughEvidence},
		{name: "drop", moved: 1000, movedBad: 450, held: 200, heldBad: 12, want: VerdictDropped},
		{name: "holds", moved: 1000, movedBad: 50, held: 200, heldBad: 10, want: VerdictHolds},
		{name: "endpoints", moved: 100, movedBad: 100, held: 100, want: VerdictDropped},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := JudgeSequential([]RandomizedCount{{Moved: tc.moved, MovedBad: tc.movedBad, Held: tc.held, HeldBad: tc.heldBad}})[0]
			if b.Verdict != tc.want || b.Lower < -1 || b.Upper > 1 || b.Lower > b.Upper {
				t.Fatalf("judged %+v, want %s and valid bounds", b, tc.want)
			}
		})
	}
}

func TestSequentialCoverageAcrossRepeatedLooks(t *testing.T) {
	const repetitions = 512
	rng := rand.New(rand.NewPCG(2, 19))
	var missed int
	for range repetitions {
		var cohort RandomizedCount
		for look := range 300 {
			if rng.Float64() < 0.1 {
				cohort.Held++
				if rng.Float64() < 0.20 {
					cohort.HeldBad++
				}
			} else {
				cohort.Moved++
				if rng.Float64() < 0.35 {
					cohort.MovedBad++
				}
			}
			if look%5 == 0 {
				b := JudgeSequential([]RandomizedCount{cohort})[0]
				if b.Lower > 0.15 || b.Upper < 0.15 {
					missed++
					break
				}
			}
		}
	}
	if missed > repetitions/20 {
		t.Fatalf("missed the true effect at some look in %d of %d experiments", missed, repetitions)
	}
}
