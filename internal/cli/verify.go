package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/capability/savings"
	"go.klarlabs.de/tokenops/internal/capability/verify"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
)

// newVerifyCmd compares outcomes and resource use across real executions.
// It uses linked randomized assignments only when the selected trial has
// complete execution pairs, measured tokens, and explicit outcomes;
// otherwise the result remains explicitly observational.
func newVerifyCmd() *cobra.Command {
	var (
		days         int
		jsonOut      bool
		dbPath       string
		idleGap      time.Duration
		showEach     bool
		intent       bool
		experimentID string
	)
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Compare resource use and outcomes with and without optimizations",
		Long: `verify attributes recorded events to reconstructed attempts. By default,
it compares attempts an optimization touched against those it did not; this is
observational and does not establish causality. When execution-linked randomized
assignments are available, it can instead compare a complete experiment's paired
arms. Without --experiment-id it compares the only trial that can be compared, or the
most recent of several, and says which. A randomized
comparison requires complete pairs, measured tokens, and explicit outcomes;
otherwise verify falls back to the observational view and explains why.

Explicit human and verifier outcomes linked to an execution are included in
each cohort's assessed success rate. A quality drop can flag harm even when
the token count fell; missing outcomes remain unknown.

Use --intent to compare the bounded Codex and Claude Code tasks shown by
tokenops story --intent and their exact snapshot assessments.

Randomized results are evidence about the selected experiment, not a guarantee
for other work.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			report, err := runVerify(cmd, verifyOptions{
				days: days, dbPath: dbPath, idleGap: idleGap, showEach: showEach, experimentID: experimentID, intent: intent,
			})
			if err != nil {
				return err
			}
			if jsonOut {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				return enc.Encode(report)
			}
			writeVerifyText(cmd.OutOrStdout(), report)
			return nil
		},
	}
	cmd.Flags().IntVar(&days, "days", 30, "window in days; 0 reads everything")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON")
	cmd.Flags().StringVar(&dbPath, "db", "", "path to events.db (defaults to ~/.tokenops/events.db)")
	cmd.Flags().DurationVar(&idleGap, "idle-gap", 0, "pause that starts a new attempt (default 10m)")
	cmd.Flags().BoolVar(&intent, "intent", false, "compare bounded Codex and Claude Code tasks with explicit assessments")
	cmd.MarkFlagsMutuallyExclusive("intent", "idle-gap")
	cmd.Flags().BoolVar(&showEach, "each", false, "list every attempt, not only the comparison")
	cmd.Flags().StringVar(&experimentID, "experiment-id", "", "compare one execution-linked randomized experiment; defaults to the only comparable trial, or the most recent")
	return cmd
}

// writeVerifyText renders the report for a person.
func writeVerifyText(out io.Writer, r verify.Report) {
	if r.RandomizedExperimentID != "" {
		fmt.Fprintf(out, "randomized experiment %s · %d complete pair(s)\n", r.RandomizedExperimentID, r.RandomizedPairs)
	}
	if r.RandomizedSelection != "" {
		fmt.Fprintf(out, "  %s\n", r.RandomizedSelection)
	}
	if r.Intent && r.Observational() {
		fmt.Fprintln(out, "Task boundaries from Codex and Claude Code transcripts.")
	}
	fmt.Fprintf(out, "attempts compared: %d baseline, %d intervention\n\n",
		r.BaselineCount, r.InterventionCount)

	if observed, ok := r.Verdict.Observed.Amount(); ok {
		fmt.Fprintf(out, "  measured difference: %.0f tokens per attempt\n", observed)
	} else {
		fmt.Fprintln(out, "  measured difference: not established")
	}
	baseRate, baseKnown := r.BaselineOutcomes.SuccessRate.Amount()
	interventionRate, interventionKnown := r.InterventionOutcomes.SuccessRate.Amount()
	if baseKnown && interventionKnown {
		fmt.Fprintf(out, "  assessed success: %.0f%% baseline → %.0f%% intervention\n", baseRate, interventionRate)
	} else {
		fmt.Fprintln(out, "  assessed success: not established (record outcomes for executions)")
	}
	baseLatency, baseLatencyKnown := r.BaselineLatency.Amount()
	interventionLatency, interventionLatencyKnown := r.InterventionLatency.Amount()
	if baseLatencyKnown && interventionLatencyKnown {
		fmt.Fprintf(out, "  mean request latency: %.0fms baseline → %.0fms intervention\n", baseLatency, interventionLatency)
	} else {
		fmt.Fprintln(out, "  mean request latency: not established")
	}
	baseCost, baseCostKnown := r.BaselineMeteredCostUSD.Amount()
	interventionCost, interventionCostKnown := r.InterventionMeteredCostUSD.Amount()
	if baseCostKnown && interventionCostKnown {
		fmt.Fprintf(out, "  mean metered cost: $%.6f baseline → $%.6f intervention\n", baseCost, interventionCost)
	} else {
		fmt.Fprintln(out, "  mean metered cost: not established (requires event-time pricing)")
	}
	baseAttention, baseAttentionKnown := r.BaselineHumanAttentionMinutes.Amount()
	interventionAttention, interventionAttentionKnown := r.InterventionHumanAttentionMinutes.Amount()
	if baseAttentionKnown && interventionAttentionKnown {
		fmt.Fprintf(out, "  mean human attention: %.1fmin baseline → %.1fmin intervention\n", baseAttention, interventionAttention)
	} else {
		fmt.Fprintln(out, "  mean human attention: not established (operator self-report required)")
	}
	providers := make(map[string]struct{}, len(r.BaselinePlanQuota)+len(r.InterventionPlanQuota))
	for provider := range r.BaselinePlanQuota {
		providers[provider] = struct{}{}
	}
	for provider := range r.InterventionPlanQuota {
		providers[provider] = struct{}{}
	}
	keys := make([]string, 0, len(providers))
	for provider := range providers {
		keys = append(keys, provider)
	}
	sort.Strings(keys)
	for _, provider := range keys {
		base, baseOK := r.BaselinePlanQuota[provider]
		with, withOK := r.InterventionPlanQuota[provider]
		baseValue, withValue := "not observed", "not observed"
		if baseOK {
			baseValue = fmt.Sprintf("%.0f", base.AmountOr(0))
		}
		if withOK {
			withValue = fmt.Sprintf("%.0f", with.AmountOr(0))
		}
		fmt.Fprintf(out, "  %s plan quota tokens: %s baseline → %s intervention\n", provider, baseValue, withValue)
	}

	// The wording comes from the capability so this and the MCP tool
	// cannot describe the same verdict differently.
	fmt.Fprintf(out, "  reading: %s\n", r.Reading())

	if r.Verdict.Caveat != "" {
		fmt.Fprintf(out, "  why: %s\n", r.Verdict.Caveat)
	}

	if r.Observational() {
		if r.RandomizedFallbackReason != "" {
			fmt.Fprintf(out, "  randomized comparison unavailable: %s\n", r.RandomizedFallbackReason)
		}
		fmt.Fprintln(out, "\nThis is an observational comparison. The cohorts were not")
		fmt.Fprintln(out, "assigned, so the measured difference is not causal evidence.")
	} else {
		fmt.Fprintln(out, "\nCohorts were assigned by the selected randomized experiment.")
		fmt.Fprintln(out, "This is evidence about that experiment, not a guarantee for other work.")
	}
	writeHoldout(out, r)
}

// writeHoldout prints the coach's randomized holdout: per kind of tip,
// the sessions that got it against the few it was held back from.
func writeHoldout(out io.Writer, r verify.Report) {
	if len(r.Holdout) == 0 {
		return
	}
	fmt.Fprintln(out, "\nCoach holdout (randomized: a few sessions do not get cost and drift tips):")
	for _, k := range r.Holdout {
		fmt.Fprintf(out, "  %s\n", savings.Describe(k))
	}
	fmt.Fprintln(out, "  `tokenops coach holdout off` opts out.")
}

// verifyOptions are the switches runVerify was given.
type verifyOptions struct {
	days         int
	dbPath       string
	idleGap      time.Duration
	showEach     bool
	intent       bool
	experimentID string
}

// runVerify reconstructs the attempts, reads the events, and joins them.
//
// Both halves come from the capability layer: the reconstruction so the
// MCP surface gets the same attempts, and the comparison so neither
// surface can invent its own idea of what a cohort is.
func runVerify(cmd *cobra.Command, opt verifyOptions) (verify.Report, error) {
	store, closeStore, err := openVerifyStore(cmd, opt)
	if err != nil {
		return verify.Report{}, err
	}
	defer closeStore()
	parent := cmd.Context()
	if parent == nil {
		parent = context.Background()
	}
	deps := savings.DefaultDeps()
	report, readErr, err := verify.Run(parent, store, verify.Window{
		Days: opt.days, All: opt.days <= 0, IdleGap: opt.idleGap, Intent: opt.intent,
		EventReadTimeout: 30 * time.Second, Savings: &deps,
	}, opt.experimentID, time.Now())
	if readErr != nil {
		// A reader that broke is reported; whatever the others yielded is
		// still worth comparing.
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %v\n", readErr)
	}
	if err != nil {
		return verify.Report{}, err
	}
	if !opt.showEach {
		// The per-attempt detail is the evidence, not the answer. It is
		// long, and an operator asking "did this help" is not asking for
		// a table of every attempt.
		report.Attributed = nil
	}
	return report, nil
}

// openVerifyStore opens the store the comparison reads its events from.
func openVerifyStore(cmd *cobra.Command, opt verifyOptions) (*sqlite.Store, func(), error) {
	path, err := resolvePlanDB(opt.dbPath)
	if err != nil {
		return nil, nil, err
	}
	// A fresh install has no store, and verify is a plausible first
	// command to try. The library's own error is "sqlite: ping: unable to
	// open database file (14)", which names neither what is missing nor
	// what to do about it.
	if _, statErr := os.Stat(path); statErr != nil {
		return nil, nil, fmt.Errorf(
			"no event store at %s — verify compares recorded work, so there has to be some. "+
				"Run `tokenops init`, enable a source with `tokenops vendor-usage enable "+
				"claude-code-jsonl`, and let the daemon ingest for a while", path)
	}
	parent := cmd.Context()
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	store, err := openStoreForRead(ctx, path)
	if err != nil {
		return nil, nil, fmt.Errorf("open store %s: %w", path, err)
	}
	return store, func() { _ = store.Close() }, nil
}
