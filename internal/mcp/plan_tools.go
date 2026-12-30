package mcp

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/headroom"
	"go.klarlabs.de/tokenops/internal/capability/spending"
	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/infra/sourceprobe"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// PlanDeps wires the plan-headroom MCP tool. Config supplies the
// configured plans map; Store backs consumption queries; Tracker
// records the MCP-side activity ping so headroom math reflects
// real usage even without a proxy. ConfigGetter, when set, takes
// precedence over Config so callers can hot-reload the snapshot
// without re-registering tools.
type PlanDeps struct {
	Config       *config.Config
	ConfigGetter func() *config.Config
	Store        *sqlite.Store
	Tracker      *headroom.SessionTracker
	Provider     eventschema.Provider
	// Spend prices requests for spend-denominated plans; nil counts only
	// measured cost.
	Spend *spending.Engine
	// AdviceCache keeps the glance's plan advice between calls; nil
	// replays it on every glance.
	AdviceCache *headroom.AdviceCache
	// Daemon reads the daemon's answers to the plan views, which are
	// preferred to computing them here; nil computes them here.
	Daemon DaemonJSON
	// Machine is where a glance computed here looks for installed tools;
	// nil is this machine.
	Machine func() sourceprobe.Machine
}

// thisMachine is the machine a glance computed here probes by default;
// tests give a sandbox.
var thisMachine = sourceprobe.ThisMachine

// machine is where a glance computed here looks for installed tools.
func (d PlanDeps) machine() sourceprobe.Machine {
	if d.Machine != nil {
		return d.Machine()
	}
	return thisMachine()
}

// activeConfig returns the live Config snapshot: prefers ConfigGetter
// (hot-reload aware) and falls back to the static Config pointer for
// callers that don't wire a watcher.
func (d PlanDeps) activeConfig() *config.Config {
	if d.ConfigGetter != nil {
		return d.ConfigGetter()
	}
	return d.Config
}

// planStoreReader adapts *sqlite.Store to headroom.Reader.
type planStoreReader struct{ store *sqlite.Store }

// CountBySource satisfies headroom.Reader, so the capability can be
// handed one port instead of a reader plus a loose function value.
// LatestAttributesBySource and AttributesBySourceBetween let the
// capability read a plan meter's earlier readings, for the run-out
// forecast glance shares with the coach.
func (r planStoreReader) LatestAttributesBySource(ctx context.Context, source, key string, since time.Time) (map[string]string, time.Time, bool, error) {
	return r.store.LatestAttributesBySource(ctx, source, key, since)
}

func (r planStoreReader) AttributesBySourceBetween(ctx context.Context, source, key string, since, until time.Time) (map[string]string, time.Time, bool, error) {
	return r.store.AttributesBySourceBetween(ctx, source, key, since, until)
}

func (r planStoreReader) CountBySource(ctx context.Context, since, until time.Time) (map[string]int64, error) {
	return r.store.CountBySource(ctx, since, until)
}

func (r planStoreReader) ReadEvents(ctx context.Context, t eventschema.EventType, since time.Time) ([]*eventschema.Envelope, error) {
	return r.store.ReadEvents(ctx, t, since)
}

// planHeadroomResult and sessionBudgetResult are the capability's wire
// payloads, shared with the daemon API (ADR 0010 §4).
type (
	planHeadroomResult  = headroom.HeadroomPayload
	sessionBudgetResult = headroom.BudgetPayload
)

// RegisterPlanTools mounts tokenops_glance (view=headroom) on s. Returns an
// error when deps are incomplete so callers can surface the
// misconfiguration via the structured-error contract instead of a
// silent zero-data response.
func RegisterPlanTools(s *Server, d PlanDeps) error {
	if s == nil {
		return errors.New("mcp: server must not be nil")
	}
	// Per-tool session-ping recording moved to SessionMiddleware so
	// every tokenops_* invocation lands in the session counter, not
	// just the two plan tools.
	s.Tool("tokenops_session_budget").
		Description("Predict the operator's rate-limit headroom for the current MCP session. Returns plan_name, window_consumed, window_pct, recent_rate_per_hour, will_hit_cap_within, headroom_until_cap, confidence (low|medium|high), and recommended_action (continue|slow_down|switch_model|wait_for_reset). A numeric field named in unknown is 0 because it is not known (the vendor reports a share of the window and publishes no absolute cap), not because nothing is used or left; window_pct_source says whether window_pct is the vendor's own share (vendor) or a message-count estimate (estimate). Designed for Claude Code / Cursor agents to call before starting a long task. A plan with no rate-limit window (e.g. spend-billed claude-enterprise) has no session budget; it is explained in notes and its spend is in tokenops_glance (view=headroom).").
		Handler(func(ctx context.Context, _ emptyInput) (string, error) {
			return sessionBudget(ctx, d)
		})

	s.Tool("tokenops_plan_headroom").
		Description("Return month-to-date consumption + overage risk for every configured subscription plan (Claude Max, ChatGPT Plus, Copilot, Cursor, etc.). Returns a structured `{error, hint}` payload when plans or storage are not configured.").
		OutputSchema(planHeadroomResult{}).
		Handler(func(ctx context.Context, _ emptyInput) (*planHeadroomResult, error) {
			return planHeadroom(ctx, d)
		})
	s.Tool("tokenops_plan_advice").
		Description("Plan right-sizing: replay the last days (30 by default, up to 90) of each bound plan's windows against its other tiers, the tiers with metered overflow, and the API at list price. Per option: simulated lockouts and minutes blocked, monthly cost, and the peak window share; then a recommendation with a confidence label. Claude tiers derive from an unverified Pro baseline, which the caveats say. Advice only: it never switches or binds a plan.").
		OutputSchema(planAdviceResult{}).
		Handler(func(ctx context.Context, in planAdviceInput) (*planAdviceResult, error) {
			return planAdvice(ctx, d, in)
		})
	registerResourceGlanceTool(s, d)
	return nil
}

// planAdviceResult is the capability's wire payload, shared with GET
// /api/plans/advice and `tokenops plan advise --json`.
type planAdviceResult = headroom.AdvicePayload

type planAdviceInput struct {
	Days int `json:"days,omitempty" jsonschema:"minimum=1,maximum=90,description=how far back to replay (default 30)"`
}

func planAdvice(ctx context.Context, d PlanDeps, in planAdviceInput) (*planAdviceResult, error) {
	if in.Days < 0 || in.Days > headroom.MaxAdviceDays {
		return nil, inputError(fmt.Errorf("days must be from 1 to %d", headroom.MaxAdviceDays))
	}
	path := "/api/plans/advice"
	if in.Days > 0 {
		path += "?days=" + strconv.Itoa(in.Days)
	}
	var fromDaemon planAdviceResult
	if d.fromDaemon(ctx, path, &fromDaemon) {
		return &fromDaemon, nil
	}
	res, err := headroom.Advise(ctx, d.headroomDeps(), headroom.AdviceQuery{Days: in.Days, Project: true}, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return res.Payload(), nil
}

func sessionBudget(ctx context.Context, d PlanDeps) (string, error) {
	result, err := sessionBudgetData(ctx, d)
	if err != nil {
		return "", err
	}
	if result.Error != "" {
		return jsonString(map[string]string{"error": result.Error, "hint": result.Hint}), nil
	}
	if len(result.Budgets) == 0 {
		return jsonString(result), nil
	}
	b := result.Budgets[0]
	row := budgetSummaryRow{
		Display:           b.Display,
		WindowConsumed:    b.WindowConsumed,
		WindowCap:         b.WindowCap,
		WindowUnit:        "messages",
		WindowPct:         b.WindowPct,
		WindowPctSource:   b.WindowPctSource,
		WindowPctUnknown:  slices.Contains(b.Unknown, "window_pct"),
		WindowResetsIn:    b.WindowResetsIn,
		WillHitCapWithin:  b.WillHitCapWithin,
		RecentRatePerHour: b.RecentRatePerHour,
		Confidence:        b.Confidence,
		RecommendedAction: b.RecommendedAction,
		SignalLevel:       b.SignalQuality.Level,
		SignalCaveat:      b.SignalQuality.Caveat,
		Note:              b.Note,
		Windows:           b.Windows,
	}
	return markdownPayload(renderBudgetSummary(row), result), nil
}

func sessionBudgetData(ctx context.Context, d PlanDeps) (*sessionBudgetResult, error) {
	var fromDaemon sessionBudgetResult
	if d.fromDaemon(ctx, "/api/plans/session-budget", &fromDaemon) {
		return &fromDaemon, nil
	}
	res, err := headroom.SessionBudgets(ctx, d.headroomDeps(), time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return res.Payload(), nil
}

// headroomDeps is what the headroom capability needs from this server. A
// nil store stays a nil reader, which the capability answers as storage
// disabled.
func (d PlanDeps) headroomDeps() headroom.Deps {
	var r headroom.Reader
	if d.Store != nil {
		r = planStoreReader{store: d.Store}
	}
	deps := headroom.LocalDeps(d.activeConfig(), r, nil)
	if d.Spend != nil {
		deps.Price = d.Spend.ComputeAt
	}
	deps.AdviceCache = d.AdviceCache
	return deps
}

// planHeadroom is one implementation, shared with `tokenops plan headroom`
// and the daemon API. The CLI and this tool used to be separate copies of
// the loop, which is how the CLI kept the unsorted-provider bug after it
// was fixed here.
func planHeadroom(ctx context.Context, d PlanDeps) (*planHeadroomResult, error) {
	var fromDaemon planHeadroomResult
	if d.fromDaemon(ctx, "/api/plans/headroom", &fromDaemon) {
		return &fromDaemon, nil
	}
	computed, err := headroom.Compute(ctx, d.headroomDeps(), time.Now().UTC())
	if err != nil {
		return nil, err
	}
	return computed.Payload(), nil
}
