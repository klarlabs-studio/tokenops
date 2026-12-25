package friction

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"time"
)

// The threshold (ADR 0023): a mistake is worth a finding when it repeats
// across sessions and days, not in one bad afternoon.
const (
	// WindowDays is how far back failures are counted, today included.
	WindowDays = 14
	// MinOutsideBusiest is how many failures there must be besides those
	// of the session that has the most.
	MinOutsideBusiest = 5
	MinSessions       = 3
	MinDays           = 3
)

// ParseClass is the class named name.
func ParseClass(name string) (Class, bool) {
	for c := None + 1; c < numClasses; c++ {
		if c.String() == name {
			return c, true
		}
	}
	return None, false
}

// Tool is the kind of tool a call used, as far as the classes tell them
// apart. A tool's name is not kept: an MCP server's can be private.
type Tool uint8

// The tools.
const (
	ToolOther Tool = iota
	ToolBash
	ToolEdit
)

// ToolOf is the kind of the tool called name.
func ToolOf(name string) Tool {
	switch name {
	case bashTool:
		return ToolBash
	case "Edit", "Write", "NotebookEdit":
		return ToolEdit
	}
	return ToolOther
}

// revisions counts how often the detection of a class has changed; a
// class not named is at 1. Counts of different revisions are never added
// or compared.
var revisions = map[Class]int{}

// Revision is the revision of the rules that detect c.
func (c Class) Revision() int { return max(1, revisions[c]) }

// Seen is one tool call: when and where it ran, and how it failed.
type Seen struct {
	// ID is the call's own id. A resumed session repeats the calls before
	// it under the same ids; each is counted once.
	ID      string
	Session string
	// Repo is the repository's name; empty when it is not known.
	Repo  string
	At    time.Time
	Tool  Tool
	Class Class
}

// Day is one UTC day's counts. It holds names of classes and
// repositories, digests of session ids, and numbers.
type Day struct {
	Date string `json:"date"`
	// Revisions are the classes' revisions when the day was counted.
	Revisions map[string]int `json:"revisions"`
	Rows      []Row          `json:"rows"`
	// Models are the day's model turns by model id.
	Models map[string]int `json:"models,omitempty"`
}

// Row is one session's day in one repository.
type Row struct {
	Repo    string `json:"repo,omitempty"`
	Session string `json:"session"`
	// Calls are all tool calls; Bash and Edits are the ones of those tools.
	Calls int `json:"calls"`
	Bash  int `json:"bash,omitempty"`
	Edits int `json:"edits,omitempty"`
	// Failures are the failed calls by class name.
	Failures map[string]int `json:"failures,omitempty"`
}

const dateLayout = "2006-01-02"

// DateOf is the day t is counted under.
func DateOf(t time.Time) string { return t.UTC().Format(dateLayout) }

// SessionDigest stands for a session id in what is stored.
func SessionDigest(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:8])
}

// Days counts the calls per day, repository and session, oldest day first.
func Days(seen []Seen) []Day {
	// The same call in two transcripts belongs to the session that sorts
	// first, so the answer does not depend on the order they were read in.
	owner := map[string]string{}
	for _, s := range seen {
		if o, ok := owner[s.ID]; !ok || s.Session < o {
			owner[s.ID] = s.Session
		}
	}
	type rowKey struct{ date, repo, session string }
	rows := map[rowKey]*Row{}
	counted := map[string]bool{}
	for _, s := range seen {
		if s.ID == "" || counted[s.ID] || owner[s.ID] != s.Session {
			continue
		}
		counted[s.ID] = true
		k := rowKey{DateOf(s.At), s.Repo, s.Session}
		r := rows[k]
		if r == nil {
			r = &Row{Repo: s.Repo, Session: SessionDigest(s.Session)}
			rows[k] = r
		}
		r.Calls++
		switch s.Tool {
		case ToolBash:
			r.Bash++
		case ToolEdit:
			r.Edits++
		case ToolOther:
		}
		if s.Class != None {
			if r.Failures == nil {
				r.Failures = map[string]int{}
			}
			r.Failures[s.Class.String()]++
		}
	}
	byDate := map[string]*Day{}
	for k, r := range rows {
		d := byDate[k.date]
		if d == nil {
			d = &Day{Date: k.date, Revisions: map[string]int{}}
			for c := None + 1; c < numClasses; c++ {
				d.Revisions[c.String()] = c.Revision()
			}
			byDate[k.date] = d
		}
		d.Rows = append(d.Rows, *r)
	}
	out := make([]Day, 0, len(byDate))
	for _, d := range byDate {
		sort.Slice(d.Rows, func(i, j int) bool {
			a, b := d.Rows[i], d.Rows[j]
			return a.Repo < b.Repo || a.Repo == b.Repo && a.Session < b.Session
		})
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

// Count is how often one class failed in the window.
type Count struct {
	Class Class
	// Repo is the repository of a class counted per repository; empty for
	// one counted for the whole machine.
	Repo string
	// Failures, in Sessions sessions on Days days, of which
	// OutsideBusiest are not in the session with the most.
	Failures, Sessions, Days, OutsideBusiest int
	// Calls are the calls that could have failed so: of the class's tool,
	// on the days its failures are counted.
	Calls int
	// Repositories splits a machine count; failures in no known
	// repository are under "".
	Repositories map[string]int
	// Qualifies is whether the count passes the threshold.
	Qualifies bool
}

// PerRepository reports whether c is counted per repository: a permission
// rule is a repository's own, every other class a habit of the agent, the
// shell or the machine.
func (c Class) PerRepository() bool { return c == DeniedByRule }

// maxKey is the longest key a finding may have.
const maxKey = 128

// Key names the count across readings: its class and, for one counted per
// repository, owner:name. It holds no figure.
func (c Count) Key() string {
	k := "friction:" + c.Class.String()
	if c.Class.PerRepository() {
		k += ":" + strings.ToLower(strings.ReplaceAll(c.Repo, "/", ":"))
	}
	if len(k) > maxKey {
		sum := sha256.Sum256([]byte(k))
		k = k[:maxKey-9] + "-" + hex.EncodeToString(sum[:4])
	}
	return k
}

// Report is the window's counts, most failures first.
type Report struct {
	// From and To are the window's first and last day.
	From, To string
	Counts   []Count
}

// Compute counts the window that ends at now. A day whose class was
// counted by other rules than today's is left out for that class.
func Compute(days []Day, now time.Time) Report {
	out := Report{From: DateOf(now.AddDate(0, 0, 1-WindowDays)), To: DateOf(now)}
	for c := None + 1; c < numClasses; c++ {
		out.Counts = append(out.Counts, countClass(days, c, out.From, out.To)...)
	}
	sort.SliceStable(out.Counts, func(i, j int) bool { return out.Counts[i].Failures > out.Counts[j].Failures })
	return out
}

// tally is one count while it is being made.
type tally struct {
	count    Count
	sessions map[string]int
	days     map[string]bool
}

func countClass(days []Day, c Class, from, to string) []Count {
	name := c.String()
	tallies := map[string]*tally{}
	for _, d := range days {
		if d.Date < from || d.Date > to || d.Revisions[name] != c.Revision() {
			continue
		}
		for _, r := range d.Rows {
			repo := ""
			if c.PerRepository() {
				repo = r.Repo
			}
			t := tallies[repo]
			if t == nil {
				t = &tally{count: Count{Class: c, Repo: repo, Repositories: map[string]int{}},
					sessions: map[string]int{}, days: map[string]bool{}}
				tallies[repo] = t
			}
			t.count.Calls += callsOf(c, r)
			if n := r.Failures[name]; n > 0 {
				t.count.Failures += n
				t.count.Repositories[r.Repo] += n
				t.sessions[r.Session] += n
				t.days[d.Date] = true
			}
		}
	}
	repos := make([]string, 0, len(tallies))
	for repo := range tallies {
		repos = append(repos, repo)
	}
	sort.Strings(repos)
	var out []Count
	for _, repo := range repos {
		if t := tallies[repo]; t.count.Failures > 0 {
			out = append(out, t.finish())
		}
	}
	return out
}

func (t *tally) finish() Count {
	c := t.count
	c.Sessions, c.Days = len(t.sessions), len(t.days)
	busiest := 0
	for _, n := range t.sessions {
		busiest = max(busiest, n)
	}
	c.OutsideBusiest = c.Failures - busiest
	c.Qualifies = c.Class.Reportable() && (!c.Class.PerRepository() || c.Repo != "") &&
		c.OutsideBusiest >= MinOutsideBusiest && c.Sessions >= MinSessions && c.Days >= MinDays
	return c
}

// callsOf is how many of r's calls could have failed with c.
func callsOf(c Class, r Row) int {
	switch c {
	case EditBeforeRead, EditTextNotFound:
		return r.Edits
	case InvalidToolArguments, ToolTimeout, Unknown:
		return r.Calls
	default:
		return r.Bash
	}
}
