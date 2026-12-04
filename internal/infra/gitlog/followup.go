package gitlog

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MergeFollowup records what fetched default-branch history shows for an
// explicitly named merge. Zero RevertedAt means no matching revert was seen.
type MergeFollowup struct {
	MergedAt   time.Time
	RevertedAt time.Time
}

var exactRevert = regexp.MustCompile(`(?m)^This reverts commit ([0-9a-f]{40}|[0-9a-f]{64})(?:[.,]|$)`)

// FollowMergedPR looks for sha and any subsequent explicit revert on the same
// first-parent history. Prefer the fetched origin branch when it exists.
func FollowMergedPR(ctx context.Context, root, sha string, since, asOf time.Time, window time.Duration) (MergeFollowup, error) {
	if !fullSHA.MatchString(sha) {
		return MergeFollowup{}, nil
	}
	refs := defaultRefs(ctx, root)
	if len(refs) == 0 {
		return MergeFollowup{}, ctx.Err()
	}
	ref := refs[len(refs)-1]
	// Query the merge separately to bound the subsequent first-parent scan.
	merged, err := git(ctx, root, "log", "-1", "--format=%ct%x1f%s", sha, "--")
	if err != nil {
		return MergeFollowup{}, ctx.Err()
	}
	parts := strings.SplitN(merged, "\x1f", 2)
	if len(parts) != 2 || prNumberOf(parts[1]) == 0 {
		return MergeFollowup{}, nil
	}
	at := unixStamp(parts[0])
	if at.IsZero() || at.Before(since.Truncate(time.Second)) || at.After(asOf) {
		return MergeFollowup{}, nil
	}

	// An ancestry path alone can include merged side branches, so confirm
	// membership using first-parent history before crediting a revert.
	out, err := git(ctx, root, "log", "--first-parent", "--since-as-filter=@"+parts[0],
		"--format=%H%x1f%ct%x1f%B%x00", ref, "--")
	if err != nil {
		return MergeFollowup{}, err
	}
	var reverted time.Time
	for record := range strings.SplitSeq(out, "\x00") {
		fields := strings.SplitN(strings.TrimPrefix(record, "\n"), "\x1f", 3)
		if len(fields) != 3 {
			continue
		}
		if fields[0] == sha {
			return MergeFollowup{MergedAt: at, RevertedAt: reverted}, nil
		}
		revertAt := unixStamp(fields[1])
		if revertAt.Before(at) || revertAt.After(asOf) || revertAt.Sub(at) > window {
			continue
		}
		for _, match := range exactRevert.FindAllStringSubmatch(fields[2], -1) {
			if match[1] == sha && (reverted.IsZero() || revertAt.Before(reverted)) {
				reverted = revertAt
			}
		}
	}
	return MergeFollowup{}, nil
}

func unixStamp(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}
