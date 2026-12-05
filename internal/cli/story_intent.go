package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	"go.klarlabs.de/tokenops/internal/capability/reconstruct"
	"go.klarlabs.de/tokenops/internal/capability/sessions"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

type intentScopeFlags struct {
	root, source string
	days         int
}

func (f *intentScopeFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.root, "story-root", "", "transcript root used to find an intent execution")
	cmd.Flags().StringVar(&f.source, "story-source", "auto", "transcript client used to find an intent execution")
	cmd.Flags().IntVar(&f.days, "story-days", 7, "transcript window used to find an intent execution (0 for all)")
}

func (f intentScopeFlags) reference(cmd *cobra.Command, id string, at time.Time) (reconstruct.IntentTask, []eventschema.EvidenceRef, error) {
	if !reconstruct.IsIntentExecution(id) {
		for _, flag := range []string{"story-root", "story-source", "story-days"} {
			if cmd.Flags().Changed(flag) {
				return reconstruct.IntentTask{}, nil, fmt.Errorf("--%s requires an execution ID from 'tokenops story --intent'", flag)
			}
		}
		return reconstruct.IntentTask{}, nil, nil
	}
	if !reconstruct.IntentSource(f.source) {
		return reconstruct.IntentTask{}, nil, fmt.Errorf("--story-source must be auto, claude-code, codex, cursor, opencode, copilot, gemini-cli, or pi")
	}
	win := transcriptWindow(f.root, f.source, f.days, false)
	tasks, readErr := reconstruct.ReadIntent(win, at, 0)
	for _, task := range tasks {
		if task.ExecutionID != id {
			continue
		}
		ref, err := outcomes.SessionWindowReference(task.Window(), at)
		if err != nil {
			return reconstruct.IntentTask{}, nil, err
		}
		return task, []eventschema.EvidenceRef{ref}, nil
	}
	if readErr != nil {
		return reconstruct.IntentTask{}, nil, readErr
	}
	return reconstruct.IntentTask{}, nil, fmt.Errorf("intent execution %q was not found; refresh 'tokenops story --intent' and use the same transcript options", id)
}

func writeIntents(cmd *cobra.Command, win sessions.Window, dbPath string, limit int, jsonOut bool) error {
	if !reconstruct.IntentSource(win.Source) {
		return fmt.Errorf("--intent supports --source auto, claude-code, codex, cursor, opencode, copilot, gemini-cli, and pi")
	}
	tasks, readErr := reconstruct.ReadIntent(win, time.Now(), limit)
	if readErr != nil {
		warnRead(cmd, []string{readErr.Error()})
	}
	path, err := resolvePlanDB(dbPath)
	if err != nil {
		return err
	}
	store, err := openStoreForRead(cmd.Context(), path)
	if err != nil && (dbPath != "" || !errors.Is(err, fs.ErrNotExist)) {
		return err
	}
	if store != nil {
		defer func() { _ = store.Close() }()
	}
	type view struct {
		reconstruct.IntentTask
		Outcome eventschema.OutcomeEvent `json:"outcome"`
	}
	rows := make([]view, 0, len(tasks))
	for _, task := range tasks {
		var events []*eventschema.Envelope
		if store != nil {
			events, err = store.Query(cmd.Context(), sqlite.Filter{Execution: task.ExecutionID, Type: eventschema.EventTypeOutcome})
			if err != nil {
				return err
			}
		}
		rows = append(rows, view{task, task.Assess(events)})
	}
	if jsonOut {
		return writeControlJSON(cmd, rows)
	}
	out := cmd.OutOrStdout()
	if len(rows) == 0 {
		fmt.Fprintln(out, "No coding tasks observed in this window.")
	}
	for _, row := range rows {
		fmt.Fprintf(out, "%s · %s · %s\n", row.Harness, row.Start.Local().Format(time.DateTime), row.ExecutionID)
		if row.Intent.Initial == nil {
			fmt.Fprintln(out, "  Intent: unknown")
		} else {
			fmt.Fprintf(out, "  Intent (%s): %s\n", row.Intent.Initial.Source, row.Intent.Initial.Text)
			for _, revision := range row.Intent.Revisions {
				fmt.Fprintf(out, "  Revision (%s): %s\n", revision.Source, revision.Text)
			}
		}
		if row.Blocker != nil {
			source := intentHarnessName(row.Blocker.Source)
			if row.Blocker.Provider != "" {
				source += " via " + row.Blocker.Provider
			}
			fmt.Fprintf(out, "  Blocker: %s hit a rate limit (%s)\n", source, row.Blocker.ObservedAt.Local().Format(time.DateTime))
		}
		fmt.Fprintf(out, "  Outcome: %s", row.Outcome.Result)
		if row.Outcome.Assessment != "" {
			fmt.Fprintf(out, " (%s)", row.Outcome.Assessment)
		}
		fmt.Fprintln(out)
	}
	return nil
}

// intentHarnessName renders the clients that supply structured blockers.
func intentHarnessName(source string) string {
	switch source {
	case "claude-code":
		return "Claude Code"
	case "codex":
		return "Codex"
	case "opencode":
		return "OpenCode"
	case "copilot":
		return "GitHub Copilot CLI"
	case "gemini-cli":
		return "Gemini CLI"
	case "pi":
		return "Pi"
	default:
		return source
	}
}
