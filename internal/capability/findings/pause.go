package findings

import (
	"fmt"
	"strings"

	"go.klarlabs.de/tokenops/internal/capability/boundaries"
	"go.klarlabs.de/tokenops/internal/capability/headroom"
	"go.klarlabs.de/tokenops/internal/config"
)

// KindBoundary is a finding about the operator's boundaries.
const KindBoundary = "boundary"

// headroomPause says what the headroom pause did this week, what it would
// have done while in shadow, or, when there is none and a plan to watch,
// how to add one. A pause that cannot see a tool call says so rather than
// reporting nothing it would have done.
func headroomPause(p *boundaries.PauseSummary, g *headroom.Glance) []Finding {
	if p == nil {
		return nil
	}
	if !p.Configured {
		if !watchesAPlan(g) {
			return nil
		}
		return []Finding{{Key: key(KindBoundary, config.HeadroomPauseName, "unset"), Kind: KindBoundary, Level: LevelInfo,
			Title:    "No headroom pause is set",
			Evidence: "nothing stops an agent as a plan window runs out",
			Action: "`tokenops boundaries headroom-pause` adds one at 10% left in the tightest window, in shadow: " +
				"it records what it would have paused and binds nothing."}}
	}
	if !p.PausePoint {
		return []Finding{{Key: key(KindBoundary, p.Rule, "no-hook"), Kind: KindBoundary, Level: LevelNotice,
			Title:    "The headroom pause sees no tool calls",
			Evidence: fmt.Sprintf("`%s` is set, but no agent has the boundary hook, so it records nothing", p.Rule),
			Action:   "`tokenops hooks install --boundary` adds it to Claude Code (`--client opencode` for opencode)."}}
	}
	if p.Sessions == 0 {
		return nil
	}
	if p.Stage == "enforce" {
		return []Finding{{Key: key(KindBoundary, p.Rule, "paused"), Kind: KindBoundary, Level: LevelInfo,
			Title:    fmt.Sprintf("The headroom pause paused %s this week", sessionsWord(p.Sessions)),
			Evidence: fmt.Sprintf("`%s` asks before the next tool call once a plan window is nearly used up", p.Rule)}}
	}
	return []Finding{{Key: key(KindBoundary, p.Rule), Kind: KindBoundary, Level: LevelInfo,
		Title:    fmt.Sprintf("The headroom pause would have paused %s this week", sessionsWord(p.Sessions)),
		Evidence: shadowPauseEvidence(*p),
		Action:   fmt.Sprintf("`tokenops boundaries promote %s` makes it pause; nothing changes until you do.", p.Rule),
		Actions:  []FindingAction{promoteAction(*p)}, rule: p.Rule}}
}

// shadowPauseEvidence says what promoting a shadow headroom pause would
// change: how much work ran past the point it would have asked, what it
// costs (one question per session), what it may buy, and what is not
// known. A count of sessions alone left the operator to guess whether the
// pause matters, and a pause that only asks has no measured saving to
// claim: the operator may well have answered yes.
func shadowPauseEvidence(p boundaries.PauseSummary) string {
	when := p.When
	if when == "" {
		when = "a plan window was nearly used up"
	}
	parts := []string{fmt.Sprintf("`%s` is in shadow: it records and binds nothing", p.Rule)}
	if p.Matches > 0 {
		parts = append(parts, fmt.Sprintf("in those sessions %s ran while %s", callsWord(p.Matches), when))
	}
	parts = append(parts,
		fmt.Sprintf("enforced, it would have asked once in each of the %s before the next tool call", sessionsWord(p.Sessions)),
		"the benefit is a chance to stop, wait for the reset or switch model before the window runs out; "+
			"the usage that saves is not measured, since a pause only asks and you may have carried on")
	return strings.Join(parts, "; ")
}

func callsWord(n int) string {
	if n == 1 {
		return "1 tool call"
	}
	return fmt.Sprintf("%d tool calls", n)
}

func sessionsWord(n int) string {
	if n == 1 {
		return "1 session"
	}
	return fmt.Sprintf("%d sessions", n)
}

// watchesAPlan reports whether the glance has a plan window to pause on.
func watchesAPlan(g *headroom.Glance) bool {
	if g == nil {
		return false
	}
	for _, r := range g.Headroom.Reports {
		if len(r.Windows) > 0 {
			return true
		}
	}
	return false
}

// presenceFindings say what presence-checked approval (ADR 0015) found: a
// key replaced without the old key's signature, approvals enforcement would
// not have honoured (in shadow) or did not honour, and enforcement turned
// on with no key to approve with. A machine with no key
// enrolled, every one until enrolment ships, gets none: boundaries status
// says that once.
func presenceFindings(p *boundaries.PresenceStatus) []Finding {
	if p == nil || p.State == boundaries.PresenceStateNotEnrolled {
		return nil
	}
	var out []Finding
	if p.State == boundaries.PresenceStateUnavailable {
		out = append(out, Finding{Key: key(KindBoundary, "presence", "no-key"), Kind: KindBoundary, Level: LevelWarn,
			Title:    "Presence approval is on, and no key is enrolled",
			Evidence: p.Note,
			Action:   "Enrol this Mac's key: " + boundaries.EnrolCommand})
	}
	if p.Refused > 0 {
		word := "approvals were"
		if p.Refused == 1 {
			word = "approval was"
		}
		out = append(out, Finding{Key: key(KindBoundary, "presence", "refused"), Kind: KindBoundary, Level: LevelNotice,
			Title: fmt.Sprintf("%d %s not honoured: not signed by this Mac's presence key", p.Refused, word),
			Evidence: "each decision says why (`tokenops explain <id>`); an approval written by something other than you " +
				"shows up here"})
	}
	if p.State == boundaries.PresenceStateHeld {
		out = append(out, Finding{Key: key(KindBoundary, "presence", "replaced"), Kind: KindBoundary, Level: LevelWarn,
			Title:    "The approval key was replaced",
			Evidence: p.Note,
			Action:   "If you did not replace it, something running as your user did: check ~/.tokenops/presence."})
	}
	if p.WouldBeIgnored > 0 {
		word := "approvals"
		if p.WouldBeIgnored == 1 {
			word = "approval"
		}
		out = append(out, Finding{Key: key(KindBoundary, "presence", "shadow"), Kind: KindBoundary, Level: LevelNotice,
			Title: fmt.Sprintf("%d %s would not have been honoured with presence enforced", p.WouldBeIgnored, word),
			Evidence: "presence-checked approval is in shadow: they went through, and each decision says why " +
				"it would not have (`tokenops explain <id>`)"})
	}
	return out
}

// presenceStatus reads the presence check; nil without a config, as
// there are no boundaries to approve.
func presenceStatus(cfg *config.Config) *boundaries.PresenceStatus {
	if cfg == nil {
		return nil
	}
	p := boundaries.Presence(boundaries.Env{Approval: cfg.ApprovalMode()})
	return &p
}

// pauseSummary reads the headroom pause for cfg; nil when there is no
// config or the boundary ledger cannot be read.
func pauseSummary(cfg *config.Config) *boundaries.PauseSummary {
	if cfg == nil {
		return nil
	}
	p, err := boundaries.HeadroomPause(*cfg, boundaries.Env{}, boundaries.Installed("", ""))
	if err != nil {
		return nil
	}
	return &p
}

// loopBreaker says what the loop breaker did this week, or in shadow would
// have done, with the promote the headroom pause offers. A loop breaker
// that cannot see a tool call says nothing: the headroom pause's finding
// already names the missing hook, and an unset one is not suggested, since
// the loop it would catch is not yet measured on this machine.
func loopBreaker(p *boundaries.PauseSummary) []Finding {
	if p == nil || !p.Configured || !p.PausePoint || p.Sessions == 0 {
		return nil
	}
	if p.Stage == "enforce" {
		return []Finding{{Key: key(KindBoundary, p.Rule, "paused"), Kind: KindBoundary, Level: LevelInfo,
			Title:    fmt.Sprintf("The loop breaker paused %s this week", sessionsWord(p.Sessions)),
			Evidence: fmt.Sprintf("`%s` asks before the next tool call once the agent repeats itself with no file changed", p.Rule)}}
	}
	return []Finding{{Key: key(KindBoundary, p.Rule), Kind: KindBoundary, Level: LevelInfo,
		Title: fmt.Sprintf("The loop breaker would have paused %s this week", sessionsWord(p.Sessions)),
		Evidence: fmt.Sprintf("`%s` is in shadow: it records and binds nothing; each decision names the tools that "+
			"repeated, never their input", p.Rule),
		Action:  fmt.Sprintf("`tokenops boundaries promote %s` makes it pause; nothing changes until you do.", p.Rule),
		Actions: []FindingAction{promoteAction(*p)}, rule: p.Rule}}
}

// loopSummary reads the loop breaker for cfg; nil when there is no config
// or the boundary ledger cannot be read.
func loopSummary(cfg *config.Config) *boundaries.PauseSummary {
	if cfg == nil {
		return nil
	}
	p, err := boundaries.LoopBreaker(*cfg, boundaries.Env{}, boundaries.Installed("", ""))
	if err != nil {
		return nil
	}
	return &p
}

func stillBind(n int) string {
	if n == 1 {
		return "still binds"
	}
	return "still bind"
}

// extraFindings says, while an extra allowance holds, which boundaries
// it lifts and until when, so the lift is never forgotten.
func extraFindings(extras []boundaries.ExtraView) []Finding {
	out := make([]Finding, 0, len(extras))
	for _, e := range extras {
		evidence := fmt.Sprintf("Granted by %s at %s; they bind again on their own at %s (`tokenops explain %s`)",
			e.Granter, clock(e.At), clock(e.Until), e.ID)
		if e.Why != "" {
			evidence = fmt.Sprintf("Granted by %s at %s: %s. They bind again on their own at %s (`tokenops explain %s`)",
				e.Granter, clock(e.At), e.Why, clock(e.Until), e.ID)
		}
		if !e.Lifts() {
			out = append(out, Finding{
				Key: key(KindBoundary, "extra", e.ID), Kind: KindBoundary, Level: LevelWarn,
				Title: fmt.Sprintf("Extra allowance %s is not honoured: %s %s", e.ID, strings.Join(e.Rules, ", "), stillBind(len(e.Rules))),
				Evidence: fmt.Sprintf("boundary_approval needs a presence-signed grant, and this one is not (%s). "+
					"Something other than `tokenops boundaries extra` wrote or edited it", e.Ignored),
				Action: "`tokenops boundaries extra --end` clears it; grant again from your terminal to sign it.",
			})
			continue
		}
		if e.Presence == boundaries.PresenceSigned {
			evidence += "; presence-signed with key " + e.PresenceKey
		}
		out = append(out, Finding{
			Key: key(KindBoundary, "extra", e.ID), Kind: KindBoundary, Level: LevelNotice,
			Title:    fmt.Sprintf("Extra allowance until %s: %s will not ask or refuse", e.Until.Local().Format("15:04"), strings.Join(e.Rules, ", ")),
			Evidence: evidence,
			Action:   "`tokenops boundaries extra --end` ends it sooner.",
		})
	}
	return out
}
