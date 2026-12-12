package state

import (
	"slices"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
	"go.klarlabs.de/tokenops/internal/contexts/spend/providers"
)

// AnnotateCoverage marks each plan source that needs attention while
// another source of the same provider reads the same plan windows and is
// producing now. Such a source is a lost backup, not a lost reading: its
// severity is held at warning, and SourceWarnings words it as a note that
// does not degrade the status.
//
// Without this, a provider read three ways looked broken when one of the
// three went quiet: a claude.ai browser session that expired weeks ago put
// the whole status at [critical] while Claude Code's status line went on
// reading the same 5-hour and 7-day windows every few seconds.
//
// Only plan sources cover each other. A transcript reader producing turns
// says nothing about the plan's windows, so it never covers a plan source,
// and a source that reports on every provider covers none of them in
// particular. Idempotent, so a surface may apply it to reports a daemon
// already annotated.
func AnnotateCoverage(reports []SourceReport) []SourceReport {
	producing := map[string][]string{}
	for _, r := range reports {
		if r.State != freshness.StateHealthy {
			continue
		}
		if provider, ok := planProvider(r.Tag); ok {
			producing[provider] = append(producing[provider], r.Tag)
		}
	}
	for i, r := range reports {
		if r.Healthy() {
			continue
		}
		provider, ok := planProvider(r.Tag)
		if !ok {
			continue
		}
		var by []string
		for _, tag := range producing[provider] {
			if tag != r.Tag {
				by = append(by, tag)
			}
		}
		if len(by) == 0 {
			continue
		}
		slices.Sort(by)
		reports[i].CoveredBy = by
		reports[i].Severity = freshness.SeverityWarning
	}
	return reports
}

// planProvider is the provider whose plan windows tag reads; false for a
// source that reads no plan windows, reports on every provider, or is not
// in the registry.
func planProvider(tag string) (string, bool) {
	s, ok := providers.ForSource(tag)
	if !ok || s.AnyProvider || !s.PlanSource() {
		return "", false
	}
	return string(s.Provider), true
}

// sourceConnect is how tag is connected again, with its provider's
// display name; false when the registry names no command for it.
func sourceConnect(tag string) (providers.Action, string, bool) {
	s, ok := providers.ForSource(tag)
	if !ok {
		return providers.Action{}, "", false
	}
	d, ok := providers.Lookup(string(s.Provider))
	if !ok {
		return providers.Action{}, "", false
	}
	a, ok := d.ConnectFor(tag)
	return a, d.DisplayName, ok
}
