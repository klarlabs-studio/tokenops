package findings

import (
	"fmt"
	"sort"
	"strings"

	"go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
)

// frictionSchema names the shape of Friction for the programs that read it.
const frictionSchema = "tokenops.friction/v1"

// The scopes of a friction finding.
const (
	scopeMachine    = "machine"
	scopeRepository = "repository"
)

// Friction is a repeated mistake in numbers. The finding's key names it
// across readings; key and window.to together name one reading.
type Friction struct {
	Schema string `json:"schema"`
	Class  string `json:"class"`
	// Scope is machine, or repository for a permission rule's denials.
	Scope string `json:"scope"`
	// Client is the only client whose sessions are counted; the others are
	// not covered, which is not the same as none.
	Client string         `json:"client"`
	Window FrictionWindow `json:"window"`
	// Failures happened in Sessions sessions on Days days, among Calls
	// calls of the tool that can fail so.
	Failures int `json:"failures"`
	Sessions int `json:"sessions"`
	Days     int `json:"days"`
	Calls    int `json:"calls"`
	// RepositoryCount is how many repositories they ran in. Repositories
	// splits them, most first; empty when an agent reads the finding.
	RepositoryCount int                  `json:"repository_count"`
	Repositories    []FrictionRepository `json:"repositories"`
	// FailuresInUnknownRepository ran in a folder that is in no
	// repository, or was gone when it was looked up.
	FailuresInUnknownRepository int          `json:"failures_in_unknown_repository,omitempty"`
	Fix                         friction.Fix `json:"fix"`
}

// FrictionWindow is the first and last day counted, UTC.
type FrictionWindow struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// FrictionRepository is one repository's share.
type FrictionRepository struct {
	Name     string `json:"name"`
	Failures int    `json:"failures"`
}

// frictionTitles say what went wrong, before "N times in M days".
var frictionTitles = map[friction.Class]string{
	friction.UnquotedOptionPattern: "Agents left a pattern in an option unquoted",
	friction.DeniedByRule:          "Agents tried a command that a rule denies",
	friction.MissingGNUTool:        "Agents called a GNU tool this Mac does not have",
	friction.BlockedWait:           "Agents tried to wait with a blocked sleep",
	friction.EditBeforeRead:        "Agents edited a file they had not read since it changed",
	friction.InvalidToolArguments:  "Agents called a tool with the wrong arguments",
	friction.UnsplitVariable:       "Agents ran a command from a variable zsh does not split",
}

// frictionFinding is the repeated mistake with the most failures among
// those that pass the threshold and are promoted: one at a time.
func frictionFinding(r *friction.Report, promoted func(friction.Class) bool) []Finding {
	if r == nil {
		return nil
	}
	for _, c := range r.Counts { // most failures first
		if c.Qualifies && promoted(c.Class) {
			return []Finding{wordFriction(c, FrictionWindow{From: r.From, To: r.To})}
		}
	}
	return nil
}

func wordFriction(c friction.Count, w FrictionWindow) Finding {
	d := Friction{Schema: frictionSchema, Class: c.Class.String(), Scope: scopeMachine, Client: "claude-code", Window: w,
		Failures: c.Failures, Sessions: c.Sessions, Days: c.Days, Calls: c.Calls,
		Repositories: []FrictionRepository{}, Fix: c.Class.Fix()}
	if c.Class.PerRepository() {
		d.Scope = scopeRepository
	}
	for name, n := range c.Repositories {
		if name == "" {
			d.FailuresInUnknownRepository = n
			continue
		}
		d.Repositories = append(d.Repositories, FrictionRepository{Name: name, Failures: n})
	}
	d.RepositoryCount = len(d.Repositories)
	sort.Slice(d.Repositories, func(i, j int) bool {
		a, b := d.Repositories[i], d.Repositories[j]
		return a.Failures > b.Failures || a.Failures == b.Failures && a.Name < b.Name
	})
	return d.finding(c.Key(), frictionTitles[c.Class], c.Repo)
}

// finding words d. where names the repository of a denial.
func (d Friction) finding(key, title, where string) Finding {
	evidence := []string{fmt.Sprintf("%d sessions on %d days", d.Sessions, d.Days)}
	switch {
	case d.Scope == scopeRepository:
		title += " in " + where
	case d.RepositoryCount == 1:
		evidence = append(evidence, "in one repository")
	case d.RepositoryCount > 1:
		evidence = append(evidence, fmt.Sprintf("in %d repositories", d.RepositoryCount))
	}
	if d.Calls > 0 {
		evidence = append(evidence, fmt.Sprintf("%.1f per 1,000 calls", 1000*float64(d.Failures)/float64(d.Calls)))
	}
	return Finding{
		Key: key, Kind: KindFriction, Level: LevelInfo,
		Title:    fmt.Sprintf("%s %d times in %d days", title, d.Failures, friction.WindowDays),
		Evidence: strings.Join(evidence, ", ") + ". Counted in Claude Code only; other clients are not covered",
		Action:   d.Fix.Text,
		Friction: &d,
	}
}

// ForAgent is r for an agent to read. What an agent reads goes to its
// model provider, so a friction finding then says how many repositories
// it concerns and not which; a denial in the agent's own repository, which
// own names, keeps that name. own is asked only when there is such a
// denial. r is not changed.
func (r Report) ForAgent(own func() string) Report {
	out := r
	out.Findings = make([]Finding, 0, len(r.Findings))
	for _, f := range r.Findings {
		if f.Kind != KindFriction {
			out.Findings = append(out.Findings, f)
			continue
		}
		if f.Friction == nil {
			continue
		}
		d := *f.Friction
		if d.Scope == scopeRepository && len(d.Repositories) == 1 && strings.EqualFold(d.Repositories[0].Name, own()) {
			out.Findings = append(out.Findings, f)
			continue
		}
		d.Repositories = []FrictionRepository{}
		out.Findings = append(out.Findings, d.finding("friction:"+d.Class, titleOf(d.Class), "one repository"))
	}
	return out
}

func titleOf(class string) string {
	for c, title := range frictionTitles {
		if c.String() == class {
			return title
		}
	}
	return "Agents repeated a mistake"
}
