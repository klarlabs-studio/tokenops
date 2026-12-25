package friction

import (
	"fmt"
	"go/scanner"
	"go/token"
	"hash/fnv"
	"os"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 25, 15, 0, 0, 0, time.UTC)

func daysAgo(n int) time.Time { return now.AddDate(0, 0, -n) }

// calls is n Bash calls of session on the day ago days before now, each
// failing with class.
func calls(session, repo string, ago, n int, class Class) []Seen {
	out := make([]Seen, n)
	for i := range out {
		out[i] = Seen{ID: fmt.Sprintf("%s-%d-%s-%d", session, ago, class, i), Session: session, Repo: repo,
			At: daysAgo(ago), Tool: ToolBash, Class: class}
	}
	return out
}

func find(t *testing.T, r Report, c Class, repo string) Count {
	t.Helper()
	for _, x := range r.Counts {
		if x.Class == c && x.Repo == repo {
			return x
		}
	}
	return Count{}
}

func concat(parts ...[]Seen) []Seen {
	var out []Seen
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestThreshold(t *testing.T) {
	const c = UnquotedOptionPattern
	for _, tc := range []struct {
		name string
		seen []Seen
		want bool
	}{
		{"enough", concat(calls("a", "r", 1, 9, c), calls("b", "r", 2, 3, c), calls("d", "r", 3, 2, c)), true},
		{"one bad afternoon", calls("a", "r", 1, 50, c), false},
		{"two sessions", concat(calls("a", "r", 1, 9, c), calls("b", "r", 2, 9, c), calls("b", "r", 3, 9, c)), false},
		{"two days", concat(calls("a", "r", 1, 9, c), calls("b", "r", 2, 9, c), calls("d", "r", 2, 9, c)), false},
		{"four outside the busiest session", concat(calls("a", "r", 1, 50, c), calls("b", "r", 2, 2, c), calls("d", "r", 3, 2, c)), false},
		{"older than the window", concat(calls("a", "r", 15, 9, c), calls("b", "r", 16, 9, c), calls("d", "r", 17, 9, c)), false},
		{"only counted", concat(calls("a", "r", 1, 9, Doubtful), calls("b", "r", 2, 9, Doubtful), calls("d", "r", 3, 9, Doubtful)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := false
			for _, x := range Compute(Days(tc.seen), now).Counts {
				got = got || x.Qualifies
			}
			if got != tc.want {
				t.Errorf("qualifies = %v, want %v", got, tc.want)
			}
		})
	}
}

// A shell habit is the machine's, whatever repository it shows in; a rule
// is a repository's own.
func TestScope(t *testing.T) {
	both := func(c Class) []Seen {
		return concat(calls("a", "o/x", 1, 4, c), calls("b", "o/y", 2, 4, c), calls("d", "o/y", 3, 4, c))
	}
	r := Compute(Days(concat(both(UnquotedOptionPattern), both(DeniedByRule))), now)
	m := find(t, r, UnquotedOptionPattern, "")
	if !m.Qualifies || m.Failures != 12 || m.Sessions != 3 || m.Days != 3 || m.OutsideBusiest != 8 || m.Calls != 24 ||
		m.Repositories["o/x"] != 4 || m.Repositories["o/y"] != 8 {
		t.Errorf("machine count = %+v", m)
	}
	x, y := find(t, r, DeniedByRule, "o/x"), find(t, r, DeniedByRule, "o/y")
	if x.Failures != 4 || y.Failures != 8 || y.Calls != 16 || x.Qualifies || y.Qualifies {
		t.Errorf("per repository = %+v, %+v", x, y)
	}
	if m.Key() != "friction:unquoted_option_pattern" || y.Key() != "friction:denied_by_rule:o/y" {
		t.Errorf("keys = %q, %q", m.Key(), y.Key())
	}
	// A denial in no known repository has nowhere to go.
	none := concat(calls("a", "", 1, 9, DeniedByRule), calls("b", "", 2, 9, DeniedByRule), calls("d", "", 3, 9, DeniedByRule))
	if find(t, Compute(Days(none), now), DeniedByRule, "").Qualifies {
		t.Error("a denial without a repository qualifies")
	}
}

// A resumed session repeats the calls before it, under the same ids.
func TestACallIsCountedOnce(t *testing.T) {
	a := calls("a", "r", 1, 3, UnquotedOptionPattern)
	copied := make([]Seen, len(a))
	for i, s := range a {
		s.Session = "resumed"
		copied[i] = s
	}
	for _, order := range [][]Seen{concat(a, copied), concat(copied, a)} {
		m := find(t, Compute(Days(order), now), UnquotedOptionPattern, "")
		if m.Failures != 3 || m.Sessions != 1 || m.Calls != 3 {
			t.Errorf("count = %+v", m)
		}
	}
}

// Each class is counted against the calls that could have failed so.
func TestCallsAreOfTheClassesTool(t *testing.T) {
	seen := concat(calls("a", "r", 1, 2, UnquotedOptionPattern),
		[]Seen{{ID: "e", Session: "a", At: daysAgo(1), Tool: ToolEdit, Class: EditBeforeRead},
			{ID: "o", Session: "a", At: daysAgo(1), Tool: ToolOther, Class: InvalidToolArguments}})
	r := Compute(Days(seen), now)
	for c, want := range map[Class]int{UnquotedOptionPattern: 2, EditBeforeRead: 1, InvalidToolArguments: 4} {
		if got := find(t, r, c, "").Calls; got != want {
			t.Errorf("%s: %d calls, want %d", c, got, want)
		}
	}
}

// Counts made by other rules are not mixed with today's.
func TestDaysOfAnotherRevisionAreLeftOut(t *testing.T) {
	days := Days(concat(calls("a", "r", 1, 3, UnquotedOptionPattern), calls("b", "r", 2, 4, UnquotedOptionPattern)))
	days[0].Revisions[UnquotedOptionPattern.String()] = UnquotedOptionPattern.Revision() + 1
	if got := find(t, Compute(days, now), UnquotedOptionPattern, ""); got.Failures != 3 || got.Calls != 3 {
		t.Errorf("count = %+v, want the 3 of today's rules", got)
	}
}

// rulesHash is of friction.go's code, without comments.
const rulesHash = 0x2259c79d521fe71d

// A changed rule counts something else, so counts from before and after
// it must not be compared.
func TestAChangedRuleBumpsItsRevision(t *testing.T) {
	src, err := os.ReadFile("friction.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var s scanner.Scanner
	s.Init(fset.AddFile("friction.go", -1, len(src)), src, nil, 0)
	h := fnv.New64a()
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		fmt.Fprintf(h, "%s %s\x00", tok, lit)
	}
	if got := h.Sum64(); got != rulesHash {
		t.Errorf("friction.go changed (%#x). Raise the revision, in days.go, of every class whose detection this changes, then set rulesHash", got)
	}
}
