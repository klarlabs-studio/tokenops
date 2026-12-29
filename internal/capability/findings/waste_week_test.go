package findings

import (
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/avoidable"
	wastetax "go.klarlabs.de/tokenops/internal/contexts/coaching/waste"
	"go.klarlabs.de/tokenops/internal/contexts/learning"
	"go.klarlabs.de/tokenops/internal/contexts/measurement"
)

func weekReport(ready bool) avoidable.Report {
	since := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)
	cls := func(c wastetax.Class, usd float64) avoidable.ClassCost {
		return avoidable.ClassCost{Class: c, Name: wastetax.ClassName(c), Amount: avoidable.Amount{Tokens: int64(usd * 1000), APIEquivalentUSD: usd}}
	}
	next := avoidable.Guardrail{Capability: learning.CapabilityReadGuard, Name: "read guard", Stage: learning.StageShadow,
		Next: learning.StageAdvise, Ready: ready, Promote: "tokenops coach set waste advise", Bar: "✗ shadow calls: 12 (needs 50)"}
	return avoidable.Report{
		Since: since, Until: since.Add(7 * 24 * time.Hour),
		Avoidable: avoidable.Amount{Tokens: 12_500, APIEquivalentUSD: 12.5,
			WindowShare: []avoidable.WindowShare{{Provider: "anthropic", Window: "weekly", Pct: 6.25}}},
		Classes: []avoidable.ClassCost{
			cls(wastetax.ClassReread, 2), cls(wastetax.ClassCacheRebuild, 0), cls(wastetax.ClassAbandoned, 8), cls(wastetax.ClassRetryLoop, 2.5),
		},
		Realized: avoidable.Realized{USD: 1.5},
		Next:     &next,
		Headline: "x",
	}
}

// A finding for one week: the plan reading where one is set, the
// classes, and the next guardrail.
func weekFinding(t *testing.T, r avoidable.Report) Finding {
	t.Helper()
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	f := wasteWeek(&avoidable.Snapshot{ComputedAt: now.Add(-time.Hour), Report: r}, now)
	if len(f) != 1 {
		t.Fatalf("findings = %+v", f)
	}
	if f[0].Kind != KindWaste || f[0].Level != LevelInfo || f[0].Key != "waste:week" {
		t.Errorf("finding = %+v", f[0])
	}
	return f[0]
}

// withClassShares gives each class its share of the weekly window, at
// 2,000 tokens per percent as the total's 6.25% has it.
func withClassShares(r avoidable.Report) avoidable.Report {
	for i, c := range r.Classes {
		if c.Tokens > 0 {
			r.Classes[i].WindowShare = []avoidable.WindowShare{{Provider: "anthropic", Window: "weekly", Pct: float64(c.Tokens) / 2_000}}
		}
	}
	return r
}

// On a flat-rate plan the week's waste is a share of a window: the
// dollars are what the usage would cost at API prices, which nobody paid,
// so they lead nothing. Each class is its share of the same window.
func TestWasteWeekOnAPlanLeadsWithTheWindowShare(t *testing.T) {
	for _, ready := range []bool{true, false} {
		got := weekFinding(t, withClassShares(weekReport(ready)))
		if got.Title != "Last 7 days: ~6.2% of a weekly window avoidable" {
			t.Errorf("title = %q", got.Title)
		}
		if !strings.HasPrefix(got.Evidence, "abandoned sessions 4.0% · retry loops and runaway growth 1.2% · redundant re-reads 1.0%") {
			t.Errorf("evidence = %q", got.Evidence)
		}
		// What the guardrails saved is said in words, at API prices.
		if !strings.Contains(got.Evidence, "Guardrails already saved ~$1.50 at API prices") || strings.Contains(got.Title, "realized") {
			t.Errorf("realized: title %q, evidence %q", got.Title, got.Evidence)
		}
		if ready && !strings.Contains(got.Action, "`tokenops coach set waste advise`") {
			t.Errorf("ready action = %q", got.Action)
		}
		if !ready && (!strings.Contains(got.Action, "still gathering evidence") || !strings.Contains(got.Action, "tokenops spend waste")) {
			t.Errorf("not-ready action = %q", got.Action)
		}
	}
}

// Nothing saved yet says nothing about it: "$0.00 realized" read as a
// figure that had gone wrong.
func TestWasteWeekLeavesOutNothingSaved(t *testing.T) {
	r := withClassShares(weekReport(true))
	r.Realized = avoidable.Realized{}
	got := weekFinding(t, r)
	if strings.Contains(got.Title+got.Evidence, "realized") || strings.Contains(got.Title+got.Evidence, "saved") {
		t.Errorf("finding = %+v", got)
	}
}

// Where a provider bills per use (an API key, pay as you go), the
// avoidable part is money spent and leads in dollars, class by class.
func TestWasteWeekBilledPerUseLeadsWithDollars(t *testing.T) {
	r := weekReport(true)
	r.Avoidable.WindowShare = nil
	r.Avoidable.BilledUSD = 12.5
	for i := range r.Classes {
		r.Classes[i].BilledUSD = r.Classes[i].APIEquivalentUSD
	}
	got := weekFinding(t, r)
	if got.Title != "Last 7 days: ~$12.50 avoidable" {
		t.Errorf("title = %q", got.Title)
	}
	if !strings.HasPrefix(got.Evidence, "abandoned sessions $8.00 · retry loops and runaway growth $2.50 · redundant re-reads $2.00") {
		t.Errorf("evidence = %q", got.Evidence)
	}
}

// A plan and a billed provider together: the plan's share leads and the
// billed dollars follow it.
func TestWasteWeekPlanAndBilled(t *testing.T) {
	r := withClassShares(weekReport(true))
	r.Avoidable.BilledUSD = 4
	got := weekFinding(t, r)
	if got.Title != "Last 7 days: ~6.2% of a weekly window avoidable, plus $4.00 billed per use" {
		t.Errorf("title = %q", got.Title)
	}
}

// Neither a calibrated plan nor a bill: the dollars are all there is,
// and they say they are API prices.
func TestWasteWeekWithoutAPlanReading(t *testing.T) {
	r := weekReport(true)
	r.Avoidable.WindowShare = nil
	got := weekFinding(t, r)
	if got.Title != "Last 7 days: ~$12.50 avoidable at API prices" {
		t.Errorf("title = %q", got.Title)
	}
	if !strings.HasPrefix(got.Evidence, "abandoned sessions $8.00 · ") {
		t.Errorf("evidence = %q", got.Evidence)
	}
}

// Nothing avoidable, no run yet, or a run too old to trust: no finding.
func TestWasteWeekQuiet(t *testing.T) {
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	empty := weekReport(true)
	empty.Avoidable, empty.Headline = avoidable.Amount{}, ""
	for name, s := range map[string]*avoidable.Snapshot{
		"no run":  nil,
		"nothing": {ComputedAt: now, Report: empty},
		"stale":   {ComputedAt: now.Add(-avoidable.MaxSnapshotAge - time.Hour), Report: weekReport(true)},
	} {
		if f := wasteWeek(s, now); len(f) != 0 {
			t.Errorf("%s: %+v", name, f)
		}
	}
}

// Compute carries it.
func TestComputeShowsTheWasteWeek(t *testing.T) {
	r := Compute(Inputs{Waste: &avoidable.Snapshot{ComputedAt: time.Now(), Report: weekReport(true)}})
	for _, f := range r.Findings {
		if f.Kind == KindWaste && strings.HasPrefix(f.Title, "Last 7 days") {
			return
		}
	}
	t.Errorf("findings = %+v", r.Findings)
}

// withRebuilds gives the week cache rebuilds split by cause.
// withRebuilds files each cause under the rebuild class it belongs to.
func withRebuilds(r avoidable.Report, causes ...avoidable.CauseCost) avoidable.Report {
	for _, class := range []wastetax.Class{wastetax.ClassCacheRebuild, wastetax.ClassIdleRebuild} {
		if !hasClass(r, class) {
			r.Classes = append(r.Classes, avoidable.ClassCost{Class: class, Name: wastetax.ClassName(class)})
		}
	}
	for i, c := range r.Classes {
		if c.Class != wastetax.ClassCacheRebuild && c.Class != wastetax.ClassIdleRebuild {
			continue
		}
		var mine []avoidable.CauseCost
		var usd float64
		var tokens int64
		for _, x := range causes {
			if wastetax.RebuildClass(x.Cause) != c.Class {
				continue
			}
			mine = append(mine, x)
			usd += x.APIEquivalentUSD
			tokens += x.Tokens
		}
		r.Classes[i].Causes = mine
		r.Classes[i].APIEquivalentUSD, r.Classes[i].Tokens = usd, tokens
	}
	return r
}

func cause(c wastetax.RebuildCause, usd float64, ttl string) avoidable.CauseCost {
	return avoidable.CauseCost{Cause: c, Name: wastetax.RebuildCauseName(c), TTL: ttl, Turns: 1,
		Amount: avoidable.Amount{Tokens: int64(usd * 1000), APIEquivalentUSD: usd}}
}

// The finding names what most cache rebuilds came after, in words the
// operator can act on.
func TestWasteWeekNamesTheTopRebuildCause(t *testing.T) {
	cases := []struct {
		name   string
		causes []avoidable.CauseCost
		want   string
	}{
		{"idle gaps on the five-minute cache", []avoidable.CauseCost{cause(wastetax.CauseTTLExpired, 3, "5m"), cause(wastetax.CausePrefixChanged, 1, "")},
			"Most cache rebuilds came after idle gaps over 5 minutes."},
		{"idle gaps on the hour cache", []avoidable.CauseCost{cause(wastetax.CauseTTLExpired, 3, "1h")},
			"Most cache rebuilds came after idle gaps over an hour."},
		{"no majority", []avoidable.CauseCost{cause(wastetax.CauseModelSwitch, 2, ""), cause(wastetax.CauseTTLExpired, 1.5, "5m"), cause(wastetax.CausePrefixChanged, 1.5, "")},
			"Cache rebuilds came most often after model switches."},
		{"prefix changes", []avoidable.CauseCost{cause(wastetax.CausePrefixChanged, 3, "")},
			"Most cache rebuilds came after changes early in the prompt (a timestamp, the tool set)."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := weekFinding(t, withRebuilds(weekReport(false), c.causes...))
			if !strings.Contains(f.Evidence, c.want) {
				t.Errorf("evidence %q lacks %q", f.Evidence, c.want)
			}
		})
	}
	// Unexplained rebuilds name no cause; no rebuilds, no sentence.
	for _, r := range []avoidable.Report{withRebuilds(weekReport(false), cause(wastetax.CauseUnknown, 3, "")), weekReport(false)} {
		if f := weekFinding(t, r); strings.Contains(f.Evidence, "cache rebuilds") || strings.Contains(f.Evidence, "Cache rebuilds") {
			t.Errorf("a cause named without one: %q", f.Evidence)
		}
	}
}

func hasClass(r avoidable.Report, class wastetax.Class) bool {
	for _, c := range r.Classes {
		if c.Class == class {
			return true
		}
	}
	return false
}

// With no guardrail to switch on, the action names the fix of the class
// that carries the most dollars among those that act; inferred classes
// are not what a developer is told to change.
func TestWasteWeekActionNamesTheLargestClassFix(t *testing.T) {
	r := weekReport(false)
	r.Next = nil
	for i := range r.Classes {
		switch r.Classes[i].Class {
		case wastetax.ClassReread:
			r.Classes[i].Fix = "let the read guard refuse unchanged re-reads"
		case wastetax.ClassRetryLoop:
			r.Classes[i].Fix = "stop a repeated prompt after a few tries"
		case wastetax.ClassAbandoned:
			r.Classes[i].Fix = "end a session that has no task left"
			r.Classes[i].Inferred = true
		}
	}
	f := weekFinding(t, r)
	if !strings.Contains(f.Action, "stop a repeated prompt after a few tries") {
		t.Errorf("action %q does not name the largest acting class's fix", f.Action)
	}
}

// The glance's waste line names what was prevented beside what is still
// found, both in the title; without a prevented mechanism it is as before.
func TestWasteWeekTitleNamesPreventedBesideFound(t *testing.T) {
	r := withClassShares(weekReport(true))
	r.Prevented = avoidable.Prevented{USD: 2, Mechanisms: []avoidable.Mechanism{
		{Key: avoidable.MechReadGuard, Name: "re-reads refused", Count: 3, USD: measurement.Estimated(2, "read guard ledger", "")}}}
	got := weekFinding(t, r)
	want := "Last 7 days: prevented ~$2.00, found ~6.2% of a weekly window avoidable"
	if got.Title != want {
		t.Errorf("title = %q, want %q", got.Title, want)
	}
}

// The action leads with the class the list ranks first. Over-tiering took
// 3.9% of the window and idle rebuilds 0.8%, but the rebuilds' cache
// writes cost more at API prices; ranking the action by those dollars led
// a finding listing over-tiering first with the advice for idle rebuilds.
func TestWasteWeekActionFollowsTheListedRanking(t *testing.T) {
	r := weekReport(false)
	r.Next = nil
	r.Avoidable.WindowShare = []avoidable.WindowShare{{Provider: "anthropic", Window: "weekly", Pct: 4.7}}
	share := func(pct float64) []avoidable.WindowShare {
		return []avoidable.WindowShare{{Provider: "anthropic", Window: "weekly", Pct: pct}}
	}
	r.Classes = []avoidable.ClassCost{
		{Class: wastetax.ClassIdleRebuild, Name: wastetax.ClassName(wastetax.ClassIdleRebuild), Fix: wastetax.FixOf(wastetax.ClassIdleRebuild),
			Amount: avoidable.Amount{Tokens: 800, APIEquivalentUSD: 9, WindowShare: share(0.8)}},
		{Class: wastetax.ClassOverTiered, Name: wastetax.ClassName(wastetax.ClassOverTiered), Fix: wastetax.FixOf(wastetax.ClassOverTiered),
			Amount: avoidable.Amount{Tokens: 3_900, APIEquivalentUSD: 3, WindowShare: share(3.9)}},
	}
	f := weekFinding(t, r)
	if !strings.HasPrefix(f.Evidence, "over-tiered model 3.9% · idle cache rebuilds 0.8%") {
		t.Errorf("evidence = %q", f.Evidence)
	}
	if !strings.Contains(f.Action, "over-tiered model (3.9%)") || !strings.Contains(f.Action, wastetax.FixOf(wastetax.ClassOverTiered)) {
		t.Errorf("action %q does not lead with the class the list ranks first", f.Action)
	}
	if strings.Contains(f.Action, "cache") {
		t.Errorf("action %q leads with the smaller class", f.Action)
	}
	if !strings.Contains(f.Action, "estimates") {
		t.Errorf("action %q does not say its figures are estimates", f.Action)
	}
}

// The list under the total breaks that total down. An inferred class is
// left out of the total, so it is left out of the list too: listed, it read
// as a part many times the size of the whole, above the class the action
// calls the largest.
func TestWasteWeekListsOnlyClassesTheTotalCounts(t *testing.T) {
	infer := func(r avoidable.Report) avoidable.Report {
		for i := range r.Classes {
			if r.Classes[i].Class == wastetax.ClassAbandoned {
				r.Classes[i].Inferred = true
			}
		}
		return r
	}
	billed := weekReport(false)
	billed.Avoidable.WindowShare = nil
	billed.Avoidable.BilledUSD = 4.5
	for i := range billed.Classes {
		billed.Classes[i].BilledUSD = billed.Classes[i].APIEquivalentUSD
	}
	apiPrices := weekReport(false)
	apiPrices.Avoidable.WindowShare = nil

	for name, r := range map[string]avoidable.Report{
		"window share": withClassShares(weekReport(false)),
		"billed":       billed,
		"API prices":   apiPrices,
	} {
		got := weekFinding(t, infer(r))
		if strings.Contains(got.Evidence, "abandoned sessions") {
			t.Errorf("%s: evidence lists a class the total does not count: %q", name, got.Evidence)
		}
		if !strings.HasPrefix(got.Evidence, "retry loops and runaway growth ") {
			t.Errorf("%s: evidence = %q", name, got.Evidence)
		}
	}
}
