package gitlog

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var (
	githubRepo = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_.-]{1,100}$`)
	fullSHA    = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
)

// OriginGitHubRepo returns the owner and repository only for a GitHub.com
// origin. Credentials, URL parameters and fragments are never used.
func OriginGitHubRepo(ctx context.Context, root string) string {
	raw, err := git(ctx, root, "config", "--get", "remote.origin.url")
	if err != nil {
		return ""
	}
	return githubOrigin(raw)
}

func githubOrigin(raw string) string {
	if path, ok := strings.CutPrefix(raw, "git@github.com:"); ok {
		raw = path
	} else {
		u, err := url.Parse(raw)
		if err != nil || !strings.EqualFold(u.Host, "github.com") || (u.Scheme != "https" && u.Scheme != "ssh") {
			return ""
		}
		raw = strings.TrimPrefix(u.EscapedPath(), "/")
	}
	repo := strings.TrimSuffix(strings.TrimSuffix(raw, "/"), ".git")
	_, name, _ := strings.Cut(repo, "/")
	if !githubRepo.MatchString(repo) || name == "." || name == ".." {
		return ""
	}
	return repo
}

// CheckState summarizes GitHub check runs observed within the
// requested window. It says nothing about commit statuses or required checks.
type CheckState string

const (
	ChecksUnavailable CheckState = "unavailable"
	ChecksUnobserved  CheckState = "not_observed"
	ChecksPassed      CheckState = "passed"
	ChecksFailed      CheckState = "failed"
	ChecksIncomplete  CheckState = "incomplete"
)

type checkRun struct {
	HeadSHA     string    `json:"head_sha"`
	Status      string    `json:"status"`
	Conclusion  string    `json:"conclusion"`
	StartedAt   time.Time `json:"started_at"`
	CompletedAt time.Time `json:"completed_at"`
}

// GitHubChecks reads check runs through an explicitly requested, read-only
// GitHub CLI call. It uses gh's authentication and surfaces no command output.
func GitHubChecks(ctx context.Context, repo, sha string, from, through time.Time) (CheckState, error) {
	if !githubRepo.MatchString(repo) || !fullSHA.MatchString(sha) {
		return ChecksUnavailable, errors.New("invalid GitHub repository or commit")
	}
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	endpoint := "repos/" + repo + "/commits/" + sha + "/check-runs?filter=all&per_page=100"
	cmd := exec.CommandContext(ctx, "gh", "api", "--hostname", "github.com", "--method", "GET",
		"--paginate", "--slurp", endpoint) //nolint:gosec // validated path and fixed host, method and endpoint
	out, err := cmd.Output()
	if err != nil {
		return ChecksUnavailable, errors.New("could not read GitHub check runs through gh")
	}
	return readCheckRuns(out, sha, from, through)
}

func readCheckRuns(data []byte, sha string, from, through time.Time) (CheckState, error) {
	var pages []struct {
		Runs []checkRun `json:"check_runs"`
	}
	if err := json.Unmarshal(data, &pages); err != nil || len(pages) == 0 {
		return ChecksUnavailable, errors.New("unexpected GitHub check runs response")
	}
	success, incomplete := false, false
	for _, page := range pages {
		if page.Runs == nil {
			return ChecksUnavailable, errors.New("missing check runs in GitHub response")
		}
		for _, run := range page.Runs {
			if run.HeadSHA != sha {
				continue
			}
			if run.Status != "completed" {
				incomplete = incomplete || run.StartedAt.IsZero() || !run.StartedAt.After(through)
				continue
			}
			if run.CompletedAt.IsZero() || run.CompletedAt.Before(from) || run.CompletedAt.After(through) {
				continue
			}
			switch run.Conclusion {
			case "failure", "timed_out":
				return ChecksFailed, nil
			case "success":
				success = true
			case "neutral", "skipped":
			default:
				incomplete = true
			}
		}
	}
	switch {
	case incomplete:
		return ChecksIncomplete, nil
	case success:
		return ChecksPassed, nil
	default:
		return ChecksUnobserved, nil
	}
}
