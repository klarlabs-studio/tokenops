package plans

import (
	"math"
	"time"
)

// SessionBudget answers the question Claude Code / Cursor agents
// actually want before starting a long task: "given how I've been
// burning the rate-limit window, will I hit the cap soon — and what
// should I do about it?". Extrapolation is intentionally simple
// (linear) so the recommendation stays explainable; sophistication
// can come later once we know which knob users actually act on.
type SessionBudget struct {
	PlanName       string  `json:"plan_name"`
	Display        string  `json:"display"`
	Provider       string  `json:"provider"`
	WindowDuration string  `json:"window_duration,omitempty"`
	VendorPlanType string  `json:"vendor_plan_type,omitempty"`
	WindowCap      int64   `json:"window_cap"`
	WindowConsumed int64   `json:"window_consumed"`
	WindowPct      float64 `json:"window_pct"`
	WindowResetsIn string  `json:"window_resets_in"`
	// WindowResetEstimated is true when WindowResetsIn was worked out
	// from the first activity in the window, not reported by the vendor.
	WindowResetEstimated bool    `json:"window_reset_estimated,omitempty"`
	RecentRatePerHour    float64 `json:"recent_rate_per_hour"`
	WillHitCapWithin     string  `json:"will_hit_cap_within,omitempty"`
	HeadroomUntilCap     int64   `json:"headroom_until_cap"`
	Confidence           string  `json:"confidence"`
	RecommendedAction    string  `json:"recommended_action"`
	// SignalQuality types the trust the operator can place in this
	// prediction. Level=low means the math runs on MCP-ping activity
	// only; the Caveat explains. ClassifySignal computes it.
	SignalQuality SignalQuality `json:"signal_quality"`
	Note          string        `json:"note,omitempty"`
	// Windows is every window the vendor reported, busiest first.
	Windows []VendorWindow `json:"windows,omitempty"`
	// Unknown names the always-present numeric fields (by JSON name)
	// whose value is not a measurement. A vendor that reports its window
	// as a share publishes no absolute cap, so window_cap,
	// window_consumed and headroom_until_cap are 0 because they are
	// unknown, not because the window is empty or used up; window_pct is
	// then the vendor's own share. Fields keep their zero for
	// compatibility; a field not named here is a measurement.
	Unknown []string `json:"unknown,omitempty"`
	// WindowPctSource says what window_pct is: "vendor" for the vendor's
	// reported share, "estimate" for a message count against the
	// catalog's cap; empty when window_pct is unknown.
	WindowPctSource string `json:"window_pct_source,omitempty"`

	windowResetsInDur   time.Duration
	willHitCapWithinDur time.Duration
}

// Recommended actions surface to the agent or operator. Closed set so
// dashboards / Claude Code prompts can dispatch on them.
const (
	ActionContinue    = "continue"
	ActionSlowDown    = "slow_down"
	ActionSwitchModel = "switch_model"
	ActionWaitReset   = "wait_for_reset"
	ActionUnknown     = "unknown"
)

// Confidence levels reflect how much history we used to extrapolate.
const (
	ConfidenceLow    = "low"
	ConfidenceMedium = "medium"
	ConfidenceHigh   = "high"
)

// SessionBudgetInputs is the pure-function input the budget tool
// receives from the consumption + catalog layers. Now is injected for
// determinism in tests.
type SessionBudgetInputs struct {
	WindowMessages int64
	RecentMessages int64
	RecentWindow   time.Duration
	// Signal is the observation triple ClassifySignal needs to assign
	// a trust level. Zero value defaults to the most pessimistic
	// reading (MCP-pings only, low quality).
	Signal SignalInputs
	Now    time.Time
	// WindowStartedAt is the first plan-covered activity inside the
	// window; see estimatedResetIn.
	WindowStartedAt time.Time
	// Authoritative carries the vendor's OWN reported quota for the
	// window when a snapshot source is available (Claude usage meter
	// five_hour/seven_day %, Codex rate_limits primary/secondary %,
	// Copilot quota). When present it overrides the message-count
	// heuristic — WindowPct comes straight from the vendor's meter and,
	// when the vendor reports it, ResetsIn is exact. This is the
	// difference between guessing from event counts and reading the
	// actual limit.
	Authoritative *AuthoritativeWindow
	// VendorWindows is every window in the vendor's latest reading,
	// busiest first. When set, it decides the budget.
	VendorWindows []VendorWindow
}

// AuthoritativeWindow is a vendor-reported rate-limit snapshot: the
// share of the window already consumed and (when known) the time until
// it resets. Source labels which meter it came from, for the caveat.
type AuthoritativeWindow struct {
	UsedPct        float64
	ResetsIn       time.Duration
	Duration       time.Duration
	Source         string
	VendorPlanType string
}

// ComputeSessionBudget returns a SessionBudget for the named plan from
// the supplied inputs. Plans without a published window cap return a
// "unknown" recommendation rather than fabricating one.
func ComputeSessionBudget(planName string, in SessionBudgetInputs) (SessionBudget, error) {
	p, ok := Lookup(planName)
	if !ok {
		return SessionBudget{}, errUnknownPlan(planName)
	}
	// Authoritative vendor meter wins outright: no reason to extrapolate
	// from event counts when the vendor tells us the exact % used. This
	// also serves plans that publish a window but no message cap (e.g.
	// Claude Code Max/Pro), which the message-count path cannot score.
	if len(in.VendorWindows) > 0 {
		out := computeFromVendorWindows(planName, p, in)
		out.markVendorShare(out.Confidence == ConfidenceHigh)
		return out, nil
	}
	if in.Authoritative != nil {
		out := computeFromAuthoritative(planName, p, in)
		out.markVendorShare(true)
		return out, nil
	}

	out := SessionBudget{
		PlanName:          planName,
		Display:           p.Display,
		Provider:          p.Provider,
		WindowDuration:    p.RateLimitWindow.String(),
		WindowCap:         p.MessagesPerWindow,
		WindowConsumed:    in.WindowMessages,
		Confidence:        ConfidenceLow,
		RecommendedAction: ActionUnknown,
		SignalQuality:     ClassifySignal(in.Signal),
	}
	out.setEstimatedReset(in.WindowStartedAt, p.RateLimitWindow, in.Now)
	if p.RateLimitWindow <= 0 || p.MessagesPerWindow <= 0 {
		out.Note = "plan publishes no concrete rate-limit cap; budget signal unavailable"
		out.Unknown = []string{"window_cap", "window_pct", "headroom_until_cap", "recent_rate_per_hour"}
		return out, nil
	}
	out.WindowPctSource = PctSourceEstimate
	out.WindowPct = math.Round(float64(in.WindowMessages)/float64(p.MessagesPerWindow)*10000) / 100
	out.HeadroomUntilCap = p.MessagesPerWindow - in.WindowMessages
	if out.HeadroomUntilCap < 0 {
		out.HeadroomUntilCap = 0
	}

	switch {
	case in.RecentWindow <= 0 || in.RecentMessages == 0:
		out.Confidence = ConfidenceLow
		if out.WindowPct >= 80 {
			out.RecommendedAction = ActionSlowDown
		} else {
			out.RecommendedAction = ActionContinue
		}
		out.Note = "no recent traffic to extrapolate burn rate"
		return out, nil
	default:
		out.RecentRatePerHour = math.Round(
			float64(in.RecentMessages)/in.RecentWindow.Hours()*10) / 10
		if in.RecentWindow >= 30*time.Minute && in.RecentMessages >= 5 {
			out.Confidence = ConfidenceHigh
		} else {
			out.Confidence = ConfidenceMedium
		}
		out.RecommendedAction = recommendAction(out.WindowPct, out.HeadroomUntilCap, out.RecentRatePerHour)
		if out.HeadroomUntilCap > 0 && out.RecentRatePerHour > 0 {
			hoursLeft := float64(out.HeadroomUntilCap) / out.RecentRatePerHour
			d := time.Duration(hoursLeft * float64(time.Hour))
			out.willHitCapWithinDur = d
			out.WillHitCapWithin = d.Round(time.Minute).String()
		} else if out.HeadroomUntilCap == 0 {
			out.WillHitCapWithin = "0s"
		}
	}
	return out, nil
}

// markVendorShare marks a budget read from the vendor's own meter: the
// vendor gives a share of the window, so the absolute figures and the
// burn rate are unknown. current is false when no window has a current
// reading, which leaves the share unknown too.
func (b *SessionBudget) markVendorShare(current bool) {
	b.Unknown = []string{"window_cap", "window_consumed", "headroom_until_cap", "recent_rate_per_hour"}
	if current {
		b.WindowPctSource = PctSourceVendor
		return
	}
	b.Unknown = append(b.Unknown, "window_pct")
}

// computeFromAuthoritative builds a SessionBudget straight from the
// vendor's reported window %, bypassing the message-count extrapolation.
// Confidence is high because the number is the vendor's own meter, not an
// inference. Works even when the plan has no message cap (the % and reset
// are all that is needed to advise the agent).
func computeFromAuthoritative(planName string, p Plan, in SessionBudgetInputs) SessionBudget {
	a := in.Authoritative
	pct := clampPct(a.UsedPct)
	out := SessionBudget{
		PlanName:          planName,
		Display:           p.Display,
		Provider:          p.Provider,
		WindowDuration:    authoritativeDuration(a, p.RateLimitWindow).String(),
		VendorPlanType:    a.VendorPlanType,
		WindowPct:         math.Round(pct*100) / 100,
		Confidence:        ConfidenceHigh,
		RecommendedAction: recommendActionByPct(pct),
		SignalQuality:     ClassifySignal(in.Signal),
		Note:              "window % is the vendor's reported quota meter (" + a.Source + "), not a message-count estimate",
	}
	if a.ResetsIn > 0 {
		out.windowResetsInDur = a.ResetsIn
		out.WindowResetsIn = a.ResetsIn.Round(time.Minute).String()
	} else {
		out.setEstimatedReset(in.WindowStartedAt, p.RateLimitWindow, in.Now)
	}
	// The vendor reports a share, not messages; a count derived from a
	// published cap would be a number the vendor never gave.
	return out
}

// clampPct constrains a reported utilisation percentage to [0, 100].
func clampPct(pct float64) float64 {
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

// recommendActionByPct maps a vendor-reported window % to the action set
// without a burn-rate estimate (the authoritative path may not carry one).
func recommendActionByPct(pct float64) string {
	switch {
	case pct >= 95:
		return ActionWaitReset
	case pct >= 80:
		return ActionSlowDown
	case pct >= 60:
		return ActionSwitchModel
	default:
		return ActionContinue
	}
}

// recommendAction maps the (consumed, headroom, burn rate) triple to
// the closed action set. Thresholds chosen to match the headroom
// classifier (80/60) so the two surfaces never disagree.
func recommendAction(pct float64, headroom int64, ratePerHour float64) string {
	switch {
	case headroom <= 0:
		return ActionWaitReset
	case pct >= 95:
		return ActionWaitReset
	case pct >= 80:
		if ratePerHour > 0 && float64(headroom)/ratePerHour < 1.0 {
			return ActionWaitReset
		}
		return ActionSlowDown
	case pct >= 60 && ratePerHour > 0 && float64(headroom)/ratePerHour < 1.5:
		return ActionSwitchModel
	default:
		return ActionContinue
	}
}

func errUnknownPlan(name string) error {
	return &unknownPlanError{name: name}
}

type unknownPlanError struct{ name string }

func (e *unknownPlanError) Error() string {
	return "unknown plan: " + e.name
}

func (b *SessionBudget) setEstimatedReset(started time.Time, window time.Duration, now time.Time) {
	d, ok := estimatedResetIn(started, window, now)
	if !ok {
		return
	}
	b.windowResetsInDur = d
	b.WindowResetsIn = d.Round(time.Minute).String()
	b.WindowResetEstimated = true
}

// computeFromVendorWindows advises from every window the vendor reported:
// the busiest current one is the binding constraint, so it sets the share,
// the reset and the action, and the others are listed alongside. When none
// is current there is no share to advise from, and the advice says so
// rather than repeat the last one read.
func computeFromVendorWindows(planName string, p Plan, in SessionBudgetInputs) SessionBudget {
	out := SessionBudget{
		PlanName:          planName,
		Display:           p.Display,
		Provider:          p.Provider,
		Confidence:        ConfidenceLow,
		RecommendedAction: ActionUnknown,
		SignalQuality:     ClassifySignal(in.Signal),
		Windows:           in.VendorWindows,
		Note:              "no window has a current reading: each has reset since it was read, or its source has stopped",
	}
	if in.Authoritative != nil {
		out.VendorPlanType = in.Authoritative.VendorPlanType
	}
	w, ok := Busiest(in.VendorWindows, in.Now)
	if !ok {
		return out
	}
	pct := clampPct(w.UsedPct)
	out.WindowDuration = w.Duration.String()
	out.WindowPct = math.Round(pct*100) / 100
	out.Confidence = ConfidenceHigh
	out.RecommendedAction = recommendActionByPct(pct)
	out.Note = "shares are the vendor's reported meter; the " + w.Name + " window is the busiest"
	if !w.ResetsAt.IsZero() {
		d := w.ResetsAt.Sub(in.Now)
		out.windowResetsInDur = d
		out.WindowResetsIn = d.Round(time.Minute).String()
	}
	return out
}
