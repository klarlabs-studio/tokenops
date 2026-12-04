package coach

import (
	"context"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/commits"
	"go.klarlabs.de/tokenops/internal/infra/gitlog"
	"go.klarlabs.de/tokenops/internal/infra/moveverify"
	"go.klarlabs.de/tokenops/internal/infra/sessiondirs"
)

// MoveTaskOptions bounds delayed evidence to the report's observation time.
type MoveTaskOptions struct {
	Now          time.Time
	GitHubChecks bool
}

// MoveTaskFollowup records independently sourced delayed signals for the
// exact merge commit. A missing revert can still reflect unfetched history.
type MoveTaskFollowup struct {
	MergeSHA   string            `json:"merge_sha"`
	MergedAt   *time.Time        `json:"merged_at,omitempty"`
	Revert     string            `json:"revert"`
	RevertedAt *time.Time        `json:"reverted_at,omitempty"`
	Checks     gitlog.CheckState `json:"github_checks,omitempty"`
}

func (opts MoveTaskOptions) reader() func(context.Context, moveverify.SessionFile, string, time.Time) *MoveTaskFollowup {
	repos := gitlog.NewRepos()
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	return func(ctx context.Context, session moveverify.SessionFile, sha string, assigned time.Time) *MoveTaskFollowup {
		f := &MoveTaskFollowup{MergeSHA: sha, Revert: "unavailable"}
		if opts.GitHubChecks {
			f.Checks = gitlog.ChecksUnavailable
		}
		if session.Transcript == "" {
			return f
		}
		id, dir, ok := sessiondirs.ClaudeTranscript(session.Transcript)
		if !ok || id != session.Session {
			return f
		}
		root := repos.Root(ctx, dir.CWD)
		if root == "" {
			return f
		}
		history, err := gitlog.FollowMergedPR(ctx, root, sha, assigned, now, commits.RevertWindow)
		if err != nil || history.MergedAt.IsZero() {
			return f
		}
		f.MergedAt = &history.MergedAt
		f.Revert = "not_observed"
		if !history.RevertedAt.IsZero() {
			f.Revert, f.RevertedAt = "observed", &history.RevertedAt
		}
		if opts.GitHubChecks {
			if repo := gitlog.OriginGitHubRepo(ctx, root); repo != "" {
				end := history.MergedAt.Add(commits.RevertWindow)
				if now.Before(end) {
					end = now
				}
				f.Checks, _ = gitlog.GitHubChecks(ctx, repo, sha, history.MergedAt, end)
			}
		}
		return f
	}
}
