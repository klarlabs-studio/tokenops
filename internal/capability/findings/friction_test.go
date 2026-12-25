package findings

import (
	"encoding/json"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
)

func all(friction.Class) bool { return true }

func frictionReport() *friction.Report {
	return &friction.Report{From: "2026-12-12", To: "2026-12-25", Counts: []friction.Count{
		{Class: friction.EmptyPathPattern, Failures: 900, Sessions: 40, Days: 14, OutsideBusiest: 800, Calls: 50000},
		{Class: friction.UnsplitVariable, Failures: 500, Sessions: 1, Days: 1, Calls: 50000},
		{Class: friction.UnquotedOptionPattern, Failures: 400, Sessions: 57, Days: 14, OutsideBusiest: 300, Calls: 50000, Qualifies: true,
			Repositories: map[string]int{"o/a": 100, "o/b": 290, "": 10}},
		{Class: friction.DeniedByRule, Repo: "Own/Repo", Failures: 60, Sessions: 8, Days: 14, OutsideBusiest: 13, Calls: 20000, Qualifies: true,
			Repositories: map[string]int{"Own/Repo": 60}},
	}}
}

// One at a time: the class with the most failures that passes the
// threshold and has been promoted.
func TestTheLargestPromotedFrictionShows(t *testing.T) {
	fs := frictionFinding(frictionReport(), all)
	if len(fs) != 1 {
		t.Fatalf("findings = %+v", fs)
	}
	f := fs[0]
	if f.Key != "friction:unquoted_option_pattern" || f.Kind != KindFriction || f.Level != LevelInfo {
		t.Errorf("finding = %+v", f)
	}
	for _, want := range []string{"400", "14 days"} {
		if !strings.Contains(f.Title, want) {
			t.Errorf("title %q lacks %q", f.Title, want)
		}
	}
	for _, want := range []string{"57 sessions", "8.0 per 1,000", "2 repositories", "Claude Code only"} {
		if !strings.Contains(f.Evidence, want) {
			t.Errorf("evidence %q lacks %q", f.Evidence, want)
		}
	}
	if f.Action != friction.UnquotedOptionPattern.Fix().Text {
		t.Errorf("action = %q", f.Action)
	}

	onlyDenied := func(c friction.Class) bool { return c == friction.DeniedByRule }
	fs = frictionFinding(frictionReport(), onlyDenied)
	if len(fs) != 1 || fs[0].Key != "friction:denied_by_rule:own:repo" || !strings.Contains(fs[0].Title, "Own/Repo") {
		t.Fatalf("findings = %+v", fs)
	}
}

func TestFrictionKeysCanBeDismissed(t *testing.T) {
	long := friction.Count{Class: friction.DeniedByRule, Repo: strings.Repeat("o", 39) + "/" + strings.Repeat("r", 100)}
	other := long
	other.Repo += "x"
	for _, c := range []friction.Count{long, other, {Class: friction.DeniedByRule, Repo: "Own/Re_po.x"}, {Class: friction.BlockedWait}} {
		if !ValidKey(c.Key()) {
			t.Errorf("key %q", c.Key())
		}
	}
	if long.Key() == other.Key() {
		t.Error("two repositories share a key")
	}
}

func TestFrictionForPrograms(t *testing.T) {
	b, err := json.Marshal(frictionFinding(frictionReport(), all)[0].Friction)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"schema":"tokenops.friction/v1","class":"unquoted_option_pattern","scope":"machine","client":"claude-code",` +
		`"window":{"from":"2026-12-12","to":"2026-12-25"},"failures":400,"sessions":57,"days":14,"calls":50000,` +
		`"repositories":[{"name":"o/b","failures":290},{"name":"o/a","failures":100}],"failures_in_unknown_repository":10,` +
		`"fix":{"id":"quote-option-patterns","kind":"instruction","text":`
	if !strings.HasPrefix(string(b), want) {
		t.Errorf("got  %s\nwant %s…", b, want)
	}
}

// No class has been judged on real cases yet, so none shows.
func TestFrictionIsOffUntilJudged(t *testing.T) {
	for _, f := range Compute(Inputs{Friction: frictionReport()}).Findings {
		if f.Kind == KindFriction {
			t.Errorf("shown: %+v", f)
		}
	}
}

func TestNoFrictionWithoutCounts(t *testing.T) {
	if fs := append(frictionFinding(nil, all), frictionFinding(&friction.Report{}, all)...); len(fs) != 0 {
		t.Errorf("findings = %+v", fs)
	}
}
