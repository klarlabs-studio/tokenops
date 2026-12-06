package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/capability/decide"
	"go.klarlabs.de/tokenops/internal/capability/decisions"
	"go.klarlabs.de/tokenops/internal/capability/experiments"
	"go.klarlabs.de/tokenops/internal/capability/explain"
	"go.klarlabs.de/tokenops/internal/capability/learn"
	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// explainDecision answers `tokenops explain <decision-id>` from the
// decision's recorded evidence; found is false when no decision has that ID.
func explainDecision(cmd *cobra.Command, dbPath, id string) (found bool, err error) {
	var events []*eventschema.Envelope
	store, closeStore, err := openControlStore(cmd, dbPath)
	switch {
	case err == nil:
		defer closeStore()
		if events, err = store.Query(cmd.Context(), sqlite.Filter{Decision: id, Limit: 10_000}); err != nil {
			return false, err
		}
	case !strings.HasPrefix(id, "bnd-"):
		return false, err
	}
	// A boundary decision is also in the pause point's ledger, so it is
	// explained even before the daemon has stored it, or with no store.
	report, ok := explain.Build(id, decisions.WithBoundaryLedger(id, events))
	if !ok {
		return false, nil
	}
	return true, writeControlJSON(cmd, report)
}

func newOutcomeCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "outcome", Short: "Record whether a piece of work succeeded"}
	cmd.AddCommand(newOutcomeRecordCmd(), newOutcomeDetectCmd(), newOutcomeCheckJSONCmd())
	return cmd
}

type outcomeDetectionPreview struct {
	ExecutionID string `json:"execution_id"`
	WorkID      string `json:"work_id,omitempty"`
	Harness     string `json:"harness"`
	eventschema.OutcomeEvent
}

func newOutcomeDetectCmd() *cobra.Command {
	var decisionID, sessionID, dbPath string
	var intentScope intentScopeFlags
	var dryRun bool
	cmd := &cobra.Command{
		Use: "detect <execution-id>", Short: "Record the final local verifier result after the last edit", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			executionID := args[0]
			at := time.Now().UTC()
			intent, evidence, err := intentScope.reference(cmd, executionID, at)
			if err != nil {
				return err
			}
			var env *eventschema.Envelope
			var gap outcomes.VerificationGap
			harness := intent.Harness
			if intent.WorkID != "" {
				if cmd.Flags().Changed("session-id") && sessionID != intent.SessionID {
					return fmt.Errorf("--session-id does not match the intent execution")
				}
				switch intent.Harness {
				case "claude-code":
					env, gap, err = outcomes.DetectWindow(executionID, decisionID, intentScope.root, intent.Window())
				case "codex":
					env, gap, err = outcomes.DetectCodexWindow(executionID, decisionID, intentScope.root, intent.Window())
				default:
					if !dryRun {
						return fmt.Errorf("transcript verification supports Claude Code and Codex intent executions; use 'tokenops outcome check-json' for %s", harness)
					}
					gap = "Automatic transcript verification is unavailable for this harness."
				}
				if env != nil {
					env.Timestamp = at
					env.Association.Work = intent.WorkID
					outcome := env.Payload.(*eventschema.OutcomeEvent)
					outcome.Evidence = append(outcome.Evidence, evidence...)
				}
			} else {
				if sessionID == "" {
					return fmt.Errorf("--session-id is required for a whole-session detection")
				}
				harness = "claude-code"
				env, _, err = outcomes.DetectSession(executionID, decisionID, sessionID)
			}
			if err != nil {
				return err
			}
			if dryRun {
				preview := outcomeDetectionPreview{
					ExecutionID: executionID, WorkID: intent.WorkID, Harness: harness,
					OutcomeEvent: eventschema.OutcomeEvent{Result: eventschema.OutcomeUnknown, Caveat: string(gap)},
				}
				if env != nil {
					preview.OutcomeEvent = *env.Payload.(*eventschema.OutcomeEvent)
				} else if preview.Caveat == "" {
					preview.Caveat = "No recognized verifier result was found after the final edit."
				}
				return writeControlJSON(cmd, preview)
			}
			if env == nil {
				if harness == "codex" && gap != "" {
					return fmt.Errorf("could not verify the Codex task. %s Run a standalone verifier after the work settles or record a human outcome", gap)
				}
				return fmt.Errorf("no recognized verifier found after the final edit; run tests or record a human outcome")
			}
			store, closeStore, err := openControlStore(cmd, dbPath)
			if err != nil {
				return err
			}
			defer closeStore()
			if env.Correlation.Decision != "" {
				history, err := store.Query(cmd.Context(), sqlite.Filter{Decision: env.Correlation.Decision, Limit: 10_000})
				if err != nil {
					return err
				}
				outcomes.CorrelateDecisionLifecycle(env, history)
			}
			if err := store.Append(cmd.Context(), env); err != nil {
				return err
			}
			return writeControlJSON(cmd, env)
		},
	}
	cmd.Flags().StringVar(&sessionID, "session-id", "", "Claude Code session id")
	cmd.Flags().StringVar(&decisionID, "decision-id", "", "decision id this outcome evaluates")
	cmd.Flags().StringVar(&dbPath, "db", "", "path to events.db")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "show the detected result or reason it is unknown without recording an outcome")
	intentScope.register(cmd)
	return cmd
}

func newOutcomeRecordCmd() *cobra.Command {
	var result, decisionID, caveat, dbPath, mergedPRSHA, prWorkStart, prWorkEnd string
	var attentionMinutes float64
	var intentScope intentScopeFlags
	cmd := &cobra.Command{
		Use: "record <execution-id>", Short: "Record the operator's assessment", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			r, err := parseCLIOutcome(result)
			if err != nil {
				return err
			}
			var attention *float64
			if cmd.Flags().Changed("attention-minutes") {
				if math.IsNaN(attentionMinutes) || math.IsInf(attentionMinutes, 0) || attentionMinutes < 0 {
					return fmt.Errorf("--attention-minutes must be a finite non-negative number")
				}
				attention = &attentionMinutes
			}
			at := time.Now()
			executionID := args[0]
			intent, evidence, err := intentScope.reference(cmd, executionID, at)
			if err != nil {
				return err
			}
			if intent.WorkID != "" && cmd.Flags().Changed("pr-work-start") {
				return fmt.Errorf("intent executions already specify a work window")
			}
			if cmd.Flags().Changed("merged-pr-sha") {
				now := time.Now()
				ref, err := outcomes.MergedPRReference(mergedPRSHA, now)
				if err != nil {
					return fmt.Errorf("--merged-pr-sha: %w", err)
				}
				if cmd.Flags().Changed("pr-work-start") {
					start, err := time.Parse(time.RFC3339Nano, prWorkStart)
					if err != nil {
						return fmt.Errorf("--pr-work-start: %w", err)
					}
					end, err := time.Parse(time.RFC3339Nano, prWorkEnd)
					if err != nil {
						return fmt.Errorf("--pr-work-end: %w", err)
					}
					// Keep the assessment separate from the larger work ID.
					executionID += "/pr/" + ref.Scope + "/" + start.UTC().Format(time.RFC3339Nano)
					ref, err = outcomes.MergedPRWindowReference(mergedPRSHA, args[0], start, end, now)
					if err != nil {
						return err
					}
				}
				if intent.WorkID == "" {
					evidence = append(evidence, ref)
				} else {
					// The merge is linked to the session window, since usage
					// emitted by the harness has no intent execution ID.
					window := intent.Window()
					ref, err = outcomes.MergedPRWindowReference(mergedPRSHA, window.WorkID, window.Start, window.End, at)
					if err != nil {
						return err
					}
					evidence = append(evidence, ref)
				}
			} else if cmd.Flags().Changed("pr-work-start") {
				return fmt.Errorf("--pr-work-start and --pr-work-end require --merged-pr-sha")
			}
			store, closeStore, err := openControlStore(cmd, dbPath)
			if err != nil {
				return err
			}
			defer closeStore()
			env := outcomes.Event(outcomes.Record{ExecutionID: executionID, DecisionID: decisionID, Result: r, Via: outcomes.ViaCLI, Caveat: caveat, AttentionMinutes: attention, Evidence: evidence, At: at})
			env.Association.Work = intent.WorkID
			if env.Correlation.Decision != "" {
				history, err := store.Query(cmd.Context(), sqlite.Filter{Decision: env.Correlation.Decision, Limit: 10_000})
				if err != nil {
					return err
				}
				outcomes.CorrelateDecisionLifecycle(env, history)
			}
			if err := store.Append(cmd.Context(), env); err != nil {
				return err
			}
			return writeControlJSON(cmd, map[string]any{"event_id": env.ID, "execution_id": executionID, "result": r, "assessment": outcomes.ViaCLI.Assessment(), "recorded_via": outcomes.ViaCLI})
		},
	}
	cmd.Flags().StringVar(&result, "result", "", "achieved | partial | not_achieved")
	cmd.Flags().StringVar(&decisionID, "decision-id", "", "decision id this outcome evaluates")
	cmd.Flags().StringVar(&caveat, "caveat", "", "assessment context")
	cmd.Flags().Float64Var(&attentionMinutes, "attention-minutes", 0, "operator-reported active human effort for this execution, in minutes")
	cmd.Flags().StringVar(&mergedPRSHA, "merged-pr-sha", "", "full default-branch merge or squash commit SHA for this work")
	cmd.Flags().StringVar(&prWorkStart, "pr-work-start", "", "inclusive start of PR work within the supplied work ID (RFC3339)")
	cmd.Flags().StringVar(&prWorkEnd, "pr-work-end", "", "exclusive end of PR work within the supplied work ID (RFC3339)")
	cmd.MarkFlagsRequiredTogether("pr-work-start", "pr-work-end")
	cmd.Flags().StringVar(&dbPath, "db", "", "path to events.db")
	intentScope.register(cmd)
	_ = cmd.MarkFlagRequired("result")
	return cmd
}

func newExperimentCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "experiment", Short: "Bounded trials of a routing change"}
	cmd.AddCommand(newExperimentStartCmd(), newExperimentStatusCmd(), newExperimentStopCmd())
	return cmd
}

func newExperimentStartCmd() *cobra.Command {
	var pairs, days int
	var objective, reason string
	var minImprovement float64
	var guardrailArgs []string
	var dbPath string
	cmd := &cobra.Command{
		Use: "start <provider> <baseline-model> <variant-model>", Short: "Explicitly enroll a proxy-backed paired trial", Args: cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			guardrails, err := parseExperimentGuardrails(guardrailArgs)
			if err != nil {
				return err
			}
			store, closeStore, err := openControlStore(cmd, dbPath)
			if err != nil {
				return err
			}
			defer closeStore()
			state, err := experiments.New(store).Start(cmd.Context(), experiments.StartInput{
				Provider: args[0], BaselineModel: args[1], VariantModel: args[2], MaxPairs: pairs,
				Duration:        time.Duration(days) * 24 * time.Hour,
				Fingerprint:     decide.RouteFingerprint(eventschema.Provider(args[0]), args[1], args[2], "proxy"),
				ObjectiveMetric: objective, MinImprovementPct: minImprovement, Guardrails: guardrails,
				Reason: strings.TrimSpace(reason),
			})
			if err != nil {
				return err
			}
			return writeControlJSON(cmd, state)
		},
	}
	cmd.Flags().IntVar(&pairs, "pairs", 10, "matched pairs (1-10)")
	cmd.Flags().IntVar(&days, "days", 14, "maximum duration (1-14 days)")
	cmd.Flags().StringVar(&objective, "objective", "", "primary metric: tokens, plan_quota_tokens, metered_cost_usd, latency_ms, attention_minutes")
	cmd.Flags().Float64Var(&minImprovement, "min-improvement-pct", 0, "required per-pair objective improvement percentage")
	cmd.Flags().StringArrayVar(&guardrailArgs, "guardrail", nil, "guardrail as quality or metric:max-regression-pct (repeatable; include quality)")
	cmd.Flags().StringVar(&reason, "reason", "", "why the trial is started, for the record")
	cmd.Flags().StringVar(&dbPath, "db", "", "path to events.db")
	return cmd
}

func parseExperimentGuardrails(args []string) ([]eventschema.ExperimentGuardrail, error) {
	guardrails := make([]eventschema.ExperimentGuardrail, 0, len(args))
	for _, arg := range args {
		metric, threshold, hasThreshold := strings.Cut(strings.TrimSpace(arg), ":")
		if !hasThreshold {
			if metric != "quality" {
				return nil, fmt.Errorf("guardrail %q must be quality or metric:max-regression-pct", arg)
			}
			guardrails = append(guardrails, eventschema.ExperimentGuardrail{Metric: metric})
			continue
		}
		value, err := strconv.ParseFloat(threshold, 64)
		if err != nil {
			return nil, fmt.Errorf("guardrail %q has an invalid regression threshold", arg)
		}
		guardrails = append(guardrails, eventschema.ExperimentGuardrail{Metric: metric, MaxRegressionPct: value})
	}
	return guardrails, nil
}

func newExperimentStatusCmd() *cobra.Command {
	var dbPath string
	cmd := &cobra.Command{
		Use: "status <experiment-id>", Short: "Show a trial's persisted state", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, closeStore, err := openControlStore(cmd, dbPath)
			if err != nil {
				return err
			}
			defer closeStore()
			manager := experiments.New(store)
			state, ok, err := manager.Status(cmd.Context(), args[0], time.Time{})
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("experiment %q not found", args[0])
			}
			history, err := manager.Events(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return writeControlJSON(cmd, map[string]any{"state": state, "belief": learn.Routing(history, state.Fingerprint, time.Now().UTC())})
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "path to events.db")
	return cmd
}

func newExperimentStopCmd() *cobra.Command {
	var reason, dbPath string
	cmd := &cobra.Command{
		Use: "stop <experiment-id>", Short: "Stop a trial without deleting evidence", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, closeStore, err := openControlStore(cmd, dbPath)
			if err != nil {
				return err
			}
			defer closeStore()
			manager := experiments.New(store)
			if err := manager.Stop(cmd.Context(), args[0], reason, time.Time{}); err != nil {
				return err
			}
			state, _, err := manager.Status(cmd.Context(), args[0], time.Time{})
			if err != nil {
				return err
			}
			history, err := manager.Events(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return writeControlJSON(cmd, map[string]any{"state": state, "belief": learn.Routing(history, state.Fingerprint, time.Now().UTC())})
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "operator stopped", "why the trial was stopped")
	cmd.Flags().StringVar(&dbPath, "db", "", "path to events.db")
	return cmd
}

func openControlStore(cmd *cobra.Command, override string) (*sqlite.Store, func(), error) {
	path, err := resolvePlanDB(override)
	if err != nil {
		return nil, func() {}, err
	}
	if _, err := os.Stat(path); err != nil {
		return nil, func() {}, fmt.Errorf("no event store at %s — run `tokenops init` and start the daemon", path)
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	store, err := sqlite.Open(ctx, path, sqlite.Options{})
	if err != nil {
		return nil, func() {}, err
	}
	return store, func() { _ = store.Close() }, nil
}

func parseCLIOutcome(raw string) (eventschema.OutcomeResult, error) {
	r := eventschema.OutcomeResult(raw)
	switch r {
	case eventschema.OutcomeAchieved, eventschema.OutcomePartial, eventschema.OutcomeNotAchieved:
		return r, nil
	default:
		return eventschema.OutcomeUnknown, fmt.Errorf("--result must be achieved, partial, or not_achieved")
	}
}

func writeControlJSON(cmd *cobra.Command, value any) error {
	enc := json.NewEncoder(cmd.OutOrStdout())
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

// nonNilMap is m, or an empty map, so JSON prints {} rather than null.
func nonNilMap[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return map[K]V{}
	}
	return m
}
