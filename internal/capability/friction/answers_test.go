package friction

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/findings"
	domain "go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
	"go.klarlabs.de/tokenops/internal/infra/jsonfile"
)

const (
	globKey = "friction:unquoted_option_pattern"
	gnuKey  = "friction:missing_gnu_tool"
	denyKey = "friction:denied_by_rule:own:repo"
)

// history writes the days from now-from to now+to with four sessions a
// day of 100 Bash calls, failing as at says, and returns the cache dir.
func history(t *testing.T, from, to int, at func(day int) map[domain.Class]int) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "cache")
	var days []domain.Day
	for d := -from; d <= to; d++ {
		seen := make([]domain.Seen, 0, 400)
		for s := range 4 {
			session := fmt.Sprintf("%d/%d", d, s)
			fails := []domain.Class{}
			for c, n := range at(d) {
				for range n {
					fails = append(fails, c)
				}
			}
			for i := range 100 {
				x := domain.Seen{ID: fmt.Sprintf("%s/%d", session, i), Session: session, Repo: "Own/Repo", At: now.AddDate(0, 0, d), Tool: domain.ToolBash}
				if i < len(fails) {
					x.Class = fails[i]
				}
				seen = append(seen, x)
			}
		}
		days = append(days, domain.Days(seen)...)
	}
	b, err := json.Marshal(stored{Format: format, Days: days})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := jsonfile.WriteAtomic(filepath.Join(dir, file), b, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func always(int) map[domain.Class]int {
	return map[domain.Class]int{domain.UnquotedOptionPattern: 3, domain.MissingGNUTool: 2, domain.DeniedByRule: 1}
}

func shownAt(dir string, at time.Time) []findings.Finding {
	var out []findings.Finding
	for _, f := range findings.Compute(withAt(findings.Inputs{}, dir, at)).Findings {
		if f.Kind == findings.KindFriction {
			out = append(out, f)
		}
	}
	return out
}

func wantShown(t *testing.T, dir string, at time.Time, keys ...string) []findings.Finding {
	t.Helper()
	fs := shownAt(dir, at)
	got := make([]string, 0, len(fs))
	for _, f := range fs {
		got = append(got, f.Key)
	}
	if strings.Join(got, " ") != strings.Join(keys, " ") {
		t.Fatalf("at %s shown %v, want %v", at.Format(time.DateOnly), got, keys)
	}
	return fs
}

func say(t *testing.T, dir, key, answer string, at time.Time) time.Time {
	t.Helper()
	until, err := AnswersIn(dir).Answer(key, answer, at, 0)
	if err != nil {
		t.Fatal(err)
	}
	return until
}

// An answered mistake gives its place to the next.
func TestTheNextMistakeTakesAnAnsweredOnesPlace(t *testing.T) {
	dir := history(t, 14, 30, always)
	wantShown(t, dir, now, globKey)
	say(t, dir, globKey, findings.AnswerExpected, now)
	wantShown(t, dir, now, gnuKey)
	until := say(t, dir, gnuKey, findings.AnswerSnoozed, now)
	wantShown(t, dir, now, denyKey)
	say(t, dir, denyKey, findings.AnswerAcknowledged, now)
	wantShown(t, dir, now)
	wantShown(t, dir, until.Add(time.Hour), gnuKey)
}

// One hidden in the menu bar stays in the report, where it is counted as
// hidden and can be shown again, and the next one comes beside it.
func TestTheNextMistakeShowsBesideADismissedOne(t *testing.T) {
	dir := history(t, 14, 0, always)
	ds := findings.DismissalsIn(dir)
	if err := ds.Dismiss(globKey, findings.LevelInfo, now.Add(24*time.Hour), now); err != nil {
		t.Fatal(err)
	}
	fs := wantShown(t, dir, now, globKey, gnuKey)
	live, err := ds.Load(now)
	if err != nil {
		t.Fatal(err)
	}
	if r := findings.Filter(findings.Report{Findings: fs}, live, now); r.Hidden != 1 || len(r.Findings) != 1 || r.Findings[0].Key != gnuKey {
		t.Errorf("filtered = %+v", r)
	}
}

func onlyGlobs(before, after int) func(int) map[domain.Class]int {
	return func(d int) map[domain.Class]int {
		if d < 0 {
			return map[domain.Class]int{domain.UnquotedOptionPattern: before}
		}
		return map[domain.Class]int{domain.UnquotedOptionPattern: after}
	}
}

func TestAFixThatHelpedIsToldForAWeek(t *testing.T) {
	dir := history(t, 14, 40, onlyGlobs(3, 0))
	say(t, dir, globKey, findings.AnswerFixed, now)
	wantShown(t, dir, now)
	wantShown(t, dir, now.AddDate(0, 0, 14))
	f := wantShown(t, dir, now.AddDate(0, 0, 15), globKey)[0]
	if r := f.Friction; r.State != "fixed" || r.FixedAt != "2026-12-25" || r.Result == nil || r.Result.Verdict != "fell" || r.Result.Before.Failures != 168 {
		t.Errorf("friction = %+v %+v", r, r.Result)
	}
	if !strings.Contains(f.Title, "less often since the fix on 2026-12-25: 0.0 per 1,000 calls, from 30.0") || !strings.Contains(f.Evidence, "does not prove its cause") {
		t.Errorf("finding = %q, %q", f.Title, f.Evidence)
	}
	wantShown(t, dir, now.AddDate(0, 0, 24))
}

func TestAFixThatDidNotHelpComesBack(t *testing.T) {
	dir := history(t, 14, 40, onlyGlobs(3, 3))
	say(t, dir, globKey, findings.AnswerFixed, now)
	wantShown(t, dir, now.AddDate(0, 0, 14))
	for _, d := range []int{15, 40} {
		f := wantShown(t, dir, now.AddDate(0, 0, d), globKey)[0]
		if f.Friction.Result.Verdict != "not_fallen" || !strings.Contains(f.Title, "no clear fall since the fix on 2026-12-25") {
			t.Errorf("day %d: %q %+v", d, f.Title, f.Friction.Result)
		}
	}
	// Said fixed again, it is measured from then.
	say(t, dir, globKey, findings.AnswerFixed, now.AddDate(0, 0, 16))
	wantShown(t, dir, now.AddDate(0, 0, 20))
}

// A mistake that fell and then came back is counted like any other.
func TestAMistakeCanReturnAfterItsResult(t *testing.T) {
	dir := history(t, 14, 40, func(d int) map[domain.Class]int {
		if d > 0 && d < 20 {
			return nil
		}
		return map[domain.Class]int{domain.UnquotedOptionPattern: 3}
	})
	say(t, dir, globKey, findings.AnswerFixed, now)
	if f := wantShown(t, dir, now.AddDate(0, 0, 40), globKey)[0]; f.Friction.State != "open" {
		t.Errorf("state = %q", f.Friction.State)
	}
}

func TestOnlyACountedMistakeCanBeAnswered(t *testing.T) {
	dir := history(t, 14, 0, always)
	for _, key := range []string{"friction:blocked_wait", "friction:denied_by_rule:other:repo", "friction:doubtful", "x"} {
		if _, err := AnswersIn(dir).Answer(key, findings.AnswerFixed, now, 0); !errors.Is(err, ErrNoMistake) {
			t.Errorf("%s: %v", key, err)
		}
	}
	if _, err := AnswersIn(dir).Answer(globKey, "nonsense", now, 0); err == nil {
		t.Error("an unknown answer was recorded")
	}
	say(t, dir, denyKey, findings.AnswerFixed, now)
	path := filepath.Join(filepath.Dir(dir), answersFile)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("answers: %v, %v", info, err)
	}
	// Answers that do not read hide nothing, and are not written over.
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantShown(t, dir, now, globKey)
	if _, err := AnswersIn(dir).Answer(globKey, findings.AnswerFixed, now, 0); err == nil {
		t.Error("damaged answers were written over")
	}
}

// The answer is given through the action a surface offers.
func TestActAnswersAFrictionFinding(t *testing.T) {
	dir := history(t, 14, 0, always)
	r := findings.Compute(withAt(findings.Inputs{}, dir, now))
	got, err := findings.Act(r, globKey, findings.ActTipFixed, findings.ActEnv{Friction: AnswersIn(dir), Now: now})
	if err != nil || got.Answer != findings.AnswerFixed || got.Tip != globKey {
		t.Fatalf("acted = %+v, %v", got, err)
	}
	wantShown(t, dir, now, gnuKey)
}

// Told about a result in another repository, an agent reads no name.
func TestAResultForAnAgentNamesNoOtherRepository(t *testing.T) {
	dir := history(t, 14, 20, func(int) map[domain.Class]int { return map[domain.Class]int{domain.DeniedByRule: 3} })
	say(t, dir, denyKey, findings.AnswerFixed, now)
	at := now.AddDate(0, 0, 15)
	wantShown(t, dir, at, denyKey)
	for _, when := range []time.Time{now.AddDate(0, 0, -1), at} {
		in := withAt(findings.Inputs{}, dir, when)
		if when.Before(now) {
			in.FrictionStates = nil // before the answer
		}
		b, err := json.Marshal(findings.Compute(in).ForAgent(func() string { return "" }))
		if err != nil {
			t.Fatal(err)
		}
		if s := strings.ToLower(string(b)); strings.Contains(s, "own/repo") || strings.Contains(s, "own:repo") || !strings.Contains(s, "one repository") {
			t.Errorf("an agent reads: %s", b)
		}
	}
}

// A fix that is still too early to judge is not shown as a finding; the
// list says it is followed, since when and what it waits for.
func TestTheListSaysWhatIsFollowed(t *testing.T) {
	dir := history(t, 14, 40, onlyGlobs(3, 0))
	if got, err := AnswersIn(dir).List(now); err != nil || len(got) != 0 {
		t.Fatalf("before any answer: %+v, %v", got, err)
	}
	say(t, dir, globKey, findings.AnswerFixed, now)
	list := func(at time.Time) Answered {
		t.Helper()
		got, err := AnswersIn(dir).List(at)
		if err != nil || len(got) != 1 {
			t.Fatalf("list = %+v, %v", got, err)
		}
		return got[0]
	}
	if a := list(now.AddDate(0, 0, 5)); a.Key != globKey || !a.At.Equal(now) || a.Status != "too early to tell: 4 of 14 days since" {
		t.Errorf("day 5: %+v", a)
	}
	if a := list(now.AddDate(0, 0, 15)); a.Status != "fell to 0.0 per 1,000 calls, from 30.0" {
		t.Errorf("day 15: %+v", a)
	}
	if got, _ := AnswersIn(dir).List(now.AddDate(0, 0, 80)); len(got) != 0 {
		t.Errorf("a fix no longer followed is listed: %+v", got)
	}

	// A tool hardly used since: two weeks are not enough.
	quiet := history(t, 14, 0, onlyGlobs(3, 0))
	say(t, quiet, globKey, findings.AnswerFixed, now)
	got, err := AnswersIn(quiet).List(now.AddDate(0, 0, 30))
	if err != nil || len(got) != 1 || got[0].Status != "too early to tell: too few calls since, 0 of the 334 it takes" {
		t.Errorf("quiet: %+v, %v", got, err)
	}

	// A snooze is listed while it lasts.
	until := say(t, dir, globKey, findings.AnswerSnoozed, now)
	if a := list(now); !strings.HasPrefix(a.Status, "hidden until ") {
		t.Errorf("snoozed: %+v", a)
	}
	if got, _ := AnswersIn(dir).List(until.Add(time.Hour)); len(got) != 0 {
		t.Errorf("an ended snooze is listed: %+v", got)
	}
}
