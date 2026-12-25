package findings

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
)

// frictionSchema names the shape of Friction for the programs that read it.
const frictionSchema = "tokenops.friction/v1"

// The scopes of a friction finding.
const (
	ScopeMachine    = "machine"
	ScopeRepository = "repository"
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
	// State is open, or fixed once the operator said so, on FixedAt; the
	// result follows when it can be told.
	State   string          `json:"state"`
	FixedAt string          `json:"fixed_at,omitempty"`
	Result  *FrictionResult `json:"result,omitempty"`
}

// FrictionResult is what became of a mistake after its fix.
type FrictionResult struct {
	// Verdict is fell, not_fallen or not_measured, which Reason explains.
	// A fall does not prove its cause.
	Verdict string         `json:"verdict"`
	Reason  string         `json:"reason,omitempty"`
	Before  FrictionPeriod `json:"before"`
	After   FrictionPeriod `json:"after"`
}

// FrictionPeriod is one side of the comparison.
type FrictionPeriod struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Calls    int    `json:"calls"`
	Failures int    `json:"failures"`
	// Model is the model with the most turns.
	Model string `json:"model,omitempty"`
}

func (p FrictionPeriod) rate() float64 {
	return friction.Period{Calls: p.Calls, Failures: p.Failures}.Rate()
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

// FrictionState is what the operator answered to one friction finding, as
// it stands now.
type FrictionState struct {
	// Hidden leaves the finding out; Dismissed keeps it in the report,
	// where the surfaces hide it, and lets the next one show beside it.
	Hidden, Dismissed bool
	// Outcome is what became of the mistake since FixedAt, once that can
	// be told; Class and Repo say which mistake it is.
	Outcome *friction.Outcome
	FixedAt time.Time
	Class   friction.Class
	Repo    string
}

// frictionFindings is one repeated mistake at a time: a result the operator
// is waiting for, one that did not fall first, else the mistake with the
// most failures among those that pass the threshold, are promoted and are
// not answered. Dismissed ones come beside it.
func frictionFindings(r *friction.Report, states map[string]FrictionState, promoted func(friction.Class) bool) []Finding {
	if r == nil {
		return nil
	}
	window := FrictionWindow{From: r.From, To: r.To}
	var out []Finding
	for _, k := range resultKeys(states) {
		s := states[k]
		f := wordResult(s, countOf(r, s), window)
		out = append(out, f)
		if !s.Dismissed {
			return out
		}
	}
	for _, c := range r.Counts { // most failures first
		s := states[c.Key()]
		if !c.Qualifies || !promoted(c.Class) || s.Hidden || s.Outcome != nil {
			continue
		}
		out = append(out, wordFriction(c, window))
		if !s.Dismissed {
			return out
		}
	}
	return out
}

// resultKeys are the keys of the states with a result to tell, those that
// did not fall first.
func resultKeys(states map[string]FrictionState) []string {
	var keys []string
	for k, s := range states {
		if s.Outcome != nil && !s.Hidden {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := states[keys[i]].Outcome.Verdict == friction.NotFallen, states[keys[j]].Outcome.Verdict == friction.NotFallen
		return a && !b || a == b && keys[i] < keys[j]
	})
	return keys
}

// countOf is the window's count of the mistake s is about, empty when
// there was no failure in it.
func countOf(r *friction.Report, s FrictionState) friction.Count {
	c := friction.Count{Class: s.Class, Repo: s.Repo}
	for _, x := range r.Counts {
		if x.Key() == c.Key() {
			return x
		}
	}
	if s.Class.PerRepository() {
		c.Repositories = map[string]int{s.Repo: 0}
	}
	return c
}

func wordResult(s FrictionState, c friction.Count, w FrictionWindow) Finding {
	o := s.Outcome
	d := detail(c, w)
	d.State, d.FixedAt = "fixed", s.FixedAt.UTC().Format(time.DateOnly)
	side := func(p friction.Period) FrictionPeriod {
		return FrictionPeriod{From: p.From, To: p.To, Calls: p.Calls, Failures: p.Failures, Model: p.Model}
	}
	d.Result = &FrictionResult{Verdict: string(o.Verdict), Reason: o.Reason, Before: side(o.Before), After: side(o.After)}
	return d.finding(c.Key(), frictionTitles[c.Class], c.Repo)
}

func wordFriction(c friction.Count, w FrictionWindow) Finding {
	return detail(c, w).finding(c.Key(), frictionTitles[c.Class], c.Repo)
}

func detail(c friction.Count, w FrictionWindow) Friction {
	d := Friction{State: "open", Schema: frictionSchema, Class: c.Class.String(), Scope: ScopeMachine, Client: "claude-code", Window: w,
		Failures: c.Failures, Sessions: c.Sessions, Days: c.Days, Calls: c.Calls,
		Repositories: []FrictionRepository{}, Fix: c.Class.Fix()}
	if c.Class.PerRepository() {
		d.Scope = ScopeRepository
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
	return d
}

// finding words d. where names the repository of a denial.
func (d Friction) finding(key, title, where string) Finding {
	if d.Scope == ScopeRepository {
		title += " in " + where
	}
	if d.Result != nil {
		return d.resultFinding(key, title)
	}
	evidence := []string{fmt.Sprintf("%d sessions on %d days", d.Sessions, d.Days)}
	switch {
	case d.Scope == ScopeRepository:
	case d.RepositoryCount == 1:
		evidence = append(evidence, "in one repository")
	case d.RepositoryCount > 1:
		evidence = append(evidence, fmt.Sprintf("in %d repositories", d.RepositoryCount))
	}
	if d.Calls > 0 {
		evidence = append(evidence, fmt.Sprintf("%.1f per 1,000 calls", 1000*float64(d.Failures)/float64(d.Calls)))
	}
	return Finding{
		ID: key, Key: key, Kind: KindFriction, Level: LevelInfo,
		Title:    fmt.Sprintf("%s %d times in %d days", title, d.Failures, friction.WindowDays),
		Evidence: strings.Join(evidence, ", ") + ". Counted in Claude Code only; other clients are not covered",
		Action:   d.Fix.Text + " Once that is done, " + answerWith("fixed", key) + " has TokenOps check whether it helped.",
		Actions:  frictionActions,
		Friction: &d,
	}
}

func answerWith(word, key string) string {
	return fmt.Sprintf("`tokenops coach tip %s --id %s`", word, key)
}

// frictionActions are the answers a surface offers to an open mistake.
var frictionActions = []FindingAction{
	{ID: ActTipFixed, Label: "Fixed", Confirm: "TokenOps compares the two weeks before today with the two after, and says whether it fell. Until then this is not shown."},
	{ID: ActTipExpected, Label: "Expected", Confirm: "This mistake is taken as normal and not shown again."},
	{ID: ActTipSnooze, Label: "Snooze a week"},
}

// resultFinding says what became of a mistake after its fix.
func (d Friction) resultFinding(key, title string) Finding {
	r := d.Result
	f := Finding{ID: key, Key: key, Kind: KindFriction, Level: LevelInfo, Friction: &d}
	since := "since the fix on " + d.FixedAt
	rates := fmt.Sprintf("%.1f per 1,000 calls, from %.1f", r.After.rate(), r.Before.rate())
	seen := []FindingAction{{ID: ActTipAck, Label: "Got it"}}
	switch friction.Verdict(r.Verdict) {
	case friction.Fell:
		f.Title = fmt.Sprintf("%s less often %s: %s", title, since, rates)
		f.Action, f.Actions = "Nothing to do.", seen
	case friction.NotFallen:
		f.Title = fmt.Sprintf("%s: no clear fall %s, %s", title, since, rates)
		f.Action = "Look at whether the fix reaches the agent, or try another. After a change, " + answerWith("fixed", key) + " starts the check again."
		f.Actions = frictionActions
	default:
		f.Title = fmt.Sprintf("%s: whether the fix on %s helped cannot be measured", title, d.FixedAt)
		f.Action, f.Actions = "Nothing to do. If the mistake goes on, it is shown again.", seen
	}
	evidence := []string{fmt.Sprintf("%d failures in %d calls from %s to %s, %d in %d from %s to %s",
		r.Before.Failures, r.Before.Calls, r.Before.From, r.Before.To, r.After.Failures, r.After.Calls, r.After.From, r.After.To)}
	if why := notMeasuredWhy[r.Reason]; why != "" {
		evidence = append(evidence, why)
	}
	if r.Before.Model != r.After.Model && r.Before.Model != "" && r.After.Model != "" {
		evidence = append(evidence, fmt.Sprintf("the main model changed from %s to %s, which can do the same", r.Before.Model, r.After.Model))
	}
	if r.Verdict == string(friction.Fell) {
		evidence = append(evidence, "a fall does not prove its cause")
	}
	f.Evidence = strings.Join(evidence, "; ")
	return f
}

var notMeasuredWhy = map[string]string{
	friction.ReasonNoBaseline: "no failure was counted before the fix",
	friction.ReasonDetection:  "TokenOps changed how it recognises this mistake in between",
	friction.ReasonUnknown:    "it stopped while unrecognised failures rose, as when a client rewords its message",
}

// ForAgent is r for an agent to read. What an agent reads goes to its
// model provider, so a friction finding then says how many repositories
// it concerns and not which; a denial in the agent's own repository, which
// own names, keeps that name. own is asked only when there is such a
// denial. Whether a mistake is fixed or expected is the operator's to say,
// so the agent is given the fix and not the answers. r is not changed.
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
		if d.Scope != ScopeRepository || len(d.Repositories) != 1 || !strings.EqualFold(d.Repositories[0].Name, own()) {
			d.Repositories = []FrictionRepository{}
			f = d.finding("friction:"+d.Class, titleOf(d.Class), "one repository")
		}
		f.ID, f.Actions, f.Action = "", nil, d.Fix.Text
		if d.Result != nil && d.Result.Verdict != string(friction.NotFallen) {
			f.Action = ""
		}
		out.Findings = append(out.Findings, f)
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
