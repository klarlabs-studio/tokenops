package state

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
	"go.klarlabs.de/tokenops/internal/contexts/spend/providers"
)

// SourceReport is one reader's ingestion health.
//
// Aliased rather than copied so freshness stays the single definition,
// while adapters name the capability's type and do not reach past it
// (ADR 0010).
type SourceReport = freshness.Report

// SourceHealth is the answer to "which of my sources is still working":
// every configured source, healthy ones included, and how many need
// attention.
type SourceHealth struct {
	// Sources is every configured source, healthy ones included. A
	// caller that wants only the problems can filter; a caller that
	// wants to show an operator what is being watched could not
	// previously do so at all.
	Sources []SourceReport `json:"sources"`
	// Unhealthy is how many need attention, so a caller can decide
	// whether to render anything without walking the list.
	Unhealthy int `json:"unhealthy"`
}

// SourceHealthOf counts the unhealthy reports. A nil list becomes an
// empty one, so a caller iterating Sources need not special-case the
// difference between null and [].
func SourceHealthOf(reports []SourceReport) SourceHealth {
	out := SourceHealth{Sources: reports}
	for _, r := range reports {
		if !r.Healthy() {
			out.Unhealthy++
		}
	}
	if out.Sources == nil {
		out.Sources = []SourceReport{}
	}
	return out
}

// UnansweredSourceNextAction is the remedy for a reader that fails
// without an identified refusal; an older daemon does not say which it was.
const UnansweredSourceNextAction = "run 'tokenops vendor-usage status' to see what a failing source last answered"

// FailingSourceNextAction is the remedy for a reader that is refused: the
// vendor turned its sign-in or key away, which no restart fixes.
const FailingSourceNextAction = "run 'tokenops vendor-usage status' to see which sign-in or key a source is refused with, then reconnect that provider with 'tokenops vendor-usage setup'"

// Warnings are the source warnings, split by remedy.
type Warnings struct {
	// Stale is the quiet sources: data was there to read, or nothing
	// could confirm otherwise, and nothing was read. Their remedy is the
	// ingestion daemon.
	Stale []string
	// Unread is the quiet sources whose remedy is their own sign-in, not
	// the daemon: the daemon is ingesting other sources right now, so a
	// restart would not bring them back.
	Unread []string
	// Failing is the failing and stopped readers.
	Failing []string
	// Refused reports that one of the Failing readers was refused, so
	// signing in again is among the remedies.
	Refused bool
	// Covered is the plan sources that went quiet or are refused while
	// another source still reads the same plan. They are notes, not
	// faults: nothing the operator relies on is missing.
	Covered []string
	// Actions are the source-specific next actions for Unread and
	// Covered, one per command, in source order.
	Actions []string
}

// SourceWarnings words each source that needs attention by what is wrong
// with it. Healthy and idle sources say nothing: a vendor the operator is
// not using, or has not connected, is no fault.
//
// A quiet source is told to restart the daemon only when nothing shows the
// daemon is ingesting. While other sources produce, the daemon is plainly
// running, and the generic restart advice sent an operator to restart a
// healthy daemon over a browser session that had expired.
func SourceWarnings(reports []SourceReport) Warnings {
	reports = AnnotateCoverage(reports)
	ingesting := false
	for _, r := range reports {
		ingesting = ingesting || r.State == freshness.StateHealthy
	}
	var out Warnings
	addAction := func(a string) {
		if a != "" && !slices.Contains(out.Actions, a) {
			out.Actions = append(out.Actions, a)
		}
	}
	for _, r := range reports {
		switch {
		case r.Healthy():
		case len(r.CoveredBy) > 0:
			note, action := coveredNote(r, reports)
			out.Covered = append(out.Covered, note)
			addAction(action)
		case r.ReaderStopped:
			out.Failing = append(out.Failing, fmt.Sprintf(
				"ingestion failing [%s]: %s's reader stopped (%s) — it does not come back on its own; %s",
				r.Severity, r.Tag, r.LastError, config.DaemonRunRemedy))
		case r.State == freshness.StateFailing:
			out.Refused = out.Refused || r.Failure == freshness.FailureRefused
			out.Failing = append(out.Failing, fmt.Sprintf(
				"ingestion failing [%s]: %s %s — %s%s",
				r.Severity, r.Tag, failureWords(r), failureRemedy(r.Failure), uncoveredNote(r, reports)))
		default:
			if ingesting {
				if warning, action, ok := unreadWarning(r); ok {
					out.Unread = append(out.Unread, warning)
					addAction(action)
					continue
				}
			}
			out.Stale = append(out.Stale, config.StaleSource{
				Name:        r.Name,
				SourceTag:   r.Tag,
				WindowHours: int(r.Window / time.Hour),
				SilentFor:   r.SilentFor,
				// Never seen is a claim the assessment makes only when
				// the store answered; without it, the last event is
				// unknown, not absent.
				LastSeenUnknown: !r.NeverSeen && r.LastEventAt.IsZero(),
				OriginUnknown:   r.OriginUnknown,
			}.Warning())
		}
	}
	return out
}

// failureWords says how a failing reader failed: only an identified
// refusal is called one.
func failureWords(r SourceReport) string {
	switch r.Failure {
	case freshness.FailureRefused:
		return fmt.Sprintf("is being refused (%s)", r.LastError)
	case freshness.FailureTimeout:
		return fmt.Sprintf("is not answering in time (%s)", r.LastError)
	default:
		return fmt.Sprintf("is failing (%s)", r.LastError)
	}
}

// failureRemedy is what to do about a failing reader.
func failureRemedy(f freshness.Failure) string {
	switch f {
	case freshness.FailureRefused:
		return "run 'tokenops vendor-usage status' to see its sign-in or key"
	case freshness.FailureTimeout:
		return "TokenOps tries again by itself; if this goes on, run 'tokenops vendor-usage status'"
	default:
		return "run 'tokenops vendor-usage status' to see what it last answered"
	}
}

// uncoveredNote says that no other source reads a failing plan source's
// windows now, and how old the last reading of them is.
func uncoveredNote(r SourceReport, reports []SourceReport) string {
	provider, ok := planProvider(r.Tag)
	if !ok {
		return ""
	}
	name := provider
	if _, display, _ := sourceConnect(r.Tag); display != "" {
		name = display
	}
	var newest SourceReport
	unknown, uncounted := false, false
	for _, other := range reports {
		p, ok := planProvider(other.Tag)
		if !ok || p != provider {
			continue
		}
		if other.LastEventAt.After(newest.LastEventAt) {
			newest = other
		}
		// Neither a time nor "never": the store did not say.
		unknown = unknown || (other.LastEventAt.IsZero() && !other.NeverSeen)
		uncounted = uncounted || (other.Tag != r.Tag && other.EventsUnknown)
	}
	if uncounted {
		return fmt.Sprintf("; whether anything else reads %s's plan windows now is not known", name)
	}
	if newest.LastEventAt.IsZero() && unknown {
		return fmt.Sprintf("; there is no current reading of %s's plan windows, and when they were last read is not known", name)
	}
	if newest.LastEventAt.IsZero() {
		return fmt.Sprintf("; there is no current reading of %s's plan windows, and no earlier one is on record", name)
	}
	return fmt.Sprintf("; there is no current reading of %s's plan windows (the last one, from %s, was %s ago)",
		name, newest.Tag, ageWords(newest.SilentFor))
}

// coveringWords names the sources still reading a plan, each with the age
// of its last observation.
func coveringWords(tags []string, reports []SourceReport) string {
	words := make([]string, 0, len(tags))
	for _, tag := range tags {
		word := tag
		for _, r := range reports {
			if r.Tag == tag && !r.LastEventAt.IsZero() {
				word = fmt.Sprintf("%s (last observed %s ago)", tag, ageWords(r.SilentFor))
			}
		}
		words = append(words, word)
	}
	return strings.Join(words, ", ")
}

// ageWords is an age in its largest useful unit.
func ageWords(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%d days", int(d.Hours()/24))
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return "under 1m"
	}
}

// quietWords says how long r has been quiet, in the units an operator
// would use.
func quietWords(r SourceReport) string {
	switch {
	case r.SilentFor >= 48*time.Hour:
		return fmt.Sprintf("has produced no events for %d days", int(r.SilentFor.Hours()/24))
	case r.SilentFor > 0:
		return fmt.Sprintf("has produced no events for %dh", int(r.SilentFor.Hours()))
	case r.NeverSeen:
		return "has never produced an event"
	default:
		return fmt.Sprintf("has produced no events in the last %dh", int(r.Window/time.Hour))
	}
}

// coveredNote words a plan source another source still covers: what is
// wrong, that the plan reading is unaffected, and the one thing that
// restores it as a backup, or switches it off.
func coveredNote(r SourceReport, reports []SourceReport) (note, action string) {
	what := quietWords(r)
	if r.State == freshness.StateFailing && r.LastError != "" {
		what = failureWords(r)
	}
	a, provider, ok := sourceConnect(r.Tag)
	if provider == "" {
		provider = "this provider"
	}
	note = fmt.Sprintf(
		"backup plan source quiet [%s]: %s %s, but %s's plan windows are still read from %s — headroom and pace are unaffected; only the second reading is missing",
		r.Severity, r.Tag, what, provider, coveringWords(r.CoveredBy, reports))
	signInHelps := r.State != freshness.StateFailing || r.Failure == freshness.FailureRefused
	if ok && a.Command != "" && !a.Grant && signInHelps {
		action = fmt.Sprintf("optional: to restore %s as a backup, run '%s'%s; if you do not want it, set its enabled: false under vendor_usage in the config", r.Tag, a.Command, needsWords(a))
		note += "; to restore it run '" + a.Command + "'"
	}
	return note, action
}

// unreadWarning words a quiet source that has its own way to connect,
// while the daemon is ingesting other sources: a restart will not help, its
// sign-in will. False when the registry names no command for it, which
// leaves the daemon remedy.
func unreadWarning(r SourceReport) (warning, action string, ok bool) {
	a, provider, ok := sourceConnect(r.Tag)
	if !ok || a.Command == "" || a.Grant {
		return "", "", false
	}
	impact := "its readings are missing"
	if p, plan := planProvider(r.Tag); plan && p != "" {
		impact = fmt.Sprintf("%s's plan windows have no current reading from it", provider)
	}
	warning = fmt.Sprintf(
		"ingestion stale [%s]: %s %s while the daemon is ingesting other sources, so restarting the daemon will not bring it back — %s; reconnect it with '%s'",
		r.Severity, r.Tag, quietWords(r), impact, a.Command)
	action = fmt.Sprintf("run '%s' to reconnect %s%s", a.Command, r.Tag, needsWords(a))
	return warning, action, true
}

// needsWords is what a connect command needs, as a parenthetical.
func needsWords(a providers.Action) string {
	if a.Needs == "" {
		return ""
	}
	return " (needs " + a.Needs + ")"
}
