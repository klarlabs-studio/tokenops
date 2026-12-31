package plans

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/spend/providers"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// HeadroomReport summarises a single plan's monthly consumption. It is
// the canonical wire shape for the `tokenops plan` CLI surface and the
// `tokenops_glance (view=headroom)` MCP tool.
type HeadroomReport struct {
	PlanName       string  `json:"plan_name"`
	Display        string  `json:"display"`
	Provider       string  `json:"provider"`
	QuotaTokens    int64   `json:"quota_tokens"`
	ConsumedTokens int64   `json:"consumed_tokens"`
	ConsumedPct    float64 `json:"consumed_pct"`
	HeadroomDays   float64 `json:"headroom_days"`
	OverageRisk    string  `json:"overage_risk"`

	// Window* fields describe the rolling rate-limit window for plans
	// that publish one. The vendor-reported duration wins when available;
	// configured catalog durations are only the fallback. Zero WindowCap
	// means the vendor does not publish a concrete cap.
	WindowDuration string `json:"window_duration,omitempty"`
	VendorPlanType string `json:"vendor_plan_type,omitempty"`
	// VendorPlan is the catalog plan VendorPlanType names, set only when
	// it differs from the configured plan: the vendor says you are on a
	// different plan than the one bound, so limits and prices are off.
	VendorPlan     string    `json:"vendor_plan,omitempty"`
	WindowCap      int64     `json:"window_cap,omitempty"`
	WindowUnit     string    `json:"window_unit,omitempty"`
	WindowConsumed int64     `json:"window_consumed,omitempty"`
	WindowPct      float64   `json:"window_pct,omitempty"`
	WindowResetsAt time.Time `json:"window_resets_at,omitempty"`
	WindowResetsIn string    `json:"window_resets_in,omitempty"`
	// WindowResetEstimated is true when the reset was worked out from the
	// first activity in the window rather than reported by the vendor.
	WindowResetEstimated bool `json:"window_reset_estimated,omitempty"`

	// Spend* fields replace the window block for spend-denominated plans
	// (usage-based Enterprise), where the limit is money the org set
	// rather than a rate-limit window the vendor publishes.
	SpendLimitUSD float64 `json:"spend_limit_usd,omitempty"`
	// SpendLimitUnknown is the vendor's limit not having been read: no
	// SpendLimitUSD then is not an account without a limit.
	SpendLimitUnknown bool    `json:"spend_limit_unknown,omitempty"`
	SpendUSD          float64 `json:"spend_usd,omitempty"`
	// SpendPct is SpendUSD's share of SpendLimitUSD. It is sent whenever
	// the limit is known, 0 included, or when it is not 0 (MarshalJSON);
	// left out, there is no limit to take a share of.
	SpendPct float64 `json:"spend_pct,omitempty" jsonschema:"description=Percent of spend_limit_usd spent. Present whenever spend_limit_usd > 0 (0 included); otherwise sent only when not 0."`
	// SpendIsPlan is a spend limit that is the plan's whole allowance: a
	// spend-denominated plan (usage-based Enterprise, pay as you go), where
	// usage within the limit is the plan's own. Unset, a spend limit is
	// extra usage bought on top of a plan's windows.
	SpendIsPlan bool `json:"spend_is_plan,omitempty"`
	// SpendResetsAt is when the limit's period starts over, and SpendPace
	// how the spend runs through it, as a window's: set for a limit that is
	// the plan's allowance over a calendar period, when the limit is known.
	SpendResetsAt *time.Time  `json:"spend_resets_at,omitempty"`
	SpendPace     *WindowPace `json:"spend_pace,omitempty"`
	// SpendSource says where the spend figures came from: "vendor" when
	// the vendor reported both spend and limit, "estimate" when spend was
	// recomputed from token counts against the configured limit.
	SpendSource string `json:"spend_source,omitempty"`
	// SpendScope says whose spend the vendor figures are: "account" for
	// the whole account (every member of an organisation together),
	// "user" for the operator's own. Empty when the vendor does not say.
	SpendScope string `json:"spend_scope,omitempty"`
	// SpendScopeLabel names an account-wide figure for display ("account
	// <id>, all members"), so it is not read as the operator's own spend.
	// Empty for the operator's own figures.
	SpendScopeLabel string `json:"spend_scope_label,omitempty"`
	// SpendTrailingDays is the trailing period a vendor's spend covers
	// when it reports the last N days (xAI's 30) rather than this calendar
	// month; 0 is the month.
	SpendTrailingDays int `json:"spend_trailing_days,omitempty"`
	// SpendScopeReason says, in one line, why an account-wide figure
	// stands in for the operator's own: their user was not found, the
	// lookup or their own read failed, or they have no cap.
	SpendScopeReason string `json:"spend_scope_reason,omitempty"`
	// LimitReached is the vendor saying requests are blocked by the spend
	// limit; BlockedUntil is when they may resume, when it says.
	LimitReached bool       `json:"limit_reached,omitempty"`
	BlockedUntil *time.Time `json:"blocked_until,omitempty"`
	// SpendStale is set when the vendor's figures (the spend when
	// SpendSource is "vendor", the prepaid balance otherwise) are from a
	// reader that has stopped: they are shown as last read, the Note says
	// how old they are, and neither the risk nor LimitReached is decided
	// from them. SpendReadAt is when they were read.
	SpendStale  bool       `json:"spend_stale,omitempty"`
	SpendReadAt *time.Time `json:"spend_read_at,omitempty"`

	// SignalQuality types the trust the operator can place in this
	// report. When the report is built from MCP-ping activity only,
	// Level is "low" and the Caveat tells the consumer to treat it as
	// an activity proxy, not a quota meter. See ClassifySignal.
	SignalQuality SignalQuality `json:"signal_quality"`

	// Windows is every usage window the vendor reported, busiest first,
	// as shares used: Claude's 5-hour, weekly and model-scoped weekly,
	// Codex's primary and secondary.
	Windows []VendorWindow `json:"windows,omitempty"`
	// Allowances is what the vendor reports banked on top of the windows
	// that expires on its own, such as Codex's reset credits; absent when
	// no reader reports any for the plan's provider.
	Allowances *Allowances `json:"allowances,omitempty"`
	// BalanceUSD is prepaid credit the vendor reports as left, when it
	// reports one (DeepSeek, Moonshot).
	BalanceUSD *float64 `json:"balance_usd,omitempty"`
	// Note explains the report when the math falls through to a
	// special case — quota not published, insufficient burn history,
	// already past the cap. Empty when the headline numbers are
	// authoritative.
	Note string `json:"note,omitempty"`

	// Unknown names the always-present numeric fields (by JSON name)
	// whose value is not a measurement: the vendor publishes no absolute
	// limit (Claude and Codex plans report shares of a window, not token
	// counts), there is too little history to project, or the figure does
	// not apply to this plan. Their zero then means "not known", never
	// "none left" or "none used". A numeric field not named here is a
	// measurement, and its zero is a real zero. The fields keep their
	// zero for compatibility.
	Unknown []string `json:"unknown,omitempty"`
	// ConsumedPctSource says what consumed_pct is: "vendor" for the
	// vendor's own reported share of its monthly quota, "estimate" for
	// TokenOps' token count against a published token cap; empty when
	// consumed_pct is unknown.
	ConsumedPctSource string `json:"consumed_pct_source,omitempty"`
	// WindowPctSource says what window_pct is: "vendor" for the vendor's
	// own reported share of the window, "estimate" for a message count
	// against the catalog's published cap; empty when there is no window
	// reading. With a source set window_pct is sent, 0 included
	// (MarshalJSON); without one it is left out.
	WindowPctSource string `json:"window_pct_source,omitempty"`
}

// Value sources for the *PctSource fields.
const (
	PctSourceVendor   = "vendor"
	PctSourceEstimate = "estimate"
)

// Risk levels used by HeadroomReport.OverageRisk. Closed set so
// dashboards can colour-map without consulting the catalog.
const (
	RiskLow     = "low"
	RiskMedium  = "medium"
	RiskHigh    = "high"
	RiskUnknown = "unknown"
)

// HeadroomInputs captures the live counters the engine feeds into the
// headroom calculator. KEEPS the math pure: tests pass arbitrary
// scenarios without needing a sqlite store.
type HeadroomInputs struct {
	// Provider is the provider the plan is bound to: a plan that belongs to
	// no provider (pay-as-you-go) says what reads it by this.
	Provider string
	// VendorWindows is every window in the vendor's latest reading.
	VendorWindows []VendorWindow
	// Allowances is what the vendor's newest reading says is banked.
	Allowances *Allowances

	// ConsumedTokens is the total tokens spent against the plan since
	// the start of the current billing month.
	ConsumedTokens int64
	// Last7DayTokens is the rolling sum used to project burn rate.
	// Zero means insufficient history; the report falls back to a
	// note rather than fabricating a horizon.
	Last7DayTokens int64
	// WindowMessages is the count of plan-included messages observed
	// within Plan.RateLimitWindow. Drives the window-based headroom
	// metrics; zero is a valid "no traffic yet" reading.
	WindowMessages int64
	// Signal is the observation triple ClassifySignal needs to assign
	// a trust level. Zero value is valid: defaults to the most
	// pessimistic reading (MCP-pings only, low quality).
	Signal SignalInputs
	// SpendLimitUSD is the org spend limit the operator configured, and
	// SpendUSD the spend measured against it. Only spend-denominated
	// plans read these.
	SpendLimitUSD float64
	SpendUSD      float64
	// SpendUnpriced counts the window's requests SpendUSD leaves out for
	// want of a price.
	SpendUnpriced int
	// SpendWindow is the period the operator's limit covers ("monthly",
	// "weekly", "daily"; empty is monthly), as SpendWindowStart reads it.
	SpendWindow string
	// VendorSpend, when set, is the vendor's own spend and limit. It
	// replaces both SpendUSD and SpendLimitUSD: what the vendor bills
	// outranks a recomputation from a public rate card (ADR 0003).
	VendorSpend *VendorSpend
	// RateFactor scales measured spend to a negotiated rate. Enterprise
	// contracts are frequently discounted off list while this tool costs
	// from the public rate card, so without it a console limit is compared
	// against an overstatement — and the error is invisible. Zero or one
	// means list price.
	RateFactor float64
	// WindowStartedAt is the first plan-covered activity inside the
	// rate-limit window (WindowConsumption.FirstActivityAt). Without a
	// vendor-reported reset, the window is estimated to reset one window
	// length after it.
	WindowStartedAt time.Time
	// Authoritative, when set, is the vendor's own reported rate-limit
	// window % (see AuthoritativeWindow). It drives the Window* block
	// directly instead of the WindowMessages count — the same upgrade
	// ComputeSessionBudget makes — so the window dimension reflects the
	// vendor meter rather than an event count.
	Authoritative *AuthoritativeWindow
	// MonthlyAuthoritative, when set, is the vendor's own reported MONTHLY
	// quota % (Copilot percent_remaining, Cursor used_pct). It drives the
	// monthly ConsumedPct + overage risk directly, which is the only useful
	// monthly signal for request-quota plans that publish no token cap.
	MonthlyAuthoritative *AuthoritativeWindow
	// UnmeteredSeat, when set, is a seat the vendor reports with no
	// personal allowance (a Copilot organisation seat): there is no share
	// to report, and the report says so rather than showing headroom.
	UnmeteredSeat *UnmeteredSeat
	// Now is the clock reference. Tests inject a fixed time; production
	// passes time.Now().UTC().
	Now time.Time
}

// ComputeHeadroom builds a HeadroomReport for the named plan from the
// supplied inputs. An unknown plan name returns an error so callers
// surface the typo instead of silently zeroing the dashboard.
func ComputeHeadroom(planName string, in HeadroomInputs) (HeadroomReport, error) {
	p, ok := Lookup(planName)
	if !ok {
		return HeadroomReport{}, fmt.Errorf("unknown plan %q", planName)
	}
	return computeHeadroomFor(p, in), nil
}

// computeHeadroomFor is the pure-Plan variant; ComputeHeadroom does the
// catalog lookup then delegates here. Split out so unit tests can drive
// arbitrary plan shapes (with / without token quotas) without polluting
// the public catalog.
func computeHeadroomFor(p Plan, in HeadroomInputs) HeadroomReport {
	if p.SpendDenominated {
		report := computeSpendHeadroom(p, in)
		report.Allowances = in.Allowances
		// The plan is money, read in the spend_* fields: the token and
		// window figures do not apply to it.
		report.Unknown = []string{"quota_tokens", "consumed_pct", "headroom_days"}
		return report
	}
	report := computeWindowHeadroom(p, in)
	report.Allowances = in.Allowances
	// The busiest window the vendor reports decides the risk: a weekly
	// limit can block while the 5-hour window is nearly empty. A window
	// that is not current is listed and decides nothing.
	if len(in.VendorWindows) > 0 {
		report.Windows = in.VendorWindows
		if w, ok := Busiest(in.VendorWindows, in.Now); ok {
			report.OverageRisk = worstRisk(report.OverageRisk, classifyWindowRisk(w.UsedPct))
		}
	}
	markHeadroomUnknowns(&report, p, in)
	return report
}

// markHeadroomUnknowns says which of a window plan's figures are
// measurements and where each share came from. It mirrors the paths
// computeWindowHeadroom takes, so a zero that only means "not published"
// or "no history yet" is never read as a reading.
func markHeadroomUnknowns(r *HeadroomReport, p Plan, in HeadroomInputs) {
	quota := p.InputTokensPerMonth+p.OutputTokensPerMonth > 0
	var unknown []string
	if !quota {
		unknown = append(unknown, "quota_tokens")
	}
	headroomKnown := false
	switch {
	case in.MonthlyAuthoritative != nil:
		r.ConsumedPctSource = PctSourceVendor
		headroomKnown = in.MonthlyAuthoritative.ResetsIn > 0
	case in.UnmeteredSeat != nil || !quota:
		unknown = append(unknown, "consumed_pct")
	default:
		r.ConsumedPctSource = PctSourceEstimate
		headroomKnown = in.Last7DayTokens > 0 || in.ConsumedTokens >= p.InputTokensPerMonth+p.OutputTokensPerMonth
	}
	if !headroomKnown || math.IsNaN(r.HeadroomDays) {
		unknown = append(unknown, "headroom_days")
	}
	// The source names where window_pct came from, not whether the vendor
	// listed any window: a list that has all reset, or holds only other
	// windows, gives window_pct no value.
	switch {
	case in.Authoritative != nil && p.RateLimitWindow > 0:
		r.WindowPctSource = PctSourceVendor
	case p.RateLimitWindow > 0 && p.MessagesPerWindow > 0:
		r.WindowPctSource = PctSourceEstimate
	}
	r.Unknown = unknown
}

func computeWindowHeadroom(p Plan, in HeadroomInputs) HeadroomReport {
	report := HeadroomReport{
		PlanName:       p.Name,
		Display:        p.Display,
		Provider:       p.Provider,
		QuotaTokens:    p.InputTokensPerMonth + p.OutputTokensPerMonth,
		ConsumedTokens: in.ConsumedTokens,
		OverageRisk:    RiskUnknown,
		SignalQuality:  ClassifySignal(in.Signal),
	}

	// Rolling-window headroom (Claude Max 5h, ChatGPT Plus 3h). This
	// runs alongside the monthly path so plans with both surfaces
	// (rare today) get both metrics; plans with only a window get a
	// useful report instead of "no monthly cap published".
	var monthlyRisk string
	windowRisk := RiskUnknown
	switch {
	case in.Authoritative != nil && p.RateLimitWindow > 0:
		// Vendor meter wins — same upgrade as ComputeSessionBudget. Works
		// even for plans with no message cap (the % + reset carry it).
		windowRisk = applyAuthoritativeWindow(&report, p, in)
	case p.RateLimitWindow > 0 && p.MessagesPerWindow > 0:
		report.WindowDuration = p.RateLimitWindow.String()
		report.WindowCap = p.MessagesPerWindow
		report.WindowUnit = p.WindowUnit
		report.WindowConsumed = in.WindowMessages
		report.WindowPct = math.Round(float64(in.WindowMessages)/float64(p.MessagesPerWindow)*10000) / 100
		setEstimatedReset(&report, in.WindowStartedAt, p.RateLimitWindow, in.Now)
		windowRisk = classifyWindowRisk(report.WindowPct)
	}

	// Vendor monthly meter wins the monthly dimension when present — the
	// only useful monthly signal for request-quota plans (Copilot, Cursor)
	// that publish no token cap.
	if in.MonthlyAuthoritative != nil {
		return finishAuthoritativeMonthly(report, in, windowRisk)
	}
	if in.UnmeteredSeat != nil {
		report.OverageRisk = windowRisk
		report.Note = unmeteredNote(in.UnmeteredSeat)
		return report
	}

	if report.QuotaTokens <= 0 {
		// No monthly token cap — defer entirely to the window signal.
		if windowRisk != RiskUnknown {
			report.OverageRisk = windowRisk
		} else {
			report.Note = "no monthly token cap published; rate-limit window applies"
		}
		return report
	}

	report.ConsumedPct = math.Round(float64(report.ConsumedTokens)/float64(report.QuotaTokens)*10000) / 100

	daysLeftInMonth := daysRemainingInMonth(in.Now)
	if in.Last7DayTokens <= 0 {
		report.Note = "insufficient burn history; need ≥7d of plan-included traffic"
		report.HeadroomDays = math.NaN()
		monthlyRisk = classifyRisk(report.ConsumedPct, math.NaN(), daysLeftInMonth)
		report.OverageRisk = worstRisk(monthlyRisk, windowRisk)
		return report
	}

	dailyBurn := float64(in.Last7DayTokens) / 7.0
	remaining := report.QuotaTokens - report.ConsumedTokens
	if remaining <= 0 {
		report.HeadroomDays = 0
		report.OverageRisk = RiskHigh
		report.Note = "monthly quota exhausted"
		return report
	}
	report.HeadroomDays = math.Round(float64(remaining)/dailyBurn*10) / 10
	monthlyRisk = classifyRisk(report.ConsumedPct, report.HeadroomDays, daysLeftInMonth)
	report.OverageRisk = worstRisk(monthlyRisk, windowRisk)
	return report
}

// finishAuthoritativeMonthly builds the monthly dimension from the vendor's
// reported quota % instead of token counts. ConsumedPct comes straight from
// the meter; HeadroomDays reflects the time until the quota resets (when the
// vendor reports it). Works with no token cap — the % + reset carry it.
func finishAuthoritativeMonthly(report HeadroomReport, in HeadroomInputs, windowRisk string) HeadroomReport {
	a := in.MonthlyAuthoritative
	pct := clampPct(a.UsedPct)
	report.ConsumedPct = math.Round(pct*100) / 100
	if a.ResetsIn > 0 {
		report.HeadroomDays = math.Round(a.ResetsIn.Hours()/24*10) / 10
	} else {
		report.HeadroomDays = math.NaN()
	}
	monthlyRisk := classifyWindowRisk(pct)
	if monthlyRisk == RiskUnknown {
		// A real 0%-used reading is genuinely low risk, not unknown.
		monthlyRisk = RiskLow
	}
	report.OverageRisk = worstRisk(monthlyRisk, windowRisk)
	report.Note = "monthly % is the vendor's reported quota meter (" + a.Source + ")"
	return report
}

// applyAuthoritativeWindow fills report's Window* fields from the vendor's
// reported quota % + reset (see AuthoritativeWindow) and returns the window
// risk. Unlike the message-count path it works for plans with no message cap
// — the % and reset are the whole signal — so capless plans (Claude Code
// Max/Pro) finally get an authoritative window reading.
func applyAuthoritativeWindow(report *HeadroomReport, p Plan, in HeadroomInputs) string {
	a := in.Authoritative
	pct := clampPct(a.UsedPct)
	report.WindowDuration = authoritativeDuration(a, p.RateLimitWindow).String()
	report.VendorPlanType = a.VendorPlanType
	if named, ok := ForVendorPlanType(p.Provider, a.VendorPlanType); ok && named != p.Name {
		report.VendorPlan = named
	}
	// The vendor reports a share, not messages: no count is derived from
	// the plan's published cap.
	report.WindowPct = math.Round(pct*100) / 100
	if a.ResetsIn > 0 {
		report.WindowResetsAt = in.Now.Add(a.ResetsIn).UTC()
		report.WindowResetsIn = a.ResetsIn.Round(time.Minute).String()
	} else {
		setEstimatedReset(report, in.WindowStartedAt, p.RateLimitWindow, in.Now)
	}
	return classifyWindowRisk(report.WindowPct)
}

func authoritativeDuration(a *AuthoritativeWindow, fallback time.Duration) time.Duration {
	if a != nil && a.Duration > 0 {
		return a.Duration
	}
	return fallback
}

// classifyWindowRisk maps a rate-limit-window utilisation percentage to
// the standard risk levels. Thresholds mirror the monthly-quota
// classifier (80 = high, 60 = medium) so dashboards stay uniform.
func classifyWindowRisk(pct float64) string {
	switch {
	case pct >= 80:
		return RiskHigh
	case pct >= 60:
		return RiskMedium
	case pct > 0:
		return RiskLow
	default:
		return RiskUnknown
	}
}

// classifySpendRisk is classifyWindowRisk for a share of a known spend
// limit: nothing spent is a measurement, low risk, not a missing reading.
func classifySpendRisk(pct float64) string {
	if pct <= 0 {
		return RiskLow
	}
	return classifyWindowRisk(pct)
}

// worstRisk returns the more alarming of two risk levels so the
// headline number reflects either dimension hitting trouble.
func worstRisk(a, b string) string {
	rank := map[string]int{RiskUnknown: 0, RiskLow: 1, RiskMedium: 2, RiskHigh: 3}
	if rank[a] >= rank[b] {
		return a
	}
	return b
}

// classifyRisk encodes the three thresholds the operator surface
// renders. High = >=80% consumed AND headroom shorter than the billing
// month remainder; medium = >=60% consumed or headroom < 1.5x month
// remainder; otherwise low. NaN headroom (no history) collapses to
// unknown unless consumption alone is already alarming.
func classifyRisk(consumedPct, headroomDays, daysLeftInMonth float64) string {
	if math.IsNaN(headroomDays) {
		switch {
		case consumedPct >= 80:
			return RiskHigh
		case consumedPct >= 60:
			return RiskMedium
		default:
			return RiskUnknown
		}
	}
	switch {
	case consumedPct >= 80 && headroomDays < daysLeftInMonth:
		return RiskHigh
	case consumedPct >= 60 || headroomDays < daysLeftInMonth*1.5:
		return RiskMedium
	default:
		return RiskLow
	}
}

// daysRemainingInMonth returns the number of full days left in the
// calendar month containing now (UTC). Used as the comparison window
// for headroom vs. burn extrapolation.
func daysRemainingInMonth(now time.Time) float64 {
	now = now.UTC()
	firstOfNext := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	return firstOfNext.Sub(now).Hours() / 24
}

// AccountScopeLabel names an account-wide spend figure for display, so the
// whole account's month (every member of an organisation together) is not
// read as the operator's own spend. It is empty for any other scope.
func AccountScopeLabel(scope, accountID string) string {
	if scope != "account" {
		return ""
	}
	if accountID == "" {
		return "whole account, all members"
	}
	return "account " + accountID + ", all members"
}

// computeSpendHeadroom reports money against the org's own limit, for plans
// that are billed rather than rate-limited.
//
// It deliberately fills none of the Window* fields. A plan billed at API
// rates from the first token has no window, and rendering an empty one would
// invite the reader to believe there is a cap somewhere they are under.
func computeSpendHeadroom(p Plan, in HeadroomInputs) HeadroomReport {
	report := spendFigures(p, in)
	asAllowance(&report, in)
	return report
}

// asAllowance marks a spend-denominated plan's limit as the plan's whole
// allowance and, when the limit is known over a calendar period, sets when
// it resets and how the spend paces through it, as a window's. A vendor's
// figure is this calendar month's (LatestVendorSpend); one over a trailing
// period has no reset to pace against, and a stale one no current pace.
func asAllowance(report *HeadroomReport, in HeadroomInputs) {
	report.SpendIsPlan = true
	if report.SpendLimitUSD <= 0 || report.SpendStale || report.SpendTrailingDays > 0 {
		return
	}
	window := in.SpendWindow
	if report.SpendSource == "vendor" {
		window = "monthly"
	}
	start := SpendWindowStart(in.Now, window)
	end := SpendWindowEnd(start, window)
	report.SpendResetsAt = &end
	report.SpendPace = VendorWindow{UsedPct: report.SpendPct, Duration: end.Sub(start), ResetsAt: end}.PaceAt(in.Now)
}

// spendFigures is a spend-denominated plan's spend against its limit.
func spendFigures(p Plan, in HeadroomInputs) HeadroomReport {
	report := estimatedSpendFigures(p, in)
	if in.SpendUnpriced > 0 && report.SpendSource == "estimate" {
		note := fmt.Sprintf("%d request(s) had no price, so the spend is at least this", in.SpendUnpriced)
		if report.Note != "" {
			note = report.Note + "; " + note
		}
		report.Note = note
	}
	return report
}

func estimatedSpendFigures(p Plan, in HeadroomInputs) HeadroomReport {
	report := HeadroomReport{
		PlanName:      p.Name,
		Display:       p.Display,
		Provider:      p.Provider,
		OverageRisk:   RiskUnknown,
		SignalQuality: ClassifySignal(in.Signal),
	}
	if v := in.VendorSpend; v != nil && v.HasBalance {
		b := v.BalanceUSD
		report.BalanceUSD = &b
	}
	if v := in.VendorSpend; v != nil && !v.UsedUnknown {
		// The vendor's own figures: the amount it will bill against the
		// limit it enforces. No rate factor — they are already the rate.
		report.SpendUSD, report.SpendLimitUSD, report.SpendSource = v.UsedUSD, v.LimitUSD, "vendor"
		report.SpendLimitUnknown = v.LimitUnknown && v.LimitUSD <= 0
		report.SpendScope, report.SpendScopeLabel = v.Scope, AccountScopeLabel(v.Scope, v.AccountID)
		if v.Scope == "account" {
			report.SpendScopeReason = v.ScopeReason
		}
		report.SpendTrailingDays = int(v.UsedPeriod / (24 * time.Hour))
		if v.Stale {
			// What was spent when the reader stopped: more may have been
			// since, and a limit reached then may have been raised.
			at := v.At
			report.SpendStale, report.SpendReadAt = true, &at
			report.Note = staleSpendNote("spend figure", "spent", v.At, in.Now)
			if v.LimitUSD > 0 {
				report.SpendPct = math.Round(v.UsedUSD/v.LimitUSD*10000) / 100
			}
			return report
		}
		reached := v.LimitReached && (v.BlockedUntil.IsZero() || v.BlockedUntil.After(in.Now))
		report.LimitReached = reached
		if reached && !v.BlockedUntil.IsZero() {
			until := v.BlockedUntil
			report.BlockedUntil = &until
		}
		if v.LimitUSD <= 0 {
			report.Note = "no spend limit is set on the account, so there is no percentage"
			if report.SpendLimitUnknown {
				report.Note = "the account's spend limit could not be read, so there is no percentage"
			}
			if days := report.SpendTrailingDays; days > 0 {
				report.Note = fmt.Sprintf("spend is the vendor's figure for the last %d days; ", days) + report.Note
			}
			return report
		}
		report.SpendPct = math.Round(v.UsedUSD/v.LimitUSD*10000) / 100
		report.OverageRisk = classifySpendRisk(report.SpendPct)
		if reached {
			report.OverageRisk = RiskHigh
			report.Note = "the vendor reports the spend limit as reached"
		}
		return report
	}
	spend := in.SpendUSD
	if spend == 0 && in.SpendUnpriced > 0 && (in.VendorSpend == nil || !in.VendorSpend.HasBalance) {
		// Nothing could be priced: that is not a spend of zero. The limit
		// is left out with it, or the report would state 0% of it.
		report.Note = fmt.Sprintf("spend is unknown: %d request(s) had no price", in.SpendUnpriced)
		return report
	}
	if in.RateFactor > 0 && in.RateFactor != 1 {
		spend *= in.RateFactor
	}
	report.SpendUSD, report.SpendLimitUSD, report.SpendSource = spend, in.SpendLimitUSD, "estimate"
	if v := in.VendorSpend; v != nil && v.HasBalance {
		// A prepaid account stops at an empty balance, whatever was set.
		switch {
		case v.Stale:
			// The balance when the reader stopped: it may have been
			// spent, or topped up, since.
			at := v.At
			report.SpendStale, report.SpendReadAt = true, &at
			report.Note = staleSpendNote("prepaid balance", "left", v.At, in.Now)
			if in.SpendLimitUSD > 0 {
				// The balance may be empty by now, so nothing spent says
				// nothing about the risk: it stays unknown.
				report.SpendPct = math.Round(spend/in.SpendLimitUSD*10000) / 100
				report.OverageRisk = classifyWindowRisk(report.SpendPct)
			}
			return report
		case v.LimitReached || v.BalanceUSD <= 0:
			report.OverageRisk = RiskHigh
			report.Note = "the vendor reports the prepaid balance as used up"
			return report
		case in.SpendLimitUSD <= 0:
			report.Note = fmt.Sprintf("prepaid: %.2f USD left", v.BalanceUSD)
			return report
		}
	}
	if in.SpendLimitUSD <= 0 {
		provider := p.Provider
		if provider == "" {
			provider = in.Provider
		}
		report.Note = noLimitNote(provider)
		return report
	}
	report.SpendPct = math.Round(spend/in.SpendLimitUSD*10000) / 100
	report.OverageRisk = classifySpendRisk(report.SpendPct)
	return report
}

// noLimitNote says why a spend plan with no vendor figures has no limit to
// measure against, and what reads one: Anthropic's usage meter for
// Anthropic, otherwise the provider's own spend reader, or the limit set by
// hand.
func noLimitNote(provider string) string {
	if provider == "" {
		return "no spend limit known, so there is no denominator — set plan_limits.<provider>.spend_limit_usd to the account's limit"
	}
	if provider == string(eventschema.ProviderAnthropic) {
		return "no spend limit known, so there is no denominator — set up Claude subscription telemetry " +
			"(`tokenops vendor-usage setup claude-subscription`) to read it from Anthropic, or set " +
			"plan_limits.anthropic.spend_limit_usd to the figure your admins configured"
	}
	byHand := "set plan_limits." + provider + ".spend_limit_usd to the account's limit"
	d, ok := providers.Lookup(provider)
	if !ok {
		return "no spend or limit has been read for " + provider + ", so there is nothing to measure against: " + byHand
	}
	for _, src := range d.Sources {
		if src.Kind != providers.Spend {
			continue
		}
		if a, ok := d.ConnectFor(src.Tag); ok && a.Command != "" {
			reads := "`" + a.Command + "` reads them"
			if a.Needs != "" {
				reads += " (it needs " + a.Needs + ")"
			}
			return "no spend or limit has been read from " + d.DisplayName + " yet, so there is nothing to measure against: " + reads + ", or " + byHand
		}
	}
	return "no spend or limit has been read from " + d.DisplayName + ", so there is nothing to measure against: " + byHand
}

// staleSpendNote says that a vendor figure is from a reader that has
// stopped, and how old it is.
func staleSpendNote(figure, what string, at, now time.Time) string {
	return fmt.Sprintf("the vendor's %s is %s old: its reader has stopped, so what is %s now is unknown", figure, readingAge(now.Sub(at)), what)
}

// readingAge words how old a reading is: "40m", "20h", "3d".
func readingAge(d time.Duration) string {
	switch {
	case d >= 48*time.Hour:
		return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dm", max(1, int(d/time.Minute)))
}

// estimatedResetIn is how long until a rolling window resets when the vendor
// has not said: the window opens with its first message, so it resets one
// window length after that. ok is false when nothing has happened inside the
// window — no window is running, so there is no reset to report.
//
// This replaces "now + window length", which put the reset a full window
// away on every call — "resets in 5h0m0s" whether the window opened a
// minute or four hours ago.
func estimatedResetIn(started time.Time, window time.Duration, now time.Time) (time.Duration, bool) {
	if started.IsZero() || window <= 0 {
		return 0, false
	}
	d := started.Add(window).Sub(now)
	if d <= 0 {
		return 0, false
	}
	return d, true
}

func setEstimatedReset(r *HeadroomReport, started time.Time, window time.Duration, now time.Time) {
	d, ok := estimatedResetIn(started, window, now)
	if !ok {
		return
	}
	r.WindowResetsAt = now.Add(d).UTC()
	r.WindowResetsIn = d.Round(time.Minute).String()
	r.WindowResetEstimated = true
}

// MarshalJSON is the report's wire shape. A figure that is known is sent,
// 0 included: left out it read as not known at all, the spend share in
// the menu bar (#1100) and a window that had just started (#1131). So
// spend_pct goes out whenever a spend limit is known, spend_usd with a
// spend source, window_pct with a window source and window_consumed with
// a cap to count against. A non-zero figure is sent whatever else is set,
// so a report built by hand never loses one.
func (r HeadroomReport) MarshalJSON() ([]byte, error) {
	type wire HeadroomReport
	out := struct {
		wire
		SpendPct       *float64 `json:"spend_pct,omitempty"`
		SpendUSD       *float64 `json:"spend_usd,omitempty"`
		WindowPct      *float64 `json:"window_pct,omitempty"`
		WindowConsumed *int64   `json:"window_consumed,omitempty"`
	}{wire: wire(r)}
	if !r.WindowRead() {
		// A source says the share is there.
		out.WindowPctSource = ""
	}
	if r.SpendLimitUSD > 0 || r.SpendPct != 0 {
		out.SpendPct = &r.SpendPct
	}
	if r.SpendRead() {
		out.SpendUSD = &r.SpendUSD
	}
	if r.WindowRead() {
		out.WindowPct = &r.WindowPct
	}
	if r.WindowCap > 0 || r.WindowConsumed != 0 {
		out.WindowConsumed = &r.WindowConsumed
	}
	return json.Marshal(out)
}

// SpendRead reports whether r carries a spend figure, 0 included.
func (r HeadroomReport) SpendRead() bool { return r.SpendSource != "" || r.SpendUSD != 0 }

// WindowRead reports whether r carries a share of the plan's window, 0
// included. A share that was read comes with its window's length; an
// older daemon could name a source without having read one.
func (r HeadroomReport) WindowRead() bool {
	return r.WindowPct != 0 || (r.WindowPctSource != "" && r.WindowDuration != "")
}

// StaleSpend reports whether the spend r shows is the vendor's figure from
// a reader that has stopped: what was spent when it was read, which
// nothing is to be decided from.
func (r HeadroomReport) StaleSpend() bool { return r.SpendStale && r.SpendSource == "vendor" }

// SpendReadAgo is how long ago the vendor's stale figures were read at
// now; zero when they are current.
func (r HeadroomReport) SpendReadAgo(now time.Time) time.Duration {
	if !r.SpendStale || r.SpendReadAt == nil {
		return 0
	}
	return max(time.Minute, now.Sub(*r.SpendReadAt))
}
