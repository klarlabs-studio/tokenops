package uniteconomics

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/commits"
	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/internal/infra/gitlog"
	"go.klarlabs.de/tokenops/internal/infra/sessiondirs"
)

// PRBatchWindow is an operator-selected interval of shared work, [Start, End).
type PRBatchWindow struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// PRBatch describes shared work on several merges in a single workflow.
type PRBatch struct {
	WorkflowID string            `json:"workflow_id"`
	MergeSHAs  []string          `json:"merge_shas"`
	Windows    []PRBatchWindow   `json:"windows"`
	Repo       string            `json:"-"` // Optional local override; otherwise resolve from recorded sessions.
	Roots      sessiondirs.Roots `json:"-"` // Local session paths from TokenOps configuration.
}

// PRBatchMerge is a merge confirmed in the repository's default-branch history.
type PRBatchMerge struct {
	Number   int       `json:"number"`
	SHA      string    `json:"sha"`
	MergedAt time.Time `json:"merged_at"`
}

// PRBatchReport gives the combined usage across a batch.
type PRBatchReport struct {
	WorkflowID string          `json:"workflow_id"`
	Merges     []PRBatchMerge  `json:"merges"`
	Windows    []PRBatchWindow `json:"windows"`
	Cost       commits.Cost    `json:"shared_usage"`
}

// MeasurePRBatch confirms the nominated merges in local Git before reading
// the workflow's selected windows. The operator supplies the link between
// the windows and the batch.
func MeasurePRBatch(ctx context.Context, repos *gitlog.Repos, turns commits.TurnReader, b PRBatch) (PRBatchReport, error) {
	if strings.TrimSpace(b.WorkflowID) == "" {
		return PRBatchReport{}, errors.New("expected a workflow ID")
	}
	if len(b.Windows) == 0 || len(b.MergeSHAs) < 2 {
		return PRBatchReport{}, errors.New("expected at least one work window and two merge SHAs")
	}
	windows := slices.Clone(b.Windows)
	slices.SortFunc(windows, func(a, b PRBatchWindow) int { return a.Start.Compare(b.Start) })
	for i, w := range windows {
		if w.Start.IsZero() || !w.End.After(w.Start) {
			return PRBatchReport{}, errors.New("each work window must have a start before its end")
		}
		if i > 0 && w.Start.Before(windows[i-1].End) {
			return PRBatchReport{}, errors.New("work windows must not overlap")
		}
	}
	r := PRBatchReport{WorkflowID: b.WorkflowID, Windows: windows}
	inferRepo := b.Repo == ""
	if !inferRepo {
		var err error
		r.Merges, err = confirmBatchMerges(ctx, repos, b.Repo, b.MergeSHAs, windows[0].Start)
		if err != nil {
			return PRBatchReport{}, err
		}
	}
	sessions := make(map[string]bool)
	for _, w := range windows {
		rows, err := turns.SessionTurns(ctx, analytics.Filter{WorkflowID: b.WorkflowID, Since: w.Start, Until: w.End})
		if err != nil {
			return PRBatchReport{}, fmt.Errorf("read batch usage: %w", err)
		}
		for _, t := range rows {
			r.Cost.Add(t)
			if inferRepo {
				sessions[t.SessionID] = t.Source == "codex-jsonl" || sessions[t.SessionID]
			}
		}
	}
	if r.Cost.Turns == 0 {
		return PRBatchReport{}, errors.New("no recorded usage for the workflow in the selected windows")
	}
	if inferRepo {
		root, err := recordedBatchRoot(ctx, repos, b.Roots, sessions, windows[0].Start)
		if err != nil {
			return PRBatchReport{}, err
		}
		r.Merges, err = confirmBatchMerges(ctx, repos, root, b.MergeSHAs, windows[0].Start)
		if err != nil {
			return PRBatchReport{}, err
		}
	}
	return r, nil
}

func recordedBatchRoot(ctx context.Context, repos *gitlog.Repos, roots sessiondirs.Roots, sessions map[string]bool, since time.Time) (string, error) {
	dirs := sessiondirs.Find(roots, since)
	root := ""
	for id, codex := range sessions {
		dir, ok := dirs[id]
		if !ok && codex {
			dir, ok = sessiondirs.FindArchivedCodex(id)
		}
		if !ok {
			return "", errors.New("no recorded working directory for a batch session")
		}
		sessionRoot := repos.Root(ctx, dir.CWD)
		if sessionRoot == "" || (root != "" && root != sessionRoot) {
			return "", errors.New("all batch sessions must resolve to one Git repository")
		}
		root = sessionRoot
	}
	return root, nil
}

func confirmBatchMerges(ctx context.Context, repos *gitlog.Repos, repo string, shas []string, since time.Time) ([]PRBatchMerge, error) {
	root := repos.Root(ctx, repo)
	if root == "" {
		return nil, errors.New("could not resolve the Git repository")
	}
	prs, err := repos.MergedPRs(ctx, root, since)
	if err != nil {
		return nil, fmt.Errorf("read merged pull requests: %w", err)
	}
	bySHA := make(map[string]gitlog.PR, len(prs))
	for _, pr := range prs {
		bySHA[pr.SHA] = pr
	}
	seen := make(map[int]bool, len(shas))
	merges := make([]PRBatchMerge, 0, len(shas))
	for _, sha := range shas {
		ref, err := outcomes.MergedPRReference(sha, since)
		if err != nil {
			return nil, err
		}
		pr, ok := bySHA[ref.Scope]
		if !ok {
			return nil, fmt.Errorf("merge %s is missing from this repository's default-branch PR history since the first work window", ref.Scope)
		}
		if seen[pr.Number] {
			return nil, fmt.Errorf("pull request #%d appears more than once", pr.Number)
		}
		seen[pr.Number] = true
		merges = append(merges, PRBatchMerge{Number: pr.Number, SHA: pr.SHA, MergedAt: pr.MergedAt})
	}
	slices.SortFunc(merges, func(a, b PRBatchMerge) int { return a.MergedAt.Compare(b.MergedAt) })
	return merges, nil
}
