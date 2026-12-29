// Package findings ranks what the coach and the session readers have
// observed into a short list a person can act on: a quota window that
// runs out before it resets, files the agent keeps re-reading, sessions
// past their budget, the single change that would most improve how
// sessions go, sources that cannot be read, and what the coach would say
// while it only observes. The CLI's glance, the menu bar and the daemon
// API all show this list (ADR 0010).
//
// Findings are derived: counts, shares, durations and money. No prompt,
// file content or transcript text reaches them.
package findings

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/anomalies"
	"go.klarlabs.de/tokenops/internal/capability/avoidable"
	"go.klarlabs.de/tokenops/internal/capability/boundaries"
	"go.klarlabs.de/tokenops/internal/capability/coach"
	"go.klarlabs.de/tokenops/internal/capability/headroom"
	"go.klarlabs.de/tokenops/internal/capability/prefixlint"
	"go.klarlabs.de/tokenops/internal/capability/savings"
	"go.klarlabs.de/tokenops/internal/capability/sessions"
	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
	"go.klarlabs.de/tokenops/internal/contexts/spend/plans"
	"go.klarlabs.de/tokenops/internal/infra/coachhook"
	"go.klarlabs.de/tokenops/internal/infra/readguard"
)

// Levels, most urgent first.
const (
	LevelWarn   = "warn"
	LevelNotice = "notice"
	LevelInfo   = "info"
)

// Kinds name where a finding comes from.
const (
	KindQuota    = "quota"
	KindData     = "data"
	KindSessions = "sessions"
	KindWaste    = "waste"
	KindBudget   = "budget"
	KindCoach    = "coach"
	KindPlan     = "plan"
	// KindSpend is a day whose spend or usage is unusual.
	KindSpend = "spend"
	// KindFriction is a mistake agents repeat across sessions (ADR 0023).
	KindFriction = "friction"
)

// Finding is one observation: what was seen, the figures behind it, and
// what to do about it, when there is something to do.
type Finding struct {
	// ID names a finding that can be answered like a tip (`tokenops
	// coach tip ack|expected|snooze --id`); absent otherwise.
	ID string `json:"id,omitempty"`
	// Key names the finding across readings: its kind and its subject
	// ("quota:openai:week", "boundary:headroom-pause"), never a figure
	// that changes. A dismissal and an action name the finding by it.
	Key   string `json:"key"`
	Kind  string `json:"kind"`
	Level string `json:"level"`
	// Provider and Window name the plan and the window a quota finding
	// concerns, as the glance names them ("openai", "week"), so a
	// surface can show it beside that window. A finding about a whole
	// plan names no window; other kinds name neither.
	Provider string `json:"provider,omitempty"`
	Window   string `json:"window,omitempty"`
	Title    string `json:"title"`
	Evidence string `json:"evidence,omitempty"`
	// Action is what to do, in words and CLI commands, for the CLI and
	// the MCP tools.
	Action string `json:"action,omitempty"`
	// Actions are the operations a surface can run on the finding
	// itself (POST /api/findings/act), each from a closed allowlist.
	Actions []FindingAction `json:"actions,omitempty"`
	// Friction is a friction finding in a form a program can take up, such
	// as Roady's intake; absent for other kinds.
	Friction *Friction `json:"friction,omitempty"`
	// rule is the boundary a promote acts on.
	rule string
}

// Report is the ranked list.
type Report struct {
	Findings []Finding `json:"findings"`
	// SessionsReadAt is when the session analysis last ran; it runs in
	// the daemon's background, so it can lag the rest by hours. Absent
	// when it has not run yet.
	SessionsReadAt *time.Time `json:"sessions_read_at,omitempty"`
	// Hidden counts the findings the operator dismissed that are still
	// hidden (POST /api/findings/dismiss); they are left out of Findings.
	Hidden int `json:"hidden,omitempty"`
}

// Inputs are the readings findings are drawn from; any may be missing.
type Inputs struct {
	Glance    *headroom.Glance
	Coach     *coach.Report
	CoachHook *coachhook.Stats
	ReadGuard *readguard.Stats
	Sessions  *SessionsSnapshot
	// Anomalies are the unusual days still open.
	Anomalies []anomalies.Anomaly
	// Unpriced are the models in use that have no list price.
	Unpriced []string
	// Waste is the daemon's last weekly waste report.
	Waste *avoidable.Snapshot
	// Pause is the headroom pause: whether one is set and what it did,
	// or in shadow would have done, this week.
	Pause *boundaries.PauseSummary
	// Loop is the loop breaker: whether one is set and what it did, or in
	// shadow would have done, this week.
	Loop *boundaries.PauseSummary
	// Presence is the presence check on approvals (ADR 0015), in shadow.
	Presence *boundaries.PresenceStatus
	// Extras are the extra allowances in force: boundaries the operator
	// lifted for a while.
	Extras []boundaries.ExtraView
	// Context is the volatile-prefix lint of the user's always-loaded
	// context files and hooks.
	Context *prefixlint.Report
	// Friction counts the mistakes agents repeated in the last two weeks.
	// Gather leaves it out: the counts name repositories and stay on this
	// machine, so only a local surface adds them (friction.With).
	Friction *friction.Report
	// FrictionStates are what the operator answered to friction findings,
	// by key.
	FrictionStates map[string]FrictionState
	// BareHooks counts the hooks that run no guard.
	BareHooks int
}

// Compute ranks every finding in, most urgent first.
func Compute(in Inputs) Report {
	var out []Finding
	out = append(out, bareHookFindings(in.BareHooks)...)
	if in.Glance != nil {
		out = append(out, quota(in.Glance.Headroom.Reports)...)
		out = append(out, planAdvice(in.Glance.PlanAdvice)...)
		out = append(out, earlyResetFindings(in.Glance.EarlyResets)...)
	}
	if in.Sessions != nil {
		out = append(out, sessionFindings(in.Sessions.DX.Warnings, in.Sessions.DX.Recommendation)...)
	}
	out = append(out, effortFindings(in.Sessions, in.Coach)...)
	out = append(out, anomalyFindings(in.Anomalies)...)
	out = append(out, unpricedFindings(in.Unpriced)...)
	out = append(out, waste(in.ReadGuard, in.Coach)...)
	out = append(out, wasteWeek(in.Waste, time.Now())...)
	out = append(out, budget(in.CoachHook)...)
	out = append(out, coaching(in.Coach, in.CoachHook)...)
	out = append(out, headroomPause(in.Pause, in.Glance)...)
	out = append(out, loopBreaker(in.Loop)...)
	out = append(out, presenceFindings(in.Presence)...)
	out = append(out, extraFindings(in.Extras)...)
	out = append(out, volatileContext(in.Context)...)
	out = append(out, frictionFindings(in.Friction, in.FrictionStates, friction.Class.Promoted)...)
	uniqueKeys(out)
	sort.SliceStable(out, func(i, j int) bool { return urgency[out[i].Level] < urgency[out[j].Level] })
	r := Report{Findings: out}
	if r.Findings == nil {
		r.Findings = []Finding{}
	}
	if in.Sessions != nil && !in.Sessions.ComputedAt.IsZero() {
		at := in.Sessions.ComputedAt
		r.SessionsReadAt = &at
	}
	return r
}

// vendorNames names each provider as its users do.
var vendorNames = map[string]string{"anthropic": "Claude", "openai": "Codex", "gemini": "Gemini", "github": "Copilot", "cursor": "Cursor"}

func vendor(r plans.HeadroomReport) string {
	return providerVendor(r.Provider, r.Display)
}

// providerVendor is the name users know a provider by, or the display name
// when the provider is not one of them.
func providerVendor(provider, display string) string {
	if v, ok := vendorNames[provider]; ok {
		return v
	}
	return display
}

// earlyResetFindings says a window reset before the time its vendor gave,
// for the day after it did. Nothing the operator did explains the drop in
// use, so the finding names the window's before and after, and how early.
// A reset credit the operator redeemed is their own doing, and not told.
func earlyResetFindings(rs []plans.EarlyReset) []Finding {
	out := make([]Finding, 0, len(rs))
	for _, r := range rs {
		if r.Redeemed {
			continue
		}
		out = append(out, Finding{
			Key:   key(KindPlan, r.Provider, "early-reset", r.Name),
			Kind:  KindPlan,
			Level: LevelInfo,
			Title: fmt.Sprintf("%s's %s reset %s early", providerVendor(r.Provider, r.Provider), windowWords(r.Name), human(r.Earliness())),
			Evidence: fmt.Sprintf("At %s it was %.0f%% used, due to reset at %s. At %s it showed %.0f%% used and a new reset at %s. "+
				"The reset came between those two readings, so it was at least this early.",
				clock(r.PrevObservedAt), r.PrevUsedPct, clock(r.PrevResetsAt),
				clock(r.ObservedAt), r.UsedPct, clock(r.ResetsAt)),
			Action: "Nothing to do: the window is open again. TokenOps keeps this in the glance for a day.",
		})
	}
	return out
}

// clock is a time as the operator's clock reads it: "Oct 25 10:00".
func clock(t time.Time) string { return t.Local().Format("Jan 2 15:04") }

// staleReading is a plan whose every window comes from a source that has
// stopped: the plan's share is unknown, and says how to get it back.
func staleReading(r plans.HeadroomReport) (Finding, bool) {
	if len(r.Windows) == 0 {
		return Finding{}, false
	}
	var newest time.Time
	for _, w := range r.Windows {
		if !w.Stale {
			return Finding{}, false
		}
		if w.ObservedAt.After(newest) {
			newest = w.ObservedAt
		}
	}
	f := Finding{
		Key:      key(KindQuota, r.Provider, "stale"),
		Kind:     KindQuota,
		Provider: r.Provider,
		Level:    LevelWarn,
		Title:    fmt.Sprintf("%s's plan reading is %s old", vendor(r), age(time.Since(newest))),
		Evidence: "Its windows are from the last reading before the source stopped, so how much is left is unknown",
		Action:   "Check `tokenops status` for the source that stopped.",
	}
	if r.Provider == "anthropic" {
		f.Evidence = "The claude.ai meter has stopped reading, usually because the claude.ai session expired"
		f.Action = "Run `tokenops vendor-usage setup claude-subscription` to connect it again. If you connected it from your browser, signing in to claude.ai there is enough."
	}
	return f, true
}

// age words how old a reading is: "20h", "3d", "40m".
func age(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dm", max(1, int(d/time.Minute)))
}

// windowWords names a window for a sentence: "weekly window".
func windowWords(name string) string {
	if model, ok := strings.CutPrefix(name, "week ("); ok {
		return strings.TrimSuffix(model, ")") + " weekly window"
	}
	switch name {
	case "5h":
		return "session window"
	case "week":
		return "weekly window"
	case "day":
		return "daily window"
	case plans.OtherLimit, plans.CloudCredits:
		return name
	}
	return name + " window"
}

// quota warns about every window that runs out before it resets, and
// names a plan with room to take the work meanwhile.
func quota(reports []plans.HeadroomReport) []Finding { return quotaAt(reports, time.Now()) }

// quotaAt is quota at now, which banked allowances' expiry is read
// against.
func quotaAt(reports []plans.HeadroomReport, now time.Time) []Finding {
	var out []Finding
	for _, r := range reports {
		if f, ok := staleReading(r); ok {
			out = append(out, f)
		}
		expiring := r.Allowances.ExpiringWithin(now, lapseWithin)
		folded := len(expiring) == 0
		for _, w := range r.Windows {
			if !w.Current(now) {
				// Its share is not known to be current: its source has
				// stopped, or the window has reset since. Warning on it
				// would be advice about a window that is not this one.
				continue
			}
			p := w.Pace
			var f Finding
			switch {
			case p == nil:
				continue
			case p.Status == plans.PaceUsedUp:
				f = Finding{
					Key:      key(KindQuota, r.Provider, w.Name),
					Kind:     KindQuota,
					Level:    LevelWarn,
					Title:    fmt.Sprintf("%s's %s is used up until it resets in %s", vendor(r), windowWords(w.Name), human(resetsIn(w))),
					Evidence: fmt.Sprintf("Nothing left; it ran %.0f points ahead of an even pace", p.DeltaPct),
				}
			case lapsing(w):
				f := Finding{
					Key:      key(KindQuota, r.Provider, w.Name, "lapse"),
					Kind:     KindQuota,
					Level:    LevelInfo,
					Provider: r.Provider, Window: w.Name,
					Title: fmt.Sprintf("%s's %s resets in %s with %.0f%% unused", vendor(r), windowWords(w.Name), human(resetsIn(w)),
						math.Max(0, 100-w.UsedPct)),
					Evidence: "Unused headroom does not carry over to the next week",
					Action:   "Bring forward the work you were keeping for later: a refactor, a test backfill, a review.",
				}
				if !folded {
					// One finding says both: the week's headroom and the
					// banked allowance lapse together.
					f.Title += ", and " + expiringPhrase(expiring, now)
					f.Evidence += "; " + allowanceEvidence(expiring)
					folded = true
				}
				out = append(out, f)
				continue
			case !p.LastsToReset && p.RunsOutIn > 0:
				f = Finding{
					Key:   key(KindQuota, r.Provider, w.Name),
					Kind:  KindQuota,
					Level: LevelWarn,
					Title: fmt.Sprintf("%s's %s runs out in %s %s", vendor(r), windowWords(w.Name), human(p.RunsOutIn), plans.RateWords(p.Basis)),
					Evidence: fmt.Sprintf("%.0f%% left, %+.0f points against an even spread; it resets in %s",
						math.Max(0, 100-w.UsedPct), p.DeltaPct, human(resetsIn(w))),
				}
			default:
				continue
			}
			f.Provider, f.Window = r.Provider, w.Name
			if alt, pct, ok := roomiest(reports, r.Provider, now); ok {
				f.Action = fmt.Sprintf("Put the work that can move on %s (%.0f%% left) until it resets.", alt, math.Max(0, 100-pct))
			} else {
				f.Action = "Pace the remaining work, or keep the long tasks for after the reset."
			}
			out = append(out, f)
		}
		if !folded {
			out = append(out, allowanceLapse(r, expiring, now))
		}
	}
	return out
}

// allowanceLapse is the lapse finding for banked allowances about to
// expire while no window is lapsing. It carries the weekly window's key,
// so it is the same finding as a lapsing week, not a second alert.
func allowanceLapse(r plans.HeadroomReport, expiring []plans.Allowance, now time.Time) Finding {
	window := "allowance"
	var week *plans.VendorWindow
	for i, w := range r.Windows {
		if w.Duration >= 7*24*time.Hour && !strings.Contains(w.Name, "(") {
			window, week = w.Name, &r.Windows[i]
			break
		}
	}
	evidence := allowanceEvidence(expiring)
	action := "Redeem it in " + vendor(r) + " before it expires."
	if week != nil && week.Current(now) {
		evidence += fmt.Sprintf("; the %s is %.0f%% used", windowWords(week.Name), week.UsedPct)
		if in := resetsIn(*week); in > 0 {
			evidence += " and resets in " + human(in)
		}
		action = fmt.Sprintf("Redeem it in %s before it expires: now it would give back the %.0f%% of the %s used so far.",
			vendor(r), math.Min(100, week.UsedPct), windowWords(week.Name))
	}
	f := Finding{
		Key:      key(KindQuota, r.Provider, window, "lapse"),
		Kind:     KindQuota,
		Level:    LevelInfo,
		Provider: r.Provider,
		Title:    fmt.Sprintf("%s: %s", vendor(r), expiringPhrase(expiring, now)),
		Evidence: evidence,
		Action:   action,
	}
	if week != nil {
		f.Window = week.Name
	}
	return f
}

// expiringPhrase says what is about to lapse: "1 reset credit expires in
// 6h 0m unused", "2 reset credits expire within 6h 0m unused".
func expiringPhrase(expiring []plans.Allowance, now time.Time) string {
	noun := allowanceNoun(expiring[0].Kind)
	soonest := human(expiring[0].ExpiresAt.Sub(now))
	if len(expiring) == 1 {
		return fmt.Sprintf("1 %s expires in %s unused", noun, soonest)
	}
	last := human(expiring[len(expiring)-1].ExpiresAt.Sub(now))
	return fmt.Sprintf("%d %ss expire within %s unused, the first in %s", len(expiring), noun, last, soonest)
}

// allowanceEvidence says where the allowance comes from and what it is.
func allowanceEvidence(expiring []plans.Allowance) string {
	a := expiring[0]
	what := "banked " + allowanceNoun(a.Kind)
	if a.Title != "" {
		what += " (" + a.Title + ")"
	}
	if !a.GrantedAt.IsZero() {
		what += " granted " + clock(a.GrantedAt)
	}
	what += ", expiring " + clock(a.ExpiresAt)
	if a.Source != "" {
		what += ", as " + a.Source + " reported it at " + clock(a.ObservedAt)
	}
	return what + "; an allowance not used by its expiry is lost"
}

// allowanceNoun names an allowance kind in words.
func allowanceNoun(kind string) string {
	if kind == plans.AllowanceResetCredit {
		return "reset credit"
	}
	return kind
}

// Headroom about to lapse: a weekly window this close to its reset with
// at least plans.LapseMinLeftPct of it left.
const lapseWithin = 24 * time.Hour

// lapsing reports whether w is a weekly window about to reset with much
// of it unused.
func lapsing(w plans.VendorWindow) bool {
	if w.Duration < 7*24*time.Hour || w.Pace == nil || !w.Pace.LastsToReset {
		return false
	}
	in := resetsIn(w)
	return in > 0 && in <= lapseWithin && 100-w.UsedPct >= plans.LapseMinLeftPct
}

func resetsIn(w plans.VendorWindow) time.Duration {
	d, _ := time.ParseDuration(w.ResetsIn)
	return d
}

// roomiest is the other plan with the most room, when it has plenty. Room
// is what its busiest running window leaves. A window that has reset since
// its reading is passed over: it began empty, and the share it held is the
// last window's. A plan with no running window has nothing to go by.
func roomiest(reports []plans.HeadroomReport, except string, now time.Time) (string, float64, bool) {
	best, bestPct := "", math.Inf(1)
	for _, r := range reports {
		if r.Provider == except || len(r.Windows) == 0 {
			continue
		}
		busiest, running := 0.0, false
		for _, w := range r.Windows {
			if w.Over(now) {
				continue
			}
			busiest, running = math.Max(busiest, w.UsedPct), true
		}
		if running && busiest < bestPct {
			best, bestPct = vendor(r), busiest
		}
	}
	return best, bestPct, best != "" && bestPct < 60
}

// sessionFindings turns the session analysis into findings: a source it
// could not read, and the single change it recommends.
func sessionFindings(warnings []string, rec *sessions.Recommendation) []Finding {
	var out []Finding
	for _, w := range warnings {
		out = append(out, unreadable(w))
	}
	if rec != nil {
		out = append(out, Finding{Key: key(KindSessions, "recommendation"), Kind: KindSessions, Level: LevelNotice,
			Title: rec.Title, Evidence: rec.Evidence, Action: sentence(rec.Action)})
	}
	return out
}

// unreadable words a reader's warning; the reader's own message is the
// evidence, since it names what failed.
func unreadable(warning string) Finding {
	f := Finding{Key: key(KindData, "sessions", shortHash(warning)), Kind: KindData, Level: LevelWarn, Title: "Some sessions cannot be read", Evidence: warning}
	if strings.Contains(warning, "opencode") {
		f.Key = key(KindData, "opencode")
		f.Title = "opencode sessions cannot be read"
		if strings.Contains(warning, "schema") {
			f.Evidence = "opencode's database is in a newer format than this version reads, so its sessions are missing from every figure"
		}
	}
	return f
}

// waste reports re-reads of unchanged files: refused ones as a result,
// observed ones as a change to make.
func waste(s *readguard.Stats, c *coach.Report) []Finding {
	if s == nil {
		return nil
	}
	var out []Finding
	if s.WouldBlock > 0 && (c == nil || c.Effective(config.PowerWaste) != config.AutonomyAutonomous) {
		out = append(out, Finding{
			Key:      key(KindWaste, "rereads"),
			Kind:     KindWaste,
			Level:    LevelNotice,
			Title:    fmt.Sprintf("Agents re-read %d unchanged %s in full in the last %d days", s.WouldBlock, plural(s.WouldBlock, "file"), WindowDays),
			Evidence: fmt.Sprintf("about %s tokens of context spent on files already read, across %d %s", tokens(s.ReclaimableTok), s.DistinctSessions, plural(s.DistinctSessions, "session")),
			Action:   "`tokenops coach set waste autonomous` lets the read guard refuse them.",
		})
	}
	if s.Blocked > 0 {
		out = append(out, Finding{
			Key:      key(KindWaste, "refused"),
			Kind:     KindWaste,
			Level:    LevelInfo,
			Title:    fmt.Sprintf("The read guard refused %d %s in the last %d days", s.Blocked, plural(s.Blocked, "re-read"), WindowDays),
			Evidence: fmt.Sprintf("about %s tokens kept out of context", tokens(s.ReclaimedTok)),
		})
	}
	return out
}

// budget reports sessions that ran past their budget.
func budget(s *coachhook.Stats) []Finding {
	if s == nil {
		return nil
	}
	over := s.AlertsByTier["100%"]
	if over == 0 {
		return nil
	}
	their := "their"
	if s.DistinctSessions == 1 {
		their = "its"
	}
	return []Finding{{
		Key:      key(KindBudget, "over"),
		Kind:     KindBudget,
		Level:    LevelNotice,
		Title:    fmt.Sprintf("%d of %d %s ran past %s budget in the last %d days", over, s.DistinctSessions, plural(s.DistinctSessions, "session"), their, WindowDays),
		Evidence: fmt.Sprintf("the largest came to about %s at API prices", money(s.MaxCumulativeUSD)),
		Action:   "`tokenops coach stats` shows how far past each one went.",
	}}
}

// coaching reports a coach that only observes, and kinds of advice it
// stopped giving because they kept being ignored.
func coaching(c *coach.Report, s *coachhook.Stats) []Finding {
	if c == nil {
		return nil
	}
	var out []Finding
	if c.Off() {
		f := Finding{Key: key(KindCoach, "observing"), Kind: KindCoach, Level: LevelInfo, Title: "The coach is observing and says nothing",
			Action: "`tokenops coach preset advise` lets it speak, once per kind of thing."}
		if s != nil {
			if tips := s.Alerts + total(s.QuotaNudges) + s.PromotionNudges + s.CompactTips; tips > 0 {
				f.Evidence = fmt.Sprintf("it would have given %d tips so far", tips)
			}
		}
		out = append(out, f)
	}
	if s != nil {
		if n := s.Suppressed[coachhook.SuppressedDailyBudget]; n > 0 {
			out = append(out, Finding{Key: key(KindCoach, "tips-waited"), Kind: KindCoach, Level: LevelInfo,
				Title:    fmt.Sprintf("%d tips waited on the status line instead of interrupting", n),
				Evidence: "the day's interruption budget (coaching.quiet.max_per_day) was spent",
				Action:   "`tokenops coach tip ack`, `expected` or `snooze` settles the newest one.",
				Actions:  tipActions(expectedNewestTip)})
		}
	}
	out = append(out, graduations(c.Graduation)...)
	for _, sum := range c.FollowThrough {
		if f, ok := snoozedMostly(sum); ok {
			out = append(out, f)
		}
		if sum.Retired != nil {
			out = append(out, Finding{
				Key:      key(KindCoach, "retired", sum.Kind),
				Kind:     KindCoach,
				Level:    LevelInfo,
				Title:    fmt.Sprintf("The coach retired %s", kindWords(sum.Kind)),
				Evidence: sum.Retired.Why(),
				Action:   fmt.Sprintf("`tokenops coach reinstate %s` brings it back.", sum.Kind),
			})
			continue
		}
		if !sum.Quiet {
			continue
		}
		out = append(out, Finding{
			Key:      key(KindCoach, "quiet", sum.Kind),
			Kind:     KindCoach,
			Level:    LevelInfo,
			Title:    fmt.Sprintf("The coach went quiet on %s", kindWords(sum.Kind)),
			Evidence: fmt.Sprintf("%d of %d followed", sum.Followed, sum.Resolved()),
		})
	}
	return out
}

// graduations are the capabilities whose evidence meets the published
// bar for their next stage. They are suggestions, said ambiently: the
// operator takes the step, or not.
func graduations(steps []savings.Step) []Finding {
	var out []Finding
	for _, s := range steps {
		title := savings.Headline(s)
		if title == "" {
			continue
		}
		action := s.Promote
		if strings.HasPrefix(action, "tokenops ") {
			action = "`" + action + "` takes the step; nothing changes until you do."
		}
		out = append(out, Finding{Key: key(KindCoach, "graduation", s.Power), Kind: KindCoach, Level: LevelInfo, Title: strings.ToUpper(title[:1]) + title[1:],
			Evidence: savings.Bar(s), Action: action})
	}
	return out
}

// snoozedMostly reports a kind of tip the operator snoozes more often
// than not: the coach's snooze rate, which says a tip fires when it is
// not wanted.
func snoozedMostly(s coach.FollowThroughSummary) (Finding, bool) {
	if s.Channel != "tip" || s.Snoozed < 3 || s.SnoozeRate() < 0.5 {
		return Finding{}, false
	}
	f := Finding{Key: key(KindCoach, "snoozed", s.Kind), Kind: KindCoach, Level: LevelNotice,
		Title:    fmt.Sprintf("You snooze most %s", kindWords(s.Kind)),
		Evidence: fmt.Sprintf("%d of them snoozed, %d%%", s.Snoozed, int(s.SnoozeRate()*100+0.5)),
		Action:   "If they come too early, answer `tokenops coach tip expected` instead: enough of those move the session budget up."}
	return f, true
}

func kindWords(kind string) string {
	switch {
	case kind == "compact_now":
		return "compact tips"
	case kind == "reread_churn":
		return "re-read tips"
	case kind == "search_loop", kind == "subagent_model", kind == "window_fit", kind == "model_fit":
		return strings.ReplaceAll(kind, "_", " ") + " tips"
	case strings.HasPrefix(kind, "quota_"):
		return "quota tips"
	case strings.HasPrefix(kind, "budget_"):
		return "session budget tips"
	case strings.HasPrefix(kind, anomalies.KindPrefix):
		return "unusual spend findings"
	}
	return strings.ReplaceAll(kind, "_", " ") + " advice"
}

func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

// sentence capitalises s and ends it with a full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

func human(d time.Duration) string {
	d = d.Round(time.Minute)
	days, hours, mins := int(d/(24*time.Hour)), int(d%(24*time.Hour)/time.Hour), int(d%time.Hour/time.Minute)
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}

func tokens(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.0fk", float64(n)/1e3)
	}
	return fmt.Sprintf("%d", n)
}

func money(usd float64) string {
	if usd < 100 {
		return fmt.Sprintf("$%.2f", usd)
	}
	digits := fmt.Sprintf("%.0f", usd)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return "$" + b.String()
}

// planAdvice says when a bound plan would have cost materially less over
// the last month with no more than a lockout. It is advice: TokenOps never
// switches a plan.
func planAdvice(advice []plans.Advice) []Finding {
	var out []Finding
	for _, a := range advice {
		if !a.WorthSaying() {
			continue
		}
		r := a.Recommendation
		out = append(out, Finding{
			Key:   key(KindPlan, a.Provider),
			Kind:  KindPlan,
			Level: LevelInfo,
			Title: fmt.Sprintf("%s would have cost $%.0f/mo less", r.Display, r.SavingsUSD),
			Evidence: fmt.Sprintf("%s Replayed over %.0f days with %s confidence: the tiers' allowances are the vendor's "+
				"multiples of an unverified baseline.", r.Summary, a.Days, a.Confidence),
			Action: "See `tokenops plan advise`. Switching is yours to do with the vendor; TokenOps never changes a plan.",
		})
	}
	return out
}

// plural is noun, with an s unless n is one.
func plural(n int, noun string) string {
	if n == 1 {
		return noun
	}
	return noun + "s"
}
