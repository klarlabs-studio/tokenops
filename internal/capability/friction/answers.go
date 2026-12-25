package friction

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/findings"
	domain "go.klarlabs.de/tokenops/internal/contexts/coaching/friction"
	"go.klarlabs.de/tokenops/internal/infra/jsonfile"
)

// answersFile holds the operator's answers, beside their dismissals and
// not in the cache: they are not derived from anything. They name
// repositories, so they are not in the coach's ledger either, which more
// readers share.
const answersFile = "friction-answers.json"

// JudgeDays is how many days after a fix it is judged at the earliest.
const JudgeDays = domain.JudgeDays

const (
	// ackFor is how long a seen finding stays away: until the window it
	// was seen in has passed.
	ackFor = domain.WindowDays * 24 * time.Hour
	// DefaultSnooze is how long a snooze lasts when none is named.
	DefaultSnooze = 7 * 24 * time.Hour
	// resultFor is how long a result that asks for nothing is shown.
	resultFor = 7 * 24 * time.Hour
	// fixedFor is how long a fix is followed: while the days before it
	// are kept.
	fixedFor = (keepDays - domain.WindowDays - 1) * 24 * time.Hour
)

// answer is the operator's last answer to one finding.
type answer struct {
	Key    string `json:"key"`
	Class  string `json:"class"`
	Repo   string `json:"repo,omitempty"`
	Answer string `json:"answer"`
	// At is when it was given: for a fix, the day it is judged from.
	At    time.Time `json:"at"`
	Until time.Time `json:"until,omitzero"`
}

// ErrNoMistake is an answer to a mistake that is not in the counts.
var ErrNoMistake = errors.New("no repeated mistake is counted under this id")

// Answers keeps what the operator answered. It is findings.FrictionAnswers.
type Answers struct {
	// path is the file; dir holds the counts.
	path, dir string
}

// AnswersIn is the answers that go with the counts under the cache
// directory dir.
func AnswersIn(dir string) Answers {
	return Answers{path: filepath.Join(filepath.Dir(dir), answersFile), dir: dir}
}

func (a Answers) load() ([]answer, error) {
	b, err := os.ReadFile(a.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []answer
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("read %s: %w", a.path, err)
	}
	return out, nil
}

// Answer records what the operator says to the mistake key names, replacing
// an earlier answer to it, and returns when a snooze ends. A snooze lasts
// d, or DefaultSnooze.
func (a Answers) Answer(key, word string, now time.Time, d time.Duration) (time.Time, error) {
	all, err := a.load()
	if err != nil {
		return time.Time{}, err
	}
	c, err := a.find(key, all, now)
	if err != nil {
		return time.Time{}, err
	}
	next := answer{Key: key, Class: c.Class.String(), Repo: c.Repo, Answer: word, At: now.UTC()}
	switch word {
	case findings.AnswerFixed, findings.AnswerExpected:
	case findings.AnswerAcknowledged:
		next.Until = next.At.Add(ackFor)
	case findings.AnswerSnoozed:
		if d <= 0 {
			d = DefaultSnooze
		}
		next.Until = next.At.Add(d)
	default:
		return time.Time{}, fmt.Errorf("%q is not an answer to a repeated mistake", word)
	}
	kept := make([]answer, 0, len(all)+1)
	for _, x := range all {
		if x.Key != key {
			kept = append(kept, x)
		}
	}
	b, err := json.Marshal(append(kept, next))
	if err != nil {
		return time.Time{}, err
	}
	if err := os.MkdirAll(filepath.Dir(a.path), 0o700); err != nil {
		return time.Time{}, err
	}
	return next.Until, jsonfile.WriteAtomic(a.path, b, 0o600)
}

// find is the mistake key names, in the window's counts or, when it has
// not happened in it, an earlier answer.
func (a Answers) find(key string, all []answer, now time.Time) (domain.Count, error) {
	r, err := Report(a.dir, now)
	if err != nil {
		return domain.Count{}, err
	}
	for _, c := range r.Counts {
		if c.Class.Reportable() && c.Key() == key {
			return c, nil
		}
	}
	for _, x := range all {
		if c, ok := domain.ParseClass(x.Class); ok && x.Key == key {
			return domain.Count{Class: c, Repo: x.Repo}, nil
		}
	}
	return domain.Count{}, fmt.Errorf("%w: %q", ErrNoMistake, key)
}

// Answered is one answer still in force.
type Answered struct {
	Key, Answer string
	At          time.Time
	// PerRepository is whether Key names a repository.
	PerRepository bool
	// Status says what the answer does now: for a fix, the result or what
	// it waits for.
	Status string
}

// List is the answers in force at now, in the order they were given. A fix
// too early to judge is shown nowhere else.
func (a Answers) List(now time.Time) ([]Answered, error) {
	all, err := a.load()
	if err != nil {
		return nil, err
	}
	days, err := Read(a.dir)
	if err != nil {
		return nil, err
	}
	var out []Answered
	for _, x := range all {
		c, ok := domain.ParseClass(x.Class)
		if !ok {
			continue
		}
		e := Answered{Key: x.Key, Answer: x.Answer, At: x.At, PerRepository: c.PerRepository()}
		switch {
		case x.Answer == findings.AnswerExpected:
			e.Status = "not shown again"
		case x.Answer == findings.AnswerFixed && now.Sub(x.At) <= fixedFor:
			e.Status = progress(domain.Judge(days, c, x.Repo, x.At, now))
		case now.Before(x.Until):
			e.Status = "hidden until " + x.Until.Local().Format("Mon 2 Jan 15:04")
		default:
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// progress says where a fix stands.
func progress(o domain.Outcome) string {
	rates := fmt.Sprintf("%.1f per 1,000 calls, from %.1f", o.After.Rate(), o.Before.Rate())
	switch o.Verdict {
	case domain.Fell:
		return "fell to " + rates
	case domain.NotFallen:
		return "no clear fall: " + rates
	case domain.NotMeasured:
		return "cannot be measured"
	case domain.TooEarly:
	}
	if n := o.After.Days(); n < domain.JudgeDays {
		return fmt.Sprintf("too early to tell: %d of %d days since", n, domain.JudgeDays)
	}
	return fmt.Sprintf("too early to tell: too few calls since, %d of the %d it takes", o.After.Calls, o.Before.CallsNeeded())
}

// states are what the answers mean for the findings at now.
func states(all []answer, days []domain.Day, now time.Time) map[string]findings.FrictionState {
	out := map[string]findings.FrictionState{}
	for _, x := range all {
		switch x.Answer {
		case findings.AnswerExpected:
			out[x.Key] = findings.FrictionState{Hidden: true}
		case findings.AnswerAcknowledged, findings.AnswerSnoozed:
			if now.Before(x.Until) {
				out[x.Key] = findings.FrictionState{Hidden: true}
			}
		case findings.AnswerFixed:
			if s, ok := fixedState(x, days, now); ok {
				out[x.Key] = s
			}
		}
	}
	return out
}

func fixedState(x answer, days []domain.Day, now time.Time) (findings.FrictionState, bool) {
	c, ok := domain.ParseClass(x.Class)
	if !ok || now.Sub(x.At) > fixedFor {
		return findings.FrictionState{}, false
	}
	o := domain.Judge(days, c, x.Repo, x.At, now)
	if o.Verdict == domain.TooEarly {
		return findings.FrictionState{Hidden: true}, true
	}
	if o.Verdict != domain.NotFallen {
		// Nothing is asked of the operator: told for a week, and after
		// that the mistake is counted like any other.
		if to, err := time.Parse(time.DateOnly, o.After.To); err != nil || now.Sub(to.AddDate(0, 0, 1)) > resultFor {
			return findings.FrictionState{}, false
		}
	}
	return findings.FrictionState{Class: c, Repo: x.Repo, FixedAt: x.At, Outcome: &o}, true
}

// With is in with the counts under dir and what the operator answered, for
// a surface on this machine. Counts that cannot be read leave the friction
// finding out; answers that cannot be read hide nothing.
func With(in findings.Inputs, dir string) findings.Inputs {
	return withAt(in, dir, time.Now())
}

func withAt(in findings.Inputs, dir string, now time.Time) findings.Inputs {
	days, err := Read(dir)
	if err != nil {
		return in
	}
	r := domain.Compute(days, now)
	in.Friction = &r
	all, _ := AnswersIn(dir).load()
	in.FrictionStates = states(all, days, now)
	// One hidden in the menu bar gives its place to the next.
	hidden, _ := findings.DismissalsIn(dir).Load(now)
	for _, d := range hidden {
		if s, ok := in.FrictionStates[d.Key]; strings.HasPrefix(d.Key, findings.KindFriction+":") && (!ok || !s.Hidden) {
			s.Dismissed = true
			in.FrictionStates[d.Key] = s
		}
	}
	return in
}
