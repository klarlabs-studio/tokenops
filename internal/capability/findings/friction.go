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
	// Repositories splits the failures, most first.
	Repositories []FrictionRepository `json:"repositories"`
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
	friction.DeniedByRule:          "Agents ran a command that a rule denies",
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
	d := &Friction{Schema: frictionSchema, Class: c.Class.String(), Scope: scopeMachine, Client: "claude-code", Window: w,
		Failures: c.Failures, Sessions: c.Sessions, Days: c.Days, Calls: c.Calls,
		Repositories: []FrictionRepository{}, Fix: c.Class.Fix()}
	for name, n := range c.Repositories {
		if name == "" {
			d.FailuresInUnknownRepository = n
			continue
		}
		d.Repositories = append(d.Repositories, FrictionRepository{Name: name, Failures: n})
	}
	sort.Slice(d.Repositories, func(i, j int) bool {
		a, b := d.Repositories[i], d.Repositories[j]
		return a.Failures > b.Failures || a.Failures == b.Failures && a.Name < b.Name
	})

	title := frictionTitles[c.Class]
	evidence := []string{fmt.Sprintf("%d sessions on %d days", c.Sessions, c.Days)}
	if c.Class.PerRepository() {
		d.Scope = scopeRepository
		title += " in " + c.Repo
	} else if n := len(d.Repositories); n > 0 {
		where := fmt.Sprintf("in %d repositories", n)
		if n == 1 {
			where = "in " + d.Repositories[0].Name
		}
		evidence = append(evidence, where)
	}
	if c.Calls > 0 {
		evidence = append(evidence, fmt.Sprintf("%.1f per 1,000 calls", 1000*float64(c.Failures)/float64(c.Calls)))
	}
	return Finding{
		Key: c.Key(), Kind: KindFriction, Level: LevelInfo,
		Title:    fmt.Sprintf("%s %d times in %d days", title, c.Failures, friction.WindowDays),
		Evidence: strings.Join(evidence, ", ") + ". Counted in Claude Code only; other clients are not covered",
		Action:   d.Fix.Text,
		Friction: d,
	}
}
