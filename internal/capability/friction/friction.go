// Package friction keeps the counts of the mistakes agents repeat
// (ADR 0023): per day, repository and session, how many tool calls ran
// and how many failed in each class. The daemon's session analysis hands
// it the records it read; no transcript is read for it but the first lines
// of a session whose repository is not known yet.
//
// The counts stay on this machine. They name repositories, so nothing
// that sends data elsewhere (the team upload, the OpenTelemetry export)
// may import this package; internal/archlint holds that.
package friction

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/findings"
	"go.klarlabs.de/tokenops/internal/claudehome"
	domain "go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
	"go.klarlabs.de/tokenops/internal/contexts/governance/agentdx"
	"go.klarlabs.de/tokenops/internal/infra/gitlog"
	"go.klarlabs.de/tokenops/internal/infra/jsonfile"
	"go.klarlabs.de/tokenops/internal/infra/sessiondirs"
)

const (
	// file names the day rows under the cache directory.
	file = "friction-days.json"
	// format is the file's layout; one of another layout is started again.
	format = 1
	// keepDays is how long a day is kept. Claude Code deletes transcripts
	// after a month, and a fix is judged on the weeks around it.
	keepDays = 90
)

type stored struct {
	Format int          `json:"format"`
	Days   []domain.Day `json:"days"`
}

// Counter counts what the session analysis reads into the day rows.
type Counter struct {
	dir string
	// repoOf names the repository a session ran in, "" when unknown.
	repoOf func(ctx context.Context, session string) string
}

// NewCounter keeps its rows under dir.
func NewCounter(dir string) *Counter {
	return &Counter{dir: dir, repoOf: sessionRepo(claudehome.Join("projects"), gitlog.NewRepos())}
}

// Observe returns what to hand the records of the readDays before now to.
// done is told how many counts pass the threshold and how long counting
// took, or why the rows were not stored.
func (c *Counter) Observe(ctx context.Context, now time.Time, readDays int, done func(over int, took time.Duration, err error)) func(recs []agentdx.Record, unread []string) {
	return func(recs []agentdx.Record, unread []string) {
		start := time.Now()
		r, err := c.count(ctx, recs, unread, now, readDays)
		over := 0
		for _, x := range r.Counts {
			if x.Qualifies {
				over++
			}
		}
		done(over, time.Since(start), err)
	}
}

func (c *Counter) count(ctx context.Context, recs []agentdx.Record, unread []string, now time.Time, readDays int) (domain.Report, error) {
	days, err := Read(c.dir)
	if err != nil {
		return domain.Report{}, err
	}
	// The read begins within a day, whose rows would hold a part of it.
	from := domain.DateOf(now.AddDate(0, 0, 1-readDays))
	fresh := domain.Days(c.seen(ctx, recs, from, days))
	addModels(fresh, recs)
	keepUnread(days, fresh, unread)
	days = merge(days, fresh, domain.DateOf(now.AddDate(0, 0, -keepDays)))
	b, err := json.Marshal(stored{Format: format, Days: days})
	if err != nil {
		return domain.Report{}, err
	}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return domain.Report{}, err
	}
	if err := jsonfile.WriteAtomic(filepath.Join(c.dir, file), b, 0o600); err != nil {
		return domain.Report{}, err
	}
	return domain.Compute(days, now), nil
}

// seen are the Claude Code tool calls in recs from the day from on. The
// other clients' failures are not covered.
func (c *Counter) seen(ctx context.Context, recs []agentdx.Record, from string, known []domain.Day) []domain.Seen {
	failures := map[string]domain.Class{}
	for _, r := range recs {
		if r.Harness == agentdx.SourceClaudeCode && r.Kind == agentdx.KindToolResult && r.Failure != domain.None {
			failures[r.CallID] = r.Failure
		}
	}
	// A session keeps the repository it was first found in: its folder, a
	// worktree say, may be gone by the next read.
	repos := map[string]string{}
	for _, d := range known {
		for _, r := range d.Rows {
			if r.Repo != "" {
				repos[r.Session] = r.Repo
			}
		}
	}
	repo := func(session string) string {
		digest := domain.SessionDigest(session)
		name, ok := repos[digest]
		if !ok {
			name = c.repoOf(ctx, session)
			repos[digest] = name
		}
		return name
	}
	var out []domain.Seen
	for _, r := range recs {
		if r.Harness != agentdx.SourceClaudeCode || r.Kind != agentdx.KindToolUse || r.CallID == "" || domain.DateOf(r.At) < from {
			continue
		}
		// A subagent's calls are its session's.
		session, _, _ := strings.Cut(r.SessionID, "/")
		out = append(out, domain.Seen{ID: r.CallID, Session: session, Repo: repo(session), At: r.At,
			Tool: domain.ToolOf(r.ToolName), Class: failures[r.CallID]})
	}
	return out
}

// addModels counts the days' model turns, so a result can name a change of
// model.
func addModels(days []domain.Day, recs []agentdx.Record) {
	at := map[string]int{}
	for i := range days {
		at[days[i].Date] = i
	}
	counted := map[string]bool{}
	for _, r := range recs {
		if r.Harness != agentdx.SourceClaudeCode || r.Kind != agentdx.KindAssistantTurn || r.Model == "" || counted[r.RequestID] {
			continue
		}
		if r.RequestID != "" {
			counted[r.RequestID] = true
		}
		i, ok := at[domain.DateOf(r.At)]
		if !ok {
			continue
		}
		if days[i].Models == nil {
			days[i].Models = map[string]int{}
		}
		days[i].Models[r.Model]++
	}
}

// keepUnread puts back into fresh the old rows of the sessions with a
// transcript that could not be read, where they hold more calls than this
// read found: their counts are missing from it, not gone.
func keepUnread(old, fresh []domain.Day, unread []string) {
	missing := map[string]bool{}
	for _, path := range unread {
		missing[domain.SessionDigest(transcriptSession(path))] = true
	}
	if len(missing) == 0 {
		return
	}
	before := map[string]domain.Day{}
	for _, d := range old {
		before[d.Date] = d
	}
	for i := range fresh {
		d := &fresh[i]
		was, ok := before[d.Date]
		if !ok || !maps.Equal(was.Revisions, d.Revisions) {
			continue
		}
		for _, r := range was.Rows {
			if !missing[r.Session] {
				continue
			}
			at := slices.IndexFunc(d.Rows, func(x domain.Row) bool { return x.Session == r.Session })
			switch {
			case at < 0:
				d.Rows = append(d.Rows, r)
			case d.Rows[at].Calls < r.Calls:
				d.Rows[at] = r
			}
		}
	}
}

// transcriptSession is the session a transcript belongs to: a subagent's
// is <project>/<session>/subagents/agent-<id>.jsonl.
func transcriptSession(path string) string {
	if dir := filepath.Dir(path); filepath.Base(dir) == "subagents" {
		return filepath.Base(filepath.Dir(dir))
	}
	return strings.TrimSuffix(filepath.Base(path), ".jsonl")
}

// merge replaces the days counted again and drops those before oldest. A
// day the read found nothing on stays: its transcripts may be gone.
func merge(old, fresh []domain.Day, oldest string) []domain.Day {
	again := map[string]bool{}
	for _, d := range fresh {
		again[d.Date] = true
	}
	out := make([]domain.Day, 0, len(old)+len(fresh))
	for _, d := range old {
		if !again[d.Date] && d.Date >= oldest {
			out = append(out, d)
		}
	}
	// Fresh days can lie between old ones; nothing reads them in order.
	return append(out, fresh...)
}

// Read reads the day rows under dir; none when nothing was counted yet.
func Read(dir string) ([]domain.Day, error) {
	b, err := os.ReadFile(filepath.Join(dir, file)) //nolint:gosec // TokenOps' own cache directory
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s stored
	// Derived counts: a file that does not read is counted again.
	if json.Unmarshal(b, &s) != nil || s.Format != format {
		return nil, nil
	}
	return s.Days, nil
}

// Report counts the window ending at now from the rows under dir.
func Report(dir string, now time.Time) (domain.Report, error) {
	days, err := Read(dir)
	if err != nil {
		return domain.Report{}, err
	}
	return domain.Compute(days, now), nil
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// sessionRepo names the repository a Claude Code session under root ran
// in: owner/name from its remote, which every worktree of it shares, or
// else its folder's name.
func sessionRepo(root string, repos *gitlog.Repos) func(context.Context, string) string {
	return func(ctx context.Context, session string) string {
		if session == "" || unsafeName.MatchString(session) {
			return ""
		}
		files, err := filepath.Glob(filepath.Join(root, "*", session+".jsonl"))
		if err != nil {
			return ""
		}
		for _, f := range files {
			_, d, ok := sessiondirs.ClaudeTranscript(f)
			if !ok {
				continue
			}
			if name := repoName(ctx, repos, d.CWD); name != "" {
				return name
			}
		}
		return ""
	}
}

// repoName names the repository dir is in, "" when it is in none.
func repoName(ctx context.Context, repos *gitlog.Repos, dir string) string {
	top := repos.Root(ctx, dir)
	if top == "" {
		return ""
	}
	if owner, name, ok := strings.Cut(repos.OriginName(ctx, top), "/"); ok {
		return clean(owner) + "/" + clean(name)
	}
	return clean(filepath.Base(top))
}

// ForAgent is r for an agent working in dir to read: it names no other
// repository than dir's own (findings.Report.ForAgent).
func ForAgent(ctx context.Context, r findings.Report, dir string) findings.Report {
	return r.ForAgent(func() string {
		if dir == "" {
			return ""
		}
		return repoName(ctx, gitlog.NewRepos(), dir)
	})
}

func clean(name string) string { return unsafeName.ReplaceAllString(name, "-") }
