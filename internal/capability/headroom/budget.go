package headroom

import (
	"context"
	"fmt"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/promptcache"
	"go.klarlabs.de/tokenops/internal/contexts/coaching/waste"
	"go.klarlabs.de/tokenops/internal/contexts/spend/plans"
	"go.klarlabs.de/tokenops/internal/presentation"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// recentWindow is how far back the session budget measures the current
// pace.
const recentWindow = 30 * time.Minute

// BudgetResult is the session budget for every bound plan with a rolling
// window.
type BudgetResult struct {
	Budgets []plans.SessionBudget
	// Notes explains each bound plan that has no session budget: an
	// unknown plan, or one with no rate-limit window (spend-billed
	// Enterprise). Skipping it silently read the same as "nothing bound".
	Notes           []string
	Unconfigured    string
	StorageDisabled string
}

// SessionBudgets answers "how much of my window is left, and at this pace
// when will it run out" for every bound plan with a rolling window. The
// vendor's own windows win over the message-count estimate wherever a
// reader recorded them.
func SessionBudgets(ctx context.Context, d Deps, now time.Time) (BudgetResult, error) {
	if d.Config == nil || len(d.Config.Plans) == 0 {
		return BudgetResult{Unconfigured: UnconfiguredHint}, nil
	}
	if d.Reader == nil {
		return BudgetResult{StorageDisabled: StorageDisabledHint}, nil
	}
	d.Reader = newMemoReader(d.Reader, now)
	out := BudgetResult{Budgets: make([]plans.SessionBudget, 0, len(d.Config.Plans))}
	for _, provider := range sortedProviders(d.Config.Plans) {
		planName := d.Config.Plans[provider]
		p, ok := plans.Lookup(planName)
		if !ok {
			out.Notes = append(out.Notes, fmt.Sprintf("%s: %s is not a known plan", provider, planName))
			continue
		}
		if p.RateLimitWindow <= 0 {
			out.Notes = append(out.Notes, windowlessPlanNote(provider, planName, p))
			continue
		}
		budget, err := sessionBudget(ctx, d.Reader, provider, planName, p, now)
		if err != nil {
			return BudgetResult{}, err
		}
		out.Budgets = append(out.Budgets, budget)
	}
	return out, nil
}

func sessionBudget(ctx context.Context, r Reader, provider, planName string, p plans.Plan, now time.Time) (plans.SessionBudget, error) {
	window, err := plans.ConsumptionInWindow(ctx, r, provider, now, p.RateLimitWindow)
	if err != nil {
		return plans.SessionBudget{}, fmt.Errorf("window[%s]: %w", provider, err)
	}
	recent, err := plans.ConsumptionInWindow(ctx, r, provider, now, recentWindow)
	if err != nil {
		return plans.SessionBudget{}, fmt.Errorf("recent[%s]: %w", provider, err)
	}
	counts, err := r.CountBySource(ctx, now.Add(-p.RateLimitWindow), now)
	if err != nil {
		return plans.SessionBudget{}, fmt.Errorf("signal[%s]: %w", provider, err)
	}
	windows := plans.VendorWindows(ctx, r, eventschema.Provider(provider), now)
	applyRecentRate(ctx, r, provider, windows, now)
	budget, err := plans.ComputeSessionBudget(planName, plans.SessionBudgetInputs{
		WindowMessages:  window.MessagesInWindow,
		WindowStartedAt: window.FirstActivityAt,
		RecentMessages:  recent.MessagesInWindow,
		RecentWindow:    recentWindow,
		Signal:          plans.SignalFromCounts(counts, provider),
		Now:             now,
		Authoritative:   plans.LatestAuthoritativeWindow(ctx, r, eventschema.Provider(provider), p, now),
		VendorWindows:   windows,
	})
	if err != nil {
		return plans.SessionBudget{}, fmt.Errorf("budget[%s]: %w", provider, err)
	}
	return budget, nil
}

// windowlessPlanNote explains a plan that has no session budget to report.
func windowlessPlanNote(provider, planName string, p plans.Plan) string {
	if p.SpendDenominated {
		return fmt.Sprintf("%s: %s is billed by spend and has no rate-limit window, so there is no session budget; "+
			"call tokenops_glance (view=headroom) for spend against the limit", provider, planName)
	}
	return fmt.Sprintf("%s: %s has no rolling rate-limit window, so there is no session budget; "+
		"call tokenops_glance (view=headroom) for month-to-date consumption", provider, planName)
}

// Glance is one compact view of resource pressure: the session budgets,
// plan headroom, and an insight composed from both. It never changes a
// model or applies an action.
type Glance struct {
	Insight  presentation.ResourceInsight
	Budgets  BudgetResult
	Headroom Result
	// Accounts is the signed-in account per provider, when known.
	Accounts map[string]string
	// PlanUse is each provider's plan utilization and coverage over the
	// last plans.PlanUseDays; nil when the events could not be read.
	PlanUse *plans.PlanUseReport
	// PlanAdvice is each bound plan replayed against its other tiers over
	// the last plans.AdviceDays; nil when it could not be computed.
	PlanAdvice []plans.Advice
	// EarlyResets are windows that reset well before their reported reset
	// within the last day (plans.EarlyResetsIn).
	EarlyResets []plans.EarlyReset
	// Routing is the advice to pass a cheaper model on subagent calls,
	// one line per plan running short; nil when none is.
	Routing []Routing
	// PromptCache is the countdown to the current Claude Code session's
	// prompt cache going cold; nil when there is none (promptcache.Current).
	PromptCache *waste.CacheCountdown
	// Turns is each provider's per-request turns over the last
	// plans.PlanUseDays: the evidence of use the connections rest on. Not
	// on the wire; nil when the events could not be read.
	Turns map[string]plans.ProviderTurns
}

// ComputeGlance composes the session budgets and plan headroom.
func ComputeGlance(ctx context.Context, d Deps, now time.Time) (Glance, error) {
	// Both halves read the same events; one memo serves them.
	d.Reader = newMemoReader(d.Reader, now)
	budgets, err := SessionBudgets(ctx, d, now)
	if err != nil {
		return Glance{}, err
	}
	head, err := Compute(ctx, d, now)
	if err != nil {
		return Glance{}, err
	}
	g := Glance{Insight: Insight(budgets, head), Budgets: budgets, Headroom: head, Routing: RoutingAdvice(budgets.Budgets, now)}
	if d.Accounts != nil {
		g.Accounts = d.Accounts()
	}
	g.PlanUse, g.Turns = planUse(ctx, d.Reader, now)
	// A plan whose allowance is money covers the usage within its limit.
	g.PlanUse.CoverWithinSpendLimits(head.Reports)
	g.PlanAdvice = glanceAdvice(ctx, d, now)
	g.EarlyResets = earlyResets(ctx, d, now)
	g.PromptCache = promptcache.Current(ctx, d.Reader, now)
	return g, nil
}

// planUse measures plan use and each provider's turns over the last
// plans.PlanUseDays from the same events the rest of the glance reads.
func planUse(ctx context.Context, r Reader, now time.Time) (*plans.PlanUseReport, map[string]plans.ProviderTurns) {
	if r == nil {
		return nil, nil
	}
	since := now.Add(-plans.PlanUseDays * 24 * time.Hour)
	envs, err := r.ReadEvents(ctx, eventschema.EventTypePrompt, since)
	if err != nil {
		return nil, nil
	}
	u := plans.PlanUseFrom(envs, since, now)
	return &u, plans.TurnsFrom(envs, since, now)
}

// Insight ranks the signals in budgets and headroom into one orientation.
func Insight(budgets BudgetResult, head Result) presentation.ResourceInsight {
	var signals []presentation.ResourceSignal
	if budgets.Unconfigured == "" && budgets.StorageDisabled == "" {
		for _, b := range budgets.Budgets {
			signals = append(signals, presentation.ResourceSignal{
				Provider:           b.Provider,
				Display:            b.Display,
				Basis:              "session_budget",
				RecommendedAction:  b.RecommendedAction,
				WindowPct:          b.WindowPct,
				Confidence:         b.Confidence,
				SignalQualityLevel: b.SignalQuality.Level,
				Caveat:             b.SignalQuality.Caveat,
			})
		}
	}
	if head.Unconfigured == "" && head.StorageDisabled == "" {
		for _, report := range head.Reports {
			signals = append(signals, presentation.ResourceSignal{
				Provider:           report.Provider,
				Display:            report.Display,
				Basis:              "plan_headroom",
				OverageRisk:        report.OverageRisk,
				SignalQualityLevel: report.SignalQuality.Level,
				Caveat:             report.SignalQuality.Caveat,
			})
		}
	}
	return presentation.ForResources(signals)
}
