package cli

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/capability/spending"
	"go.klarlabs.de/tokenops/internal/capability/uniteconomics"
	"go.klarlabs.de/tokenops/internal/infra/gitlog"
	"go.klarlabs.de/tokenops/internal/infra/sessiondirs"
)

func newSpendPRBatchCmd(rf *rootFlags) *cobra.Command {
	var dbPath, repo string
	var shas, windows []string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "pr-batch <workflow-id>",
		Short: "Measure shared usage for several merged PRs in one workflow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			batch := uniteconomics.PRBatch{WorkflowID: args[0], Repo: repo, MergeSHAs: shas}
			for _, window := range windows {
				start, end, ok := strings.Cut(window, "/")
				from, fromErr := time.Parse(time.RFC3339Nano, start)
				to, toErr := time.Parse(time.RFC3339Nano, end)
				if !ok || fromErr != nil || toErr != nil {
					return fmt.Errorf("--window must contain RFC3339 timestamps in start/end format")
				}
				batch.Windows = append(batch.Windows, uniteconomics.PRBatchWindow{Start: from.UTC(), End: to.UTC()})
			}
			cfg, err := loadConfig(rf)
			if err != nil {
				return err
			}
			batch.Roots = sessiondirs.ConfiguredRoots(cfg.VendorUsage)
			path, err := resolveStorageReadPath(dbPath, cfg.Storage.Path)
			if err != nil {
				return err
			}
			store, err := openStoreForRead(cmd.Context(), path)
			if err != nil {
				return fmt.Errorf("open event store: %w", err)
			}
			defer func() { _ = store.Close() }()
			eng, err := buildSpendEngine(cfg)
			if err != nil {
				return err
			}
			r, err := uniteconomics.MeasurePRBatch(cmd.Context(), gitlog.NewRepos(), spending.NewAggregator(store, eng), batch)
			if err != nil {
				return err
			}
			if jsonOut {
				return writeControlJSON(cmd, r)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintln(out, "Merged PR batch")
			for _, pr := range r.Merges {
				fmt.Fprintf(out, "  #%d  %.12s  %s\n", pr.Number, pr.SHA, pr.MergedAt.Format(time.RFC3339))
			}
			fmt.Fprintf(out, "\nShared usage across %d work windows\n", len(r.Windows))
			fmt.Fprintf(out, "  %d turns · %d tokens · $%.2f API-equivalent · $%.2f recorded cost\n",
				r.Cost.Turns, r.Cost.Tokens, r.Cost.APIEquivalentUSD, r.Cost.CostUSD)
			if r.Cost.UnpricedTurns > 0 {
				fmt.Fprintf(out, "  %d turns have unknown prices\n", r.Cost.UnpricedTurns)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&repo, "repo", "", "Git checkout that contains the merges (defaults to the sessions' recorded repository)")
	cmd.Flags().StringArrayVar(&shas, "merge", nil, "full merge commit SHA (repeat for each PR)")
	cmd.Flags().StringArrayVar(&windows, "window", nil, "inclusive start/exclusive end as RFC3339 timestamps separated by / (repeat for each work window)")
	cmd.Flags().StringVar(&dbPath, "db", "", "path to events.db (defaults to config.storage.path)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON")
	_ = cmd.MarkFlagRequired("merge")
	_ = cmd.MarkFlagRequired("window")
	return cmd
}
