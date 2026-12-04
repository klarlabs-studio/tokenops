package mcp

import (
	"context"
	"errors"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/savings"
	"go.klarlabs.de/tokenops/internal/capability/verify"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
)

// VerifyDeps wires the verify tool to the event store and the
// transcripts.
type VerifyDeps struct {
	// Store holds the events consumption is read from. nil disables the
	// tool rather than answering from nothing.
	Store *sqlite.Store
	// Root overrides the transcript root; empty uses the per-client
	// defaults.
	Root string
}

type verifyInput struct {
	Intent       bool   `json:"intent,omitempty" jsonschema:"description=Compare bounded Codex and Claude Code tasks with explicit snapshot assessments."`
	Days         int    `json:"days,omitempty" jsonschema:"description=Window in days (default 30)."`
	All          bool   `json:"all,omitempty" jsonschema:"description=Read every transcript and event on disk. Overrides days."`
	ExperimentID string `json:"experiment_id,omitempty" jsonschema:"description=Optional execution-linked experiment to compare; defaults to the only comparable trial, or the most recent."`
}

// verifyResult is what the agent gets back.
//
// Observational and Proven are separate fields on purpose. An agent
// asking "did compressing that output help?" is the caller most likely
// to take a number at face value and repeat it, so the refusal has to be
// structured rather than buried in prose it may not read.
type verifyResult struct {
	Intent bool `json:"intent,omitempty"`
	// Reading is the one-line judgement, worded by the capability so
	// this and `tokenops verify` cannot describe it differently.
	Reading string `json:"reading"`
	// DifferenceTokens is the measured difference per attempt. Absent
	// when nothing could be measured — never zero standing in for that.
	DifferenceTokens *float64 `json:"difference_tokens,omitempty"`
	// Observational reports that the cohorts were found rather than
	// made, which is what stops any of this being proof.
	Observational bool `json:"observational"`
	// Proven is false for every observational comparison, whatever the
	// difference looks like.
	Proven bool `json:"proven"`
	// Harmful is the one reading worth acting on immediately.
	Harmful bool `json:"harmful"`
	// Caveat says why the reading is what it is.
	Caveat string `json:"caveat,omitempty"`

	BaselineCount              int                 `json:"baseline_count"`
	InterventionCount          int                 `json:"intervention_count"`
	BaselineOutcomes           outcomeSummary      `json:"baseline_outcomes"`
	InterventionOutcomes       outcomeSummary      `json:"intervention_outcomes"`
	BaselineLatency            any                 `json:"baseline_latency_ms,omitzero"`
	InterventionLatency        any                 `json:"intervention_latency_ms,omitzero"`
	BaselineMeteredCost        any                 `json:"baseline_metered_cost_usd,omitzero"`
	InterventionMeteredCost    any                 `json:"intervention_metered_cost_usd,omitzero"`
	BaselineHumanAttention     any                 `json:"baseline_human_attention_minutes,omitzero"`
	InterventionHumanAttention any                 `json:"intervention_human_attention_minutes,omitzero"`
	BaselinePlanQuota          verify.QuotaSummary `json:"baseline_plan_quota_tokens,omitempty"`
	InterventionPlanQuota      verify.QuotaSummary `json:"intervention_plan_quota_tokens,omitempty"`
	RandomizedExperimentID     string              `json:"randomized_experiment_id,omitempty"`
	RandomizedPairs            int                 `json:"randomized_pairs,omitempty"`
	RandomizedFallback         string              `json:"randomized_fallback_reason,omitempty"`
	// RandomizedSelection says which experiment was compared when several
	// were present and none was named.
	RandomizedSelection string `json:"randomized_selection,omitempty"`
	// Holdout is the coach's randomized holdout, one line per kind of tip:
	// how many were shown and held back, the expected saving, and the
	// saving the holdout realized or why it is not established yet.
	Holdout []string `json:"holdout,omitempty"`

	Error string `json:"error,omitempty"`
	Hint  string `json:"hint,omitempty"`
}

// outcomeSummary is verify.OutcomeSummary on the wire. The success rate
// is a measurement, whose fields are unexported: as a typed field the
// output schema declared it a closed, empty object, and strict clients
// rejected every call that carried a rate. It is typed any, like the
// other measurements here, so the schema leaves it open.
type outcomeSummary struct {
	Achieved    int `json:"achieved"`
	Partial     int `json:"partial"`
	NotAchieved int `json:"not_achieved"`
	Unknown     int `json:"unknown"`
	SuccessRate any `json:"success_rate,omitempty"`
}

func outcomesPayload(s verify.OutcomeSummary) outcomeSummary {
	return outcomeSummary{
		Achieved: s.Achieved, Partial: s.Partial, NotAchieved: s.NotAchieved, Unknown: s.Unknown,
		SuccessRate: s.SuccessRate,
	}
}

// verifyPayload renders a report for an agent.
func verifyPayload(r verify.Report) verifyResult {
	out := verifyResult{
		Intent:                     r.Intent,
		Reading:                    r.Reading(),
		Observational:              r.Observational(),
		Harmful:                    r.Harmful(),
		Caveat:                     r.Verdict.Caveat,
		BaselineCount:              r.BaselineCount,
		InterventionCount:          r.InterventionCount,
		BaselineOutcomes:           outcomesPayload(r.BaselineOutcomes),
		InterventionOutcomes:       outcomesPayload(r.InterventionOutcomes),
		BaselineLatency:            r.BaselineLatency,
		InterventionLatency:        r.InterventionLatency,
		BaselineMeteredCost:        r.BaselineMeteredCostUSD,
		InterventionMeteredCost:    r.InterventionMeteredCostUSD,
		BaselineHumanAttention:     r.BaselineHumanAttentionMinutes,
		InterventionHumanAttention: r.InterventionHumanAttentionMinutes,
		BaselinePlanQuota:          r.BaselinePlanQuota,
		InterventionPlanQuota:      r.InterventionPlanQuota,
		RandomizedExperimentID:     r.RandomizedExperimentID,
		RandomizedPairs:            r.RandomizedPairs,
		RandomizedFallback:         r.RandomizedFallbackReason,
		RandomizedSelection:        r.RandomizedSelection,
	}
	for _, k := range r.Holdout {
		out.Holdout = append(out.Holdout, savings.Describe(k))
	}
	// Proven requires both an assigned comparison and a conclusion. An
	// observational split can never reach it.
	out.Proven = !r.Observational() && r.Verdict.Conclusive()
	if amount, ok := r.Verdict.Observed.Amount(); ok {
		out.DifferenceTokens = &amount
	}
	return out
}

// RegisterVerifyTool mounts tokenops_records (view=verify).
//
// It answers the question TokenOps could never answer: not "how many
// tokens did the optimizer remove", which it has always reported, but
// "did removing them make anything better". The honest answer today is
// that the comparison exists and its cause does not, and saying so is
// the point rather than a limitation to be papered over.
func RegisterVerifyTool(s *Server, d VerifyDeps) error {
	if s == nil {
		return errors.New("mcp: nil server")
	}
	s.Tool("tokenops_verify").
		Description("Compare resource use and explicit outcomes across real work. When execution-linked experiment assignments form complete, measured pairs and outcomes are present, returns a randomized comparison; otherwise remains observational and explains why. Pass experiment_id to pick one trial; without it the only comparable trial is compared, or the most recent of several, and randomized_selection says which. holdout lists the coach's randomized holdout per kind of tip (shown vs held back, expected and realized saving). Returns token difference, event-time priced metered cost, mean proxy latency, assessed success, operator-reported attention, and provider-scoped plan quota. Attention remains unknown unless the operator reports it. Read observational and proven; missing assignment or outcome evidence never becomes a causal claim.").
		OutputSchema(verifyResult{}).
		Handler(func(ctx context.Context, in verifyInput) (*verifyResult, error) {
			if d.Store == nil {
				return &verifyResult{
					Error: "storage_disabled",
					Hint:  "run `tokenops init` then restart the daemon",
				}, nil
			}
			days := in.Days
			if days == 0 {
				days = 30
			}
			// A reader that broke is not fatal: whatever the other
			// clients yielded is still worth comparing, and failing the
			// call would hide the comparison entirely.
			deps := savings.DefaultDeps()
			report, _, err := verify.Run(ctx, d.Store, verify.Window{Root: d.Root, Days: days, All: in.All, Intent: in.Intent, Savings: &deps}, in.ExperimentID, time.Now())
			if err != nil {
				return nil, err
			}
			res := verifyPayload(report)
			return &res, nil
		})
	return nil
}
