package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/allocation"
	"go.klarlabs.de/tokenops/internal/capability/avoidable"
	"go.klarlabs.de/tokenops/internal/capability/claudecodeorg"
	coachcap "go.klarlabs.de/tokenops/internal/capability/coach"
	"go.klarlabs.de/tokenops/internal/capability/commits"
	"go.klarlabs.de/tokenops/internal/capability/spending"
	"go.klarlabs.de/tokenops/internal/capability/uniteconomics"
	"go.klarlabs.de/tokenops/internal/capability/workflowtrace"

	"go.klarlabs.de/tokenops/internal/capability/money"

	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/infra/gitlog"
	"go.klarlabs.de/tokenops/internal/infra/sessiondirs"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// Deps wires the engines the TokenOps MCP tools query against. Pass a
// shared *sqlite.Store and reusable engines so opening / closing
// happens at the daemon level.
type Deps struct {
	Store      *sqlite.Store
	Aggregator *spending.EventAggregator
	Spend      *spending.Engine
	// Waste configures the workflow waste detector (operator context
	// limits from coaching.context_limits). Zero value uses defaults.
	Waste workflowtrace.WasteConfig
	// WasteConfig, when set, supplies it at call time so an edit to
	// coaching.context_limits applies without restarting the MCP client.
	// It wins over Waste.
	WasteConfig func() workflowtrace.WasteConfig

	// StaleSources reports vendor-usage sources that have stopped
	// ingesting. Optional: nil means the caveat is omitted, which is the
	// behaviour before spend answers carried one. Supplied by the daemon,
	// the same hook ControlDeps uses.
	StaleSources func() []config.StaleSource

	// Money returns the rate into the operator's currency, and whether
	// there is one. Optional: nil reports in US dollars only.
	Money func(ctx context.Context) (money.Rate, bool)

	// Config is the configuration in effect, read at call time for each
	// guardrail's stage in the waste report and for PR batch session paths.
	// Optional: nil reads the defaults.
	Config func() config.Config

	// Allocation returns the allocation rules at call time. Optional: nil
	// tags nothing.
	Allocation func() []allocation.Rule

	// CoachLedger is the coach's follow-through ledger, where review
	// settles the model tip tokenops_prepare_work gave for the workflow.
	// Optional: nil settles nothing.
	CoachLedger func() coachcap.Ledger
}

// --- input structs --------------------------------------------------------

type spendSummaryInput struct {
	Since          string   `json:"since,omitempty" jsonschema:"description=RFC3339 timestamp or duration like '24h' or '7d'"`
	Until          string   `json:"until,omitempty" jsonschema:"description=RFC3339 timestamp"`
	WorkflowID     string   `json:"workflow_id,omitempty"`
	AgentID        string   `json:"agent_id,omitempty"`
	IncludeSources []string `json:"include_sources,omitempty" jsonschema:"description=re-admit excluded activity-proxy source: 'mcp-session'. Synthetic events are not supported."`
}

type topConsumersInput struct {
	By             string   `json:"by,omitempty" jsonschema:"enum=model,enum=provider,enum=workflow,enum=agent,enum=session,enum=subagent"`
	Top            int      `json:"top,omitempty" jsonschema:"minimum=1,maximum=50"`
	Since          string   `json:"since,omitempty"`
	Until          string   `json:"until,omitempty"`
	IncludeSources []string `json:"include_sources,omitempty"`
}

type costPerCommitInput struct {
	Since string `json:"since,omitempty" jsonschema:"description=RFC3339 timestamp or duration like '7d'; default 7d"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Most recent commits to list (default 20); the totals cover them all"`
}

type claudeCodeOrgInput struct {
	Days int `json:"days,omitempty" jsonschema:"minimum=1,maximum=90,description=UTC days up to and including today (default 7)"`
}

type wasteInput struct {
	Since string `json:"since,omitempty" jsonschema:"description=Start of the period: RFC3339 timestamp or duration like '7d'; default 7d."`
}

type spendTagsInput struct {
	By             string   `json:"by,omitempty" jsonschema:"enum=project,enum=client,enum=cost_center,description=The allocation key to group by (default project)"`
	Since          string   `json:"since,omitempty" jsonschema:"description=Start of the window: RFC3339 timestamp or duration like '30d'; default 30d"`
	Until          string   `json:"until,omitempty" jsonschema:"description=End of the window: RFC3339 timestamp; open when omitted"`
	IncludeSources []string `json:"include_sources,omitempty"`
}

type unitCostsInput struct {
	Since string `json:"since,omitempty" jsonschema:"description=Start of the period: RFC3339 timestamp or duration like '7d'; default 7d. The baseline is the 4 weeks before it."`
}

// sinceOrDefault is since parsed, or def before now when it is empty.
func sinceOrDefault(since string, def time.Duration) (time.Time, error) {
	if since == "" {
		return time.Now().Add(-def), nil
	}
	return parseTimeOrDuration(since)
}

type burnRateInput struct {
	Hours          int      `json:"hours,omitempty" jsonschema:"minimum=1,maximum=168"`
	IncludeSources []string `json:"include_sources,omitempty"`
}

type forecastInput struct {
	HorizonDays    int      `json:"horizon_days,omitempty" jsonschema:"minimum=1,maximum=30"`
	IncludeSources []string `json:"include_sources,omitempty"`
}

type workflowTraceInput struct {
	WorkflowID string `json:"workflow_id" jsonschema:"required"`
}

type optimizationsInput struct {
	Since      string `json:"since,omitempty"`
	Until      string `json:"until,omitempty"`
	WorkflowID string `json:"workflow_id,omitempty"`
	AgentID    string `json:"agent_id,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}

// --- output structs -------------------------------------------------------

// unpricedModel names a (provider, model) pair with no API rate in the
// pricing table.
type unpricedModel struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Requests int64  `json:"requests"`
	// Reason is prompt_length_unknown for summed usage of a model that
	// prices long prompts higher; empty when the model has no rate.
	Reason string `json:"reason,omitempty"`
}

// pricingWarning explains that API-equivalent value is incomplete and
// metered cost may omit usage for models without a rate.
type pricingWarning struct {
	Message        string          `json:"message"`
	UnpricedModels []unpricedModel `json:"unpriced_models"`
}

// spendSummaryResult is the typed payload for tokenops_spend.
type spendSummaryResult struct {
	Window           spendSummaryInput `json:"window"`
	Requests         int64             `json:"requests"`
	InputTokens      int64             `json:"input_tokens"`
	OutputTokens     int64             `json:"output_tokens"`
	TotalTokens      int64             `json:"total_tokens"`
	CostUSD          float64           `json:"cost_usd"`
	APIEquivalentUSD float64           `json:"api_equivalent_usd"`
	Currency         string            `json:"currency"`
	PricingWarning   *pricingWarning   `json:"pricing_warning,omitempty"`
	// Measurement is set when ingestion has stopped, so a low or zero
	// figure is not mistaken for a measurement of low or zero spend.
	Measurement *MeasurementWarning `json:"measurement,omitempty"`
	// Display is the cost and value in the operator's currency, with the
	// rate used, when it is not the US dollar. A converted figure moves
	// with the exchange rate even when usage does not.
	Display *money.Display `json:"display,omitempty"`
	// RateNote names that rate, ready to quote.
	RateNote string `json:"rate_note,omitempty"`
}

// consumerEntry is one grouped spender row in tokenops_spend (view=top).
// topConsumersResult is the spending capability's payload, shared with
// the daemon API (ADR 0010 §4).
type topConsumersResult = spending.TopConsumers

// forecastResult is the typed payload for tokenops_spend (view=forecast),
// the spending capability's answer (ADR 0010 §4).
type forecastResult = spending.SpendForecast

// workflowTraceResult is the typed payload for tokenops_records (view=workflow).
type workflowTraceResult struct {
	Trace    *workflowtrace.Trace         `json:"trace"`
	Findings []*eventschema.CoachingEvent `json:"findings"`
}

// optimizationEntry is one recommendation row in tokenops_records (view=optimizations).
type optimizationEntry struct {
	Timestamp              time.Time `json:"timestamp"`
	Kind                   string    `json:"kind"`
	Mode                   string    `json:"mode"`
	Decision               string    `json:"decision"`
	EstimatedSavingsTokens int64     `json:"estimated_savings_tokens"`
	EstimatedSavingsUSD    float64   `json:"estimated_savings_usd"`
	QualityScore           float64   `json:"quality_score"`
	Reason                 string    `json:"reason"`
	WorkflowID             string    `json:"workflow_id,omitempty"`
	AgentID                string    `json:"agent_id,omitempty"`
}

// optimizationsResult is the typed payload for tokenops_records (view=optimizations).
type optimizationsResult struct {
	Optimizations []optimizationEntry `json:"optimizations"`
	Currency      string              `json:"currency"`
}

// RegisterTools attaches the canonical TokenOps MCP tool surface (spend
// summary, top consumers, burn rate, forecast, workflow trace,
// optimizations) to s.
func RegisterTools(s *Server, d Deps) error {
	if s == nil {
		return errors.New("mcp: server must not be nil")
	}
	if d.Store == nil || d.Aggregator == nil {
		return errors.New("mcp: deps require store + aggregator")
	}

	s.Tool("tokenops_spend_summary").
		Description("Return total requests, tokens, and cost over an optional time window. Use to answer 'how much did we spend last week?'").
		OutputSchema(spendSummaryResult{}).
		Handler(func(ctx context.Context, in spendSummaryInput) (*spendSummaryResult, error) {
			return spendSummary(ctx, d, in)
		})

	s.Tool("tokenops_top_consumers").
		Description("List top N consumers grouped by model, provider, workflow, agent, session, or subagent (default by=model, top=5; by=subagent puts the session's own turns under an empty key and each subagent under its type), ranked by API-equivalent value — what the traffic would bill at list prices — then by tokens. On a flat-rate plan real cost_usd is $0 for every group, so api_equivalent_usd is the figure that ranks them.").
		OutputSchema(topConsumersResult{}).
		Handler(func(ctx context.Context, in topConsumersInput) (*topConsumersResult, error) {
			return topConsumers(ctx, d, in)
		})

	s.Tool("tokenops_burn_rate").
		Description("Return the burn rate over the last N hours (default 24): cost, tokens, and API-equivalent value, with the hourly series. On a flat-rate plan cost is $0 at the margin, so tokens are the burn.").
		Handler(func(ctx context.Context, in burnRateInput) (string, error) {
			return burnRate(ctx, d, in)
		})

	s.Tool("tokenops_cost_per_commit").
		Description("What each of the operator's commits cost: the agent work that led to it, priced, and the work no commit followed.").
		OutputSchema(commits.Report{}).
		Handler(func(ctx context.Context, in costPerCommitInput) (*commits.Report, error) {
			since, err := sinceOrDefault(in.Since, 7*24*time.Hour)
			if err != nil {
				return nil, inputError(err)
			}
			r, err := commits.Compute(ctx, commits.Deps{Turns: commits.TurnsIn(d.Aggregator, spending.Window{})}, since)
			if err != nil {
				return nil, err
			}
			limit := in.Limit
			if limit <= 0 {
				limit = 20
			}
			r = r.Newest(limit)
			return &r, nil
		})

	s.Tool("tokenops_spend_tags").
		Description("Spend per project, client or cost centre: each session tagged by the operator's allocation rules (repository, directory, branch prefix or harness), summed per value of the key, with the untagged work kept apart. The rules and tags stay on this machine.").
		OutputSchema(allocation.Report{}).
		Handler(func(ctx context.Context, in spendTagsInput) (*allocation.Report, error) {
			key := allocation.Project
			if in.By != "" {
				k, err := allocation.ParseKey(in.By)
				if err != nil {
					return nil, inputError(err)
				}
				key = k
			}
			since, err := sinceOrDefault(in.Since, allocation.DefaultDays*24*time.Hour)
			if err != nil {
				return nil, inputError(err)
			}
			var until time.Time
			if in.Until != "" {
				if until, err = time.Parse(time.RFC3339, in.Until); err != nil {
					return nil, inputError(err)
				}
			}
			var rules []allocation.Rule
			if d.Allocation != nil {
				rules = d.Allocation()
			}
			r, err := allocation.Compute(ctx, allocation.Deps{
				Turns: commits.TurnsIn(d.Aggregator, spending.Window{IncludeSources: in.IncludeSources}), Rules: rules,
			}, key, since, until)
			if err != nil {
				return nil, err
			}
			return &r, nil
		})

	s.Tool("tokenops_unit_costs").
		Description("What a unit of finished work cost, against the operator's four weeks before: per commit, per merged pull request, per recorded and per achieved outcome, per commit of each change class (feature, bugfix, refactor, test, docs, chore), and on a flat-rate plan each pull request and outcome as an estimated share of a plan window. Work no unit took is listed by why. Derived figures only.").
		OutputSchema(uniteconomics.Report{}).
		Handler(func(ctx context.Context, in unitCostsInput) (*uniteconomics.Report, error) {
			since, err := sinceOrDefault(in.Since, uniteconomics.DefaultDays*24*time.Hour)
			if err != nil {
				return nil, inputError(err)
			}
			r, err := uniteconomics.Compute(ctx, uniteconomics.Deps{
				Turns: commits.TurnsIn(d.Aggregator, spending.Window{}), Events: d.Store,
			}, since, time.Now())
			if err != nil {
				return nil, err
			}
			return &r, nil
		})

	s.Tool("tokenops_pr_batch").
		Description("Measure shared usage for merged PRs in selected work windows of one workflow. Verify the merges in the sessions' recorded repository.").
		OutputSchema(uniteconomics.PRBatchReport{}).
		Handler(func(ctx context.Context, in uniteconomics.PRBatch) (*uniteconomics.PRBatchReport, error) {
			if d.Config != nil {
				in.Roots = sessiondirs.ConfiguredRoots(d.Config().VendorUsage)
			}
			r, err := uniteconomics.MeasurePRBatch(ctx, gitlog.NewRepos(), d.Aggregator, in)
			if err != nil {
				return nil, err
			}
			return &r, nil
		})

	s.Tool("tokenops_waste").
		Description("Avoidable usage over a period by waste class — redundant re-reads, cache-miss rebuilds, idle cache rebuilds, over-tiered model, retry loops and runaway growth, oversized context, stopped turns, abandoned sessions — each token counted in at most one class, in API-equivalent dollars and as a share of each plan window. Beside it, what was prevented, by mechanism (read guard refusals, fmt compressions, holdout-verified model moves, boundary holds, loop breaker stops), each with its basis and dollars where priced, kept apart from what is still found; and the guardrails ranked by graduation readiness with the one to switch on next. Derived figures only.").
		OutputSchema(avoidable.Report{}).
		Handler(func(ctx context.Context, in wasteInput) (*avoidable.Report, error) {
			since, err := sinceOrDefault(in.Since, avoidable.DefaultDays*24*time.Hour)
			if err != nil {
				return nil, inputError(err)
			}
			cfg := config.Config{}
			if d.Config != nil {
				cfg = d.Config()
			}
			deps := avoidable.DepsFor(cfg, d.Aggregator, d.Store, d.Spend)
			deps.Waste = d.wasteConfig()
			r, err := avoidable.Compute(ctx, deps, since, time.Now())
			if err != nil {
				return nil, err
			}
			return &r, nil
		})

	s.Tool("tokenops_claude_code_org").
		Description("The organisation's Claude Code use as Anthropic reports it, per UTC day, summed over its users with no names: users, sessions, commits and pull requests Claude Code made, lines added and removed, accepted and rejected edits, tokens and Anthropic's estimated cost by model. One report per configured key: a Claude Console admin key (vendor_usage.anthropic.admin_key) reads Claude Code billed through the Console organisation, with cost; a Claude Enterprise Analytics API key (vendor_usage.anthropic.analytics_key) reads the Enterprise organisation's claude.ai sign-ins, without cost and about a day behind. Pro, Max and Team subscriptions have no such report.").
		OutputSchema(claudecodeorg.Result{}).
		Handler(func(ctx context.Context, in claudeCodeOrgInput) (*claudecodeorg.Result, error) {
			cfg := config.Config{}
			if d.Config != nil {
				cfg = d.Config()
			}
			a := cfg.VendorUsage.Anthropic
			days := in.Days
			if days == 0 {
				days = 7
			}
			r, err := claudecodeorg.ReadAll(ctx, claudecodeorg.Sources(a.AdminKey, a.AnalyticsKey), time.Now(), days)
			if errors.Is(err, claudecodeorg.ErrNoKey) {
				return nil, inputError(err)
			}
			if err != nil {
				return nil, err
			}
			return &r, nil
		})

	s.Tool("tokenops_forecast").
		Description("Forecast daily spend for the horizon_days whole days ahead, from the whole days of the last thirty: each day is expected to bring what its weekday has brought.").
		OutputSchema(forecastResult{}).
		Handler(func(ctx context.Context, in forecastInput) (*forecastResult, error) {
			return forecastSpend(ctx, d, in)
		})

	s.Tool("tokenops_workflow_trace").
		Description("Reconstruct a workflow trace and run the waste detector. Returns step-level deltas plus coaching findings.").
		OutputSchema(workflowTraceResult{}).
		Handler(func(ctx context.Context, in workflowTraceInput) (*workflowTraceResult, error) {
			out, err := workflowTrace(ctx, d, in)
			if errors.Is(err, workflowtrace.ErrNoTrace) {
				// An unknown workflow is the caller's to correct; a store
				// failure stays masked. review_work shares workflowTrace and
				// needs ErrNoTrace unwrapped, so the mark goes on here.
				return nil, inputError(err)
			}
			return out, err
		})

	s.Tool("tokenops_optimizations").
		Description("List optimization recommendations recorded in the local event store. Mirrors `GET /api/optimizations`. Filter by workflow_id / agent_id / time window.").
		OutputSchema(optimizationsResult{}).
		Handler(func(ctx context.Context, in optimizationsInput) (*optimizationsResult, error) {
			return optimizations(ctx, d, in)
		})
	if err := registerIntentTools(s, d); err != nil {
		return err
	}
	return nil
}

// --- handlers -------------------------------------------------------------

func (in spendSummaryInput) toFilter() (spending.Window, error) {
	f := spending.Window{
		WorkflowID: in.WorkflowID,
		AgentID:    in.AgentID,
	}
	if in.Since != "" {
		t, err := parseTimeOrDuration(in.Since)
		if err != nil {
			return f, inputError(fmt.Errorf("since: %w", err))
		}
		f.Since = t
	}
	if in.Until != "" {
		t, err := time.Parse(time.RFC3339, in.Until)
		if err != nil {
			return f, inputError(fmt.Errorf("until: %w", err))
		}
		f.Until = t
	}
	f.IncludeSources = resolveIncludeSources(in.IncludeSources)
	return f, nil
}

func spendSummary(ctx context.Context, d Deps, in spendSummaryInput) (*spendSummaryResult, error) {
	filter, err := in.toFilter()
	if err != nil {
		return nil, err
	}
	summary, err := d.Aggregator.Summarize(ctx, filter)
	if err != nil {
		return nil, err
	}
	res := &spendSummaryResult{
		Window:           in,
		Requests:         summary.Requests,
		InputTokens:      summary.InputTokens,
		OutputTokens:     summary.OutputTokens,
		TotalTokens:      summary.TotalTokens,
		CostUSD:          summary.CostUSD,
		APIEquivalentUSD: summary.APIEquivalentUSD,
		Currency:         d.Spend.Currency(),
	}
	res.Measurement = measurementQuality(d)
	if d.Money != nil {
		if r, ok := d.Money(ctx); ok {
			if res.Display = money.Show(r, res.CostUSD, res.APIEquivalentUSD); res.Display != nil {
				res.RateNote = r.Note()
			}
		}
	}
	if len(summary.Unpriced) > 0 {
		models := make([]unpricedModel, 0, len(summary.Unpriced))
		for _, u := range summary.Unpriced {
			models = append(models, unpricedModel{
				Provider: u.Provider,
				Model:    u.Model,
				Requests: u.Requests,
				Reason:   u.Reason,
			})
		}
		res.PricingWarning = &pricingWarning{
			Message:        spending.PricingGap(summary.Unpriced),
			UnpricedModels: models,
		}
	}
	return res, nil
}

// consumerGroups maps the accepted "by" values to their aggregation. The
// schema enum already refuses anything else at the MCP boundary; the
// handler enforces the same set so it does not depend on every caller
// arriving through that boundary.
func topConsumers(ctx context.Context, d Deps, in topConsumersInput) (*topConsumersResult, error) {
	q := spending.TopQuery{By: in.By, Top: in.Top, IncludeSources: in.IncludeSources}
	if in.Since != "" {
		t, err := parseTimeOrDuration(in.Since)
		if err != nil {
			return nil, inputError(err)
		}
		q.Since = t
	}
	if in.Until != "" {
		t, err := time.Parse(time.RFC3339, in.Until)
		if err != nil {
			return nil, inputError(err)
		}
		q.Until = t
	}
	res, err := spending.Top(ctx, d.Aggregator, q, d.Spend.Currency(), time.Now())
	if errors.Is(err, spending.ErrUnknownGrouping) {
		return nil, inputError(err)
	}
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func burnRate(ctx context.Context, d Deps, in burnRateInput) (string, error) {
	burn, err := spending.BurnRate(ctx, d.Aggregator, in.Hours, in.IncludeSources, d.Spend.Currency(), time.Now())
	if err != nil {
		return "", err
	}
	b := burnTotals{Hours: burn.Hours, Currency: burn.Currency, Cost: burn.Cost, Tokens: burn.Tokens, APIEquivalent: burn.APIEquivalentUSD}
	for _, r := range burn.Hourly {
		b.CostSeries = append(b.CostSeries, r.CostUSD)
		b.TokenSeries = append(b.TokenSeries, float64(r.TotalTokens))
	}
	payload := map[string]any{
		"hours":              burn.Hours,
		"cost":               burn.Cost,
		"tokens":             burn.Tokens,
		"api_equivalent_usd": burn.APIEquivalentUSD,
		"hourly":             burn.Hourly,
		"currency":           burn.Currency,
	}
	if q := measurementQuality(d); q != nil {
		payload["measurement"] = q
	}
	return markdownPayload(renderBurnSummary(b), payload), nil
}

func forecastSpend(ctx context.Context, d Deps, in forecastInput) (*forecastResult, error) {
	res, err := spending.ForecastSpend(ctx, d.Aggregator, in.HorizonDays, in.IncludeSources, d.Spend.Currency(), time.Now())
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func workflowTrace(ctx context.Context, d Deps, in workflowTraceInput) (*workflowTraceResult, error) {
	if in.WorkflowID == "" {
		return nil, inputError(errors.New("workflow_id is required"))
	}
	det, err := workflowtrace.Find(ctx, d.Store, d.Spend, in.WorkflowID, d.wasteConfig())
	if err != nil {
		return nil, err
	}
	return &workflowTraceResult{
		Trace:    det.Trace,
		Findings: det.Findings,
	}, nil
}

func optimizations(ctx context.Context, d Deps, in optimizationsInput) (*optimizationsResult, error) {
	f := sqlite.Filter{
		Type:       eventschema.EventTypeOptimization,
		WorkflowID: in.WorkflowID,
		AgentID:    in.AgentID,
		Limit:      in.Limit,
	}
	if in.Since != "" {
		t, err := parseTimeOrDuration(in.Since)
		if err != nil {
			return nil, inputError(fmt.Errorf("since: %w", err))
		}
		f.Since = t
	} else {
		f.Since = time.Now().Add(-7 * 24 * time.Hour)
	}
	if in.Until != "" {
		t, err := time.Parse(time.RFC3339, in.Until)
		if err != nil {
			return nil, inputError(fmt.Errorf("until: %w", err))
		}
		f.Until = t
	}
	envs, err := d.Store.Query(ctx, f)
	if err != nil {
		return nil, err
	}
	out := make([]optimizationEntry, 0, len(envs))
	for _, env := range envs {
		oe, ok := env.Payload.(*eventschema.OptimizationEvent)
		if !ok {
			continue
		}
		out = append(out, optimizationEntry{
			Timestamp:              env.Timestamp,
			Kind:                   string(oe.Kind),
			Mode:                   string(oe.Mode),
			Decision:               string(oe.Decision),
			EstimatedSavingsTokens: oe.EstimatedSavingsTokens,
			EstimatedSavingsUSD:    oe.EstimatedSavingsUSD,
			QualityScore:           oe.QualityScore,
			Reason:                 oe.Reason,
			WorkflowID:             oe.WorkflowID,
			AgentID:                oe.AgentID,
		})
	}
	return &optimizationsResult{
		Optimizations: out,
		Currency:      d.Spend.Currency(),
	}, nil
}

// --- helpers --------------------------------------------------------------

func parseTimeOrDuration(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	if strings.HasSuffix(s, "d") {
		var days int
		if _, err := fmt.Sscanf(s, "%dd", &days); err == nil && days > 0 {
			return time.Now().Add(-time.Duration(days) * 24 * time.Hour), nil
		}
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return time.Time{}, err
	}
	return time.Now().Add(-d), nil
}

// wasteConfig is the waste detector config in effect for this call.
func (d Deps) wasteConfig() workflowtrace.WasteConfig {
	if d.WasteConfig != nil {
		return d.WasteConfig()
	}
	return d.Waste
}
