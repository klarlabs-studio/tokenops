package boundaries

import (
	"fmt"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/actions"
	"go.klarlabs.de/tokenops/internal/config"
	domain "go.klarlabs.de/tokenops/internal/contexts/boundaries"
	"go.klarlabs.de/tokenops/internal/infra/boundaryledger"
)

// pauseWeek is how far back the headroom pause's sessions are counted.
const pauseWeek = 7 * 24 * time.Hour

// PauseSummary is the headroom pause as the operator sees it: whether one
// is set, its stage, and the sessions it paused, or in shadow would have
// paused, over the last week.
type PauseSummary struct {
	Configured bool   `json:"configured"`
	Rule       string `json:"rule,omitempty"`
	Stage      string `json:"stage,omitempty"`
	// Sessions are the sessions the rule matched in over the last week:
	// a pause asks once per session, so this is how many it paused.
	Sessions int `json:"sessions"`
	// Matches is how many tool calls in those sessions met the rule's
	// condition: in shadow, the calls that ran past the point it would
	// have asked. A pause asks once per session, so this is the evidence
	// of how far work went on, not a count of pauses.
	Matches int `json:"matches"`
	// PausePoint is whether a harness that can pause has the boundary
	// hook. Without one the rule records nothing.
	PausePoint bool `json:"pause_point"`
	// When words the rule's own condition: "the tightest plan window has
	// 10% or less left". Require is what it requires then: ask, approver
	// or deny.
	When    string `json:"when,omitempty"`
	Require string `json:"require,omitempty"`
}

// HeadroomPause summarises the config's headroom pause: the default rule
// when it is there, else the operator's first continue rule on plan
// headroom. installed is Installed's answer.
func HeadroomPause(cfg config.Config, env Env, installed map[string]bool) (PauseSummary, error) {
	r, ok := headroomPauseRule(cfg.BoundaryRules())
	if !ok {
		return PauseSummary{}, nil
	}
	out := PauseSummary{
		Configured: true, Rule: r.Name, Stage: string(r.Stage),
		PausePoint: installed[HarnessClaudeCode] || installed[HarnessOpencode] || installed[HarnessCodex],
		When:       planLeftWords(r), Require: string(r.Require.Kind),
	}
	sessions, err := env.Dir.Sessions()
	if err != nil {
		return PauseSummary{}, err
	}
	out.Sessions, out.Matches = weekMatches(sessions, r.Name, env.now())
	return out, nil
}

// weekMatches counts the sessions active in the last week in which rule
// matched, and the tool calls that matched in them.
func weekMatches(sessions map[string]boundaryledger.Session, rule string, now time.Time) (n, matches int) {
	since := now.Add(-pauseWeek)
	for _, s := range sessions {
		if m := s.Matches[rule]; m > 0 && !s.LastAt.Before(since) {
			n++
			matches += m
		}
	}
	return n, matches
}

func headroomPauseRule(rules []domain.Rule) (domain.Rule, bool) {
	var found *domain.Rule
	for i, r := range rules {
		if r.Action != domain.ActionContinue || !pausesOnHeadroom(r) {
			continue
		}
		if r.Name == config.HeadroomPauseName {
			return r, true
		}
		if found == nil {
			found = &rules[i]
		}
	}
	if found == nil {
		return domain.Rule{}, false
	}
	return *found, true
}

// planLeftWords words a rule's plan_left_pct condition: "the tightest
// plan window has 10% or less left".
func planLeftWords(r domain.Rule) string {
	for _, c := range r.When {
		if c.Field != domain.FieldPlanLeft {
			continue
		}
		window := "the tightest plan window"
		switch c.Window {
		case domain.Window5h:
			window = "the 5-hour window"
		case domain.WindowWeek:
			window = "the weekly window"
		}
		var left string
		switch c.Op {
		case domain.OpLT:
			left = fmt.Sprintf("less than %g%%", c.Number)
		case domain.OpGE:
			left = fmt.Sprintf("%g%% or more", c.Number)
		case domain.OpGT:
			left = fmt.Sprintf("more than %g%%", c.Number)
		case domain.OpEQ:
			left = fmt.Sprintf("exactly %g%%", c.Number)
		default:
			left = fmt.Sprintf("%g%% or less", c.Number)
		}
		return window + " has " + left + " left"
	}
	return ""
}

func pausesOnHeadroom(r domain.Rule) bool {
	for _, c := range r.When {
		if c.Field == domain.FieldPlanLeft {
			return true
		}
	}
	return false
}

// NeedsPausePoint reports whether any rule is decided at the pause point
// before a tool call — continue and spend rules — so the boundary hook
// has something to evaluate.
func NeedsPausePoint(rules []domain.Rule) bool { return needsHook(rules) }

// PauseAdded is what AddHeadroomPause did.
type PauseAdded struct {
	// Added is false when the config already paused on headroom; Rule is
	// then the rule that does.
	Added  bool   `json:"added"`
	Rule   string `json:"rule"`
	Stage  string `json:"stage"`
	Config string `json:"config"`
	Note   string `json:"note"`
}

// AddHeadroomPause writes the default headroom pause, in shadow, into the
// config at path, unless a rule there already pauses on plan headroom. It
// is how an install made before init wrote the pause gets one: asked for,
// never added behind the operator's back.
func AddHeadroomPause(path string) (PauseAdded, error) {
	cfg, err := config.ReadMutable(path)
	if err != nil {
		return PauseAdded{}, actions.InputError{Err: err}
	}
	if r, ok := headroomPauseRule(cfg.BoundaryRules()); ok {
		return PauseAdded{Rule: r.Name, Stage: string(r.Stage), Config: path,
			Note: "a headroom pause is already set; `tokenops boundaries status` shows what it did"}, nil
	}
	cfg.Boundaries = append(cfg.Boundaries, config.HeadroomPauseRule())
	if err := cfg.Validate(); err != nil {
		return PauseAdded{}, actions.InputError{Err: err}
	}
	if err := config.WriteMutable(path, cfg); err != nil {
		return PauseAdded{}, err
	}
	return PauseAdded{Added: true, Rule: config.HeadroomPauseName, Stage: string(domain.StageShadow), Config: path,
		Note: "in shadow at 10% left in the tightest plan window: it records each session it would have paused and binds nothing; " +
			"`tokenops boundaries promote " + config.HeadroomPauseName + "` makes it pause"}, nil
}
