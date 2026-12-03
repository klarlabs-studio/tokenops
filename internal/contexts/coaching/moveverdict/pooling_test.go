package moveverdict

import (
	"math/rand/v2"
	"testing"
)

func TestPoolTaskBoundsUsesExactPairAndOwnLikelihood(t *testing.T) {
	pair := RandomAssignment{AssignedFrom: "from-v1", AssignedTo: "to-v1", HoldoutPercent: 10}
	otherModel, otherRate := pair, pair
	otherModel.AssignedFrom = "from-v2"
	otherRate.HoldoutPercent = 5
	edit := RandomizedCount{Kind: "edit", RandomAssignment: pair, Moved: 90, MovedBad: 10, Held: 9, HeldBad: 1}
	review := RandomizedCount{Kind: "review", RandomAssignment: pair, Moved: 50, MovedBad: 7, Held: 5, HeldBad: 2}
	input := []RandomizedCount{review, edit, {Kind: "other-model", RandomAssignment: otherModel, Moved: 900, Held: 100},
		{Kind: "other-rate", RandomAssignment: otherRate, Moved: 900, Held: 100}}
	got := PoolTaskBounds(input)
	if len(got) != 2 || got[0].RandomizedCount != edit || got[0].SiblingMoved != 50 || got[0].SiblingMovedBad != 7 ||
		got[0].SiblingHeld != 5 || got[0].SiblingHeldBad != 2 || got[1].RandomizedCount != review {
		t.Fatalf("pooled bounds = %+v", got)
	}
	// The prior should change the interval, without adding any trials.
	input[0].MovedBad, input[0].HeldBad = 42, 4
	changed := PoolTaskBounds(input)[0]
	if changed.RandomizedCount != edit || changed.Lower == got[0].Lower || changed.Upper == got[0].Upper {
		t.Fatalf("prior did not change bounds as expected: %+v vs %+v", got[0], changed)
	}
}

func TestPooledCoverageAcrossRepeatedLooks(t *testing.T) {
	const repetitions = 512
	rng := rand.New(rand.NewPCG(4, 17))
	var missed int
	for range repetitions {
		var bad int
		for n := 1; n <= 300; n++ {
			if rng.Float64() < 0.2 {
				bad++
			}
			if n%5 != 0 {
				continue
			}
			// Stress selection by trying every possible sibling choice at
			// each look, including choices that depend on the target data.
			miss := false
			for siblingBad := range 11 {
				lo, hi := siblingSequence(n, bad, 10, siblingBad, 0.05)
				miss = miss || lo > 0.2 || hi < 0.2
			}
			if miss {
				missed++
				break
			}
		}
	}
	if missed > repetitions/20 {
		t.Fatalf("missed at some look in %d of %d experiments", missed, repetitions)
	}
}
