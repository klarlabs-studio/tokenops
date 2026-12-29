package findings

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/avoidable"
	wastetax "go.klarlabs.de/tokenops/internal/contexts/coaching/waste"
)

// shownClasses bounds the waste classes the weekly finding names.
const shownClasses = 3

// minBilledUSD is the least billed amount worth naming beside a plan's
// share: under a cent it reads as noise.
const minBilledUSD = 0.01

// wasteWeek is the week's waste report as one ambient finding: what was
// avoidable, in the currency the operator pays in, the classes that
// carried it, what the guardrails already saved, and the guardrail to
// switch on next. It shows while the daemon's daily run is fresh and
// found anything.
//
// On a flat-rate plan the avoidable usage cost nothing beyond the plan;
// what it took is a share of a window, so that leads and the classes are
// shares of the same window. Dollars lead only where a provider billed
// per use, and are the API price, said so, when neither is known.
func wasteWeek(s *avoidable.Snapshot, now time.Time) []Finding {
	if s == nil || now.Sub(s.ComputedAt) > avoidable.MaxSnapshotAge {
		return nil
	}
	r := s.Report
	if r.Avoidable.Tokens <= 0 || r.Avoidable.APIEquivalentUSD <= 0 {
		return nil
	}
	days := int(math.Round(r.Until.Sub(r.Since).Hours() / 24))
	share := largestShare(r.Avoidable.WindowShare)
	billed := r.Avoidable.BilledUSD >= minBilledUSD
	var title string
	// measure is the one ranking the finding uses: the classes it lists
	// and the class whose fix it leads with are ranked by the same figure.
	// The action used to be picked by API-equivalent dollars while the
	// list was ranked by window share, so a finding listing over-tiering
	// at 3.9% led with the fix for idle rebuilds at 0.8%.
	var measure func(avoidable.ClassCost) (float64, string)
	switch {
	case share.Pct > 0:
		title = fmt.Sprintf("Last %d days: ~%.1f%% of a %s window avoidable", days, share.Pct, share.Window)
		if billed {
			title += fmt.Sprintf(", plus %s billed per use", money(r.Avoidable.BilledUSD))
		}
		measure = func(c avoidable.ClassCost) (float64, string) {
			pct := shareOf(c.WindowShare, share)
			return pct, fmt.Sprintf("%.1f%%", pct)
		}
	case billed:
		title = fmt.Sprintf("Last %d days: ~%s avoidable", days, money(r.Avoidable.BilledUSD))
		measure = func(c avoidable.ClassCost) (float64, string) { return c.BilledUSD, money(c.BilledUSD) }
	default:
		title = fmt.Sprintf("Last %d days: ~%s avoidable at API prices", days, money(r.Avoidable.APIEquivalentUSD))
		measure = func(c avoidable.ClassCost) (float64, string) {
			return c.APIEquivalentUSD, money(c.APIEquivalentUSD)
		}
	}
	parts := classParts(r.Classes, measure)
	if r.Prevented.Active() {
		title = fmt.Sprintf("Last %d days: prevented %s, found %s", days, r.Prevented.Words(), strings.TrimPrefix(title, fmt.Sprintf("Last %d days: ", days)))
	}
	evidence := strings.Join(parts, " · ")
	if why := rebuildCause(r.Classes); why != "" {
		evidence = strings.TrimPrefix(evidence+". "+why, ". ")
	}
	if r.Realized.USD >= minBilledUSD {
		evidence = strings.TrimPrefix(evidence+". Guardrails already saved ~"+money(r.Realized.USD)+" at API prices", ". ")
	}

	action := "`tokenops spend waste` shows each class and how it is found."
	if c, figure, ok := largestFix(r.Classes, measure); ok {
		action = fmt.Sprintf("Largest class with a fix: %s (%s) — %s. The figures are estimates from your records; `tokenops spend waste` shows each class and how it is found.", c.Name, figure, c.Fix)
	}
	if n := r.Next; n != nil {
		switch {
		case n.Ready && strings.HasPrefix(n.Promote, "tokenops "):
			action = fmt.Sprintf("Next guardrail: the %s, ready to %s. `%s` takes the step; nothing changes until you do.", n.Name, n.Next, n.Promote)
		case n.Ready:
			action = fmt.Sprintf("Next guardrail: the %s, ready to %s: %s.", n.Name, n.Next, n.Promote)
		default:
			action = fmt.Sprintf("Next guardrail: the %s, still gathering evidence. `tokenops spend waste` shows each class and what the %s still needs.", n.Name, n.Name)
		}
	}
	return []Finding{{Key: key(KindWaste, "week"), Kind: KindWaste, Level: LevelInfo, Title: title, Evidence: evidence, Action: action}}
}

// largestFix is the class, with its figure, that ranks first by measure
// among those with a fix that were observed rather than inferred, so the
// action leads with the class the list ranks highest that can be acted
// on. When no class carries a figure by measure (a window share with no
// per-class split), it ranks by API-equivalent dollars, said so. False
// when none has a positive figure either way.
func largestFix(classes []avoidable.ClassCost, measure func(avoidable.ClassCost) (float64, string)) (avoidable.ClassCost, string, bool) {
	if c, words, ok := rankFix(classes, measure); ok {
		return c, words, true
	}
	return rankFix(classes, func(c avoidable.ClassCost) (float64, string) {
		return c.APIEquivalentUSD, money(c.APIEquivalentUSD) + " at API prices"
	})
}

func rankFix(classes []avoidable.ClassCost, measure func(avoidable.ClassCost) (float64, string)) (avoidable.ClassCost, string, bool) {
	var best avoidable.ClassCost
	var bestV float64
	var bestWords string
	for _, c := range classes {
		if c.Inferred || c.Fix == "" {
			continue
		}
		if v, words := measure(c); v > bestV {
			best, bestV, bestWords = c, v, words
		}
	}
	return best, bestWords, bestV > 0
}

// rebuildCause says what most cache rebuilds came after, across the
// rebuild classes (the cache rebuilt cold, and rebuilt after an idle gap),
// or "" when none were found or their top cause is unexplained.
func rebuildCause(classes []avoidable.ClassCost) string {
	var causes []avoidable.CauseCost
	var total int64
	for _, c := range classes {
		if c.Class != wastetax.ClassCacheRebuild && c.Class != wastetax.ClassIdleRebuild {
			continue
		}
		causes = append(causes, c.Causes...)
		total += c.Tokens
	}
	var top avoidable.CauseCost
	for _, c := range causes {
		if c.Tokens > top.Tokens {
			top = c
		}
	}
	phrase := causePhrase(top)
	if top.Tokens <= 0 || phrase == "" {
		return ""
	}
	if top.Tokens*2 > total {
		return "Most cache rebuilds came after " + phrase + "."
	}
	return "Cache rebuilds came most often after " + phrase + "."
}

// causePhrase is a cause as what a rebuild came after.
func causePhrase(c avoidable.CauseCost) string {
	switch c.Cause {
	case wastetax.CauseTTLExpired:
		if c.TTL == "1h" {
			return "idle gaps over an hour"
		}
		return "idle gaps over 5 minutes"
	case wastetax.CauseModelSwitch:
		return "model switches"
	case wastetax.CausePrefixChanged:
		return "changes early in the prompt (a timestamp, the tool set)"
	}
	return ""
}

// largestShare is the window the amount took most of.
func largestShare(ss []avoidable.WindowShare) avoidable.WindowShare {
	var best avoidable.WindowShare
	for _, w := range ss {
		if w.Pct > best.Pct {
			best = w
		}
	}
	return best
}

// shareOf is the share of the same provider's window in ss.
func shareOf(ss []avoidable.WindowShare, of avoidable.WindowShare) float64 {
	for _, w := range ss {
		if w.Provider == of.Provider && w.Window == of.Window {
			return w.Pct
		}
	}
	return 0
}

// classParts names the classes that carried the most of the total, by
// measure, each with its figure. An inferred class is not in the total, so
// it is not named under it; `tokenops spend waste` shows it, marked.
func classParts(classes []avoidable.ClassCost, measure func(avoidable.ClassCost) (float64, string)) []string {
	sorted := append([]avoidable.ClassCost(nil), classes...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, _ := measure(sorted[i])
		b, _ := measure(sorted[j])
		return a > b
	})
	var parts []string
	for _, c := range sorted {
		v, words := measure(c)
		if v <= 0 || len(parts) == shownClasses {
			break
		}
		if c.Inferred {
			continue
		}
		parts = append(parts, c.Name+" "+words)
	}
	return parts
}
