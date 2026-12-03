package gitlog

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestFollowMergedPRUsesExactDefaultBranchHistory(t *testing.T) {
	isolateGit(t)
	ctx := context.Background()
	at := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	const me = "me@example.com"
	repo := newRepo(t, me)
	commit(t, repo, me, "base", at)
	commit(t, repo, me, "feat: merged (#123)", at.Add(time.Hour))
	sha := run(t, repo, nil, "rev-parse", "HEAD")
	commit(t, repo, me, "another change (#124)", at.Add(2*time.Hour))
	run(t, repo, nil, "branch", "side")
	commit(t, repo, me, "only local\n\nThis reverts commit "+sha+".", at.Add(3*time.Hour))
	run(t, repo, nil, "update-ref", "refs/remotes/origin/main", "side")
	run(t, repo, nil, "checkout", "-q", "side")
	commit(t, repo, me, "prefix only\n\nThis reverts commit "+sha[:12]+".", at.Add(3*time.Hour))
	commit(t, repo, "other@example.com", "revert\n\nThis reverts commit "+sha+".", at.Add(5*time.Hour))
	revert := run(t, repo, nil, "rev-parse", "HEAD")
	run(t, repo, nil, "update-ref", "refs/remotes/origin/main", "side~1")
	check := func(target string, asOf time.Time, window time.Duration, wantMerge, wantRevert time.Time) {
		t.Helper()
		got, err := FollowMergedPR(ctx, repo, target, at, asOf, window)
		if err != nil || !got.MergedAt.Equal(wantMerge) || !got.RevertedAt.Equal(wantRevert) {
			t.Fatalf("followup = %+v, %v; want merge %v and revert %v", got, err, wantMerge, wantRevert)
		}
	}
	check(sha, at.Add(6*time.Hour), 5*time.Hour, at.Add(time.Hour), time.Time{})
	run(t, repo, nil, "update-ref", "refs/remotes/origin/main", revert)
	check(sha, at.Add(6*time.Hour), 5*time.Hour, at.Add(time.Hour), at.Add(5*time.Hour))
	check(sha, at.Add(4*time.Hour), 5*time.Hour, at.Add(time.Hour), time.Time{})
	check(sha, at.Add(6*time.Hour), 3*time.Hour, at.Add(time.Hour), time.Time{})
	run(t, repo, nil, "checkout", "-q", "-b", "unmerged")
	commit(t, repo, me, "side branch only (#125)", at.Add(6*time.Hour))
	check(run(t, repo, nil, "rev-parse", "HEAD"), at.Add(7*time.Hour), 5*time.Hour, time.Time{}, time.Time{})
}

func TestGitHubOrigin(t *testing.T) {
	for remote, want := range map[string]string{
		"https://github.com/acme/app.git":               "acme/app",
		"https://ignored@github.com/acme/app?ignored=1": "acme/app",
		"git@github.com:acme/app.git":                   "acme/app",
		"ssh://git@github.com/acme/app.git":             "acme/app",
		"https://git.other.test/acme/app.git":           "",
		"git@github.com.other.test:acme/app.git":        "",
		"https://github.com/acme/team/app.git":          "",
		"https://github.com/acme/..":                    "",
		"acme/app":                                      "",
	} {
		if got := githubOrigin(remote); got != want {
			t.Errorf("githubOrigin(%q) = %q, want %q", remote, got, want)
		}
	}
}

func TestGitHubCheckRuns(t *testing.T) {
	const head = "0000000000000000000000000000000000000001"
	from := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	through := from.Add(3 * time.Hour)
	run := func(sha, status, conclusion, completed string) string {
		return fmt.Sprintf(`{"head_sha":%q,"status":%q,"conclusion":%q,"completed_at":%s}`, sha, status, conclusion, completed)
	}
	success := run(head, "completed", "success", `"2026-09-01T01:00:00Z"`)
	for _, tc := range []struct {
		wants         CheckState
		first, second string
	}{
		{ChecksUnobserved, "", ""},
		{ChecksPassed, success, run("different", "completed", "failure", `"2026-09-01T01:00:00Z"`)},
		{ChecksPassed, success, run(head, "completed", "failure", `"2026-08-31T23:59:59Z"`)},
		{ChecksPassed, success, run(head, "completed", "failure", `"2026-09-01T03:00:01Z"`)},
		{ChecksFailed, success, run(head, "completed", "failure", `"2026-09-01T02:00:00Z"`)},
		{ChecksIncomplete, success, run(head, "queued", "", "null")},
		{ChecksIncomplete, success, run(head, "completed", "cancelled", `"2026-09-01T02:00:00Z"`)},
	} {
		raw := fmt.Appendf(nil, `[{"check_runs":[%s]},{"check_runs":[%s]}]`, tc.first, tc.second)
		got, err := readCheckRuns(raw, head, from, through)
		if err != nil || got != tc.wants {
			t.Errorf("readCheckRuns(%s) = %s, %v; want %s", raw, got, err, tc.wants)
		}
	}
	if got, err := readCheckRuns([]byte(`[{"items":[]}]`), head, from, through); got != ChecksUnavailable || err == nil {
		t.Errorf("unexpected response = %q, %v", got, err)
	}
}
