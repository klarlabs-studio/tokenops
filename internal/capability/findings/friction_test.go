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
	fs := frictionFindings(frictionReport(), nil, all)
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
	if !strings.HasPrefix(f.Action, friction.UnquotedOptionPattern.Fix().Text) {
		t.Errorf("action = %q", f.Action)
	}

	onlyDenied := func(c friction.Class) bool { return c == friction.DeniedByRule }
	fs = frictionFindings(frictionReport(), nil, onlyDenied)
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
	b, err := json.Marshal(frictionFindings(frictionReport(), nil, all)[0].Friction)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"schema":"tokenops.friction/v1","class":"unquoted_option_pattern","scope":"machine","client":"claude-code",` +
		`"window":{"from":"2026-12-12","to":"2026-12-25"},"failures":400,"sessions":57,"days":14,"calls":50000,"repository_count":2,` +
		`"repositories":[{"name":"o/b","failures":290},{"name":"o/a","failures":100}],"failures_in_unknown_repository":10,` +
		`"fix":{"id":"quote-option-patterns","kind":"instruction","text":`
	if !strings.HasPrefix(string(b), want) {
		t.Errorf("got  %s\nwant %s…", b, want)
	}
}

// The classes judged useful on real cases show; the others do not,
// however often they fail.
func TestOnlyJudgedClassesShow(t *testing.T) {
	shows := map[friction.Class]bool{friction.UnquotedOptionPattern: true, friction.DeniedByRule: true,
		friction.MissingGNUTool: true, friction.BlockedWait: true}
	for c := friction.None; c <= friction.Unknown; c++ {
		r := &friction.Report{Counts: []friction.Count{{Class: c, Repo: "o/r", Failures: 99, Qualifies: true}}}
		if got := len(Compute(Inputs{Friction: r}).Findings) == 1; got != shows[c] {
			t.Errorf("%s: shown = %v, want %v", c, got, shows[c])
		}
	}
}

// What an agent reads goes to a model provider: it is told how many
// repositories, not which, except its own.
func TestForAgentNamesNoOtherRepository(t *testing.T) {
	quota := Finding{Key: "quota:x", Kind: KindQuota, Title: "Own/Repo in a title of another kind"}
	for _, tc := range []struct {
		name, own string
		report    *friction.Report
		only      friction.Class
		wantKey   string
		wantTitle string
		wantNames int
	}{
		{"machine", "o/a", frictionReport(), friction.UnquotedOptionPattern, "friction:unquoted_option_pattern", "unquoted 400 times", 0},
		{"its own denial", "own/repo", frictionReport(), friction.DeniedByRule, "friction:denied_by_rule:own:repo", "in Own/Repo", 1},
		{"another's denial", "o/a", frictionReport(), friction.DeniedByRule, "friction:denied_by_rule", "in one repository", 0},
		{"a denial read outside a repository", "", frictionReport(), friction.DeniedByRule, "friction:denied_by_rule", "in one repository", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := frictionFindings(tc.report, nil, func(c friction.Class) bool { return c == tc.only })[0]
			// As the MCP server gets it from the daemon.
			b, err := json.Marshal(Report{Findings: []Finding{quota, before}})
			if err != nil {
				t.Fatal(err)
			}
			var r Report
			if err := json.Unmarshal(b, &r); err != nil {
				t.Fatal(err)
			}
			got := r.ForAgent(func() string { return tc.own })
			f := got.Findings[1]
			if f.Key != tc.wantKey || !strings.Contains(f.Title, tc.wantTitle) || len(f.Friction.Repositories) != tc.wantNames ||
				f.Friction.RepositoryCount != before.Friction.RepositoryCount || f.Friction.Failures != before.Friction.Failures || f.Action != tc.only.Fix().Text || f.ID != "" || len(f.Actions) != 0 {
				t.Errorf("finding = %+v\n%+v", f, f.Friction)
			}
			if got.Findings[0].Title != quota.Title {
				t.Errorf("another kind changed: %+v", got.Findings[0])
			}
			out, err := json.Marshal(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"o/a", "o/b", "Own/Repo", "own:repo"} {
				if tc.wantNames == 0 && strings.Contains(string(out), name) {
					t.Errorf("%q is in what the agent reads: %s", name, out)
				}
			}
			if r.Findings[1].Title != before.Title || len(r.Findings[1].Friction.Repositories) == 0 {
				t.Error("the report it was made from changed")
			}
		})
	}
	// A friction finding without its figures cannot be reworded.
	if got := (Report{Findings: []Finding{{Kind: KindFriction, Title: "o/a"}}}).ForAgent(func() string { return "" }); len(got.Findings) != 0 {
		t.Errorf("findings = %+v", got.Findings)
	}
}

func TestADenialDidNotRun(t *testing.T) {
	f := frictionFindings(frictionReport(), nil, func(c friction.Class) bool { return c == friction.DeniedByRule })[0]
	if !strings.HasPrefix(f.Title, "Agents tried a command that a rule denies in Own/Repo 60 times") {
		t.Errorf("title = %q", f.Title)
	}
}

func TestNoFrictionWithoutCounts(t *testing.T) {
	if fs := append(frictionFindings(nil, nil, all), frictionFindings(&friction.Report{}, nil, all)...); len(fs) != 0 {
		t.Errorf("findings = %+v", fs)
	}
}
