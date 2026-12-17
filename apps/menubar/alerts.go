package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// alertSteps are the shares left at which a window alerts: low, nearly
// gone, used up. Each alerts once on the way down.
var alertSteps = []float64{20, 5, 0}

// note is one desktop notification.
type note struct {
	Title, Body string
}

// alerter turns successive glances into notifications: a window crossing
// a step on the way down, and one that had alerted coming back after its
// reset. It remembers each window's step between readings, and stays
// quiet on the first reading so an app opened at login does not repeat
// what was already true.
type alerter struct {
	steps  map[string]int
	primed bool
}

// measure is one window, or a spend limit, as an alert sees it.
type measure struct {
	key, words string
	used       float64
	resetsIn   string
	pace       *pace
}

// observe reads a glance and returns what to notify about.
func (a *alerter) observe(raw json.RawMessage) []note {
	var g glanceView
	if json.Unmarshal(raw, &g) != nil || g.PlanHeadroom.Error != "" {
		return nil
	}
	if a.steps == nil {
		a.steps = map[string]int{}
	}
	var out []note
	for _, r := range g.PlanHeadroom.Reports {
		if n, ok := a.reading(r); ok {
			out = append(out, n)
		}
	}
	for _, m := range measures(g) {
		step, prev := stepOf(m.used), a.steps[m.key]
		a.steps[m.key] = step
		switch {
		case !a.primed:
		case step > prev:
			out = append(out, warning(m, step))
		case step == 0 && prev > 0:
			out = append(out, note{Title: m.words + " has reset", Body: fmt.Sprintf("%.0f%% left.", left(m.used))})
		}
	}
	a.primed = true
	return out
}

// reading notes a plan whose every window has gone stale, or whose spend
// figure has when the vendor reports no window, and its return: its share
// is the last one read, so the operator should know it is not being
// watched (ADR 0011). Each change is said once.
func (a *alerter) reading(r report) (note, bool) {
	stopped, shows := 1, "windows show"
	switch {
	case len(r.Windows) > 0:
		for _, w := range r.Windows {
			if !w.Stale {
				stopped = 0
			}
		}
	case r.SpendLimitUSD > 0:
		shows = "spend shows"
		if !r.staleSpend() {
			stopped = 0
		}
	default:
		return note{}, false
	}
	key := r.Provider + "/reading"
	prev := a.steps[key]
	a.steps[key] = stopped
	name := shortName(r.Provider)
	switch {
	case !a.primed || stopped == prev:
		return note{}, false
	case stopped == 1:
		body := "Its " + shows + " the last reading. `tokenops status` names the source that stopped."
		if r.Provider == "anthropic" {
			body = "Sign in to claude.ai in your browser, or run `tokenops vendor-usage setup claude-subscription`."
		}
		return note{Title: name + "'s plan reading stopped", Body: body}, true
	}
	return note{Title: name + "'s plan reading is back"}, true
}

// measures lists every window of every plan, and the spend limit of a
// plan the vendor reports no window for.
func measures(g glanceView) []measure {
	var out []measure
	for _, r := range g.PlanHeadroom.Reports {
		name := shortName(r.Provider)
		for _, w := range r.Windows {
			if w.Stale || w.Lapsed {
				// The last share read before its source stopped, or before
				// the window reset: alerting on it would announce a change
				// nobody measured.
				continue
			}
			out = append(out, measure{
				key: r.Provider + "/" + w.Name + "/" + w.VendorLabel, words: name + " " + windowWords(w.Name),
				used: w.UsedPct, resetsIn: w.ResetsIn, pace: w.Pace,
			})
		}
		// A spend figure whose reader has stopped is no more a measure
		// than a window's.
		if len(r.Windows) == 0 && r.SpendLimitUSD > 0 && !r.staleSpend() {
			words := name + " spend limit"
			if r.SpendScope == "account" {
				words = name + " account spend limit (" + r.SpendScopeLabel + ")"
			}
			out = append(out, measure{key: r.Provider + "/spend", words: words, used: r.SpendPct})
		}
	}
	return out
}

// stepOf is how many alert steps a share used has crossed.
func stepOf(used float64) int {
	n := 0
	for _, s := range alertSteps {
		if left(used) <= s {
			n++
		}
	}
	return n
}

// warning words a window that has crossed a step.
func warning(m measure, step int) note {
	resets := ""
	if m.resetsIn != "" {
		resets = "resets in " + humanDuration(m.resetsIn) + "."
	}
	if step == len(alertSteps) {
		return note{Title: m.words + " is used up", Body: capitalize(resets)}
	}
	body := resets
	if p := m.pace; p != nil && !p.LastsToReset && p.RunsOutInNs > 0 {
		body = strings.TrimSuffix(fmt.Sprintf("Runs out in %s %s; %s", humanDuration(time.Duration(p.RunsOutInNs).String()), rateWords(p.Basis), resets), "; ")
	}
	return note{Title: fmt.Sprintf("%s: %.0f%% left", m.words, math.Floor(left(m.used))), Body: capitalize(body)}
}

// rateWords names the rate a forecast projects, in the words the daemon's
// surfaces use (plans.RateWords): this module does not import the daemon's.
func rateWords(basis string) string {
	if basis == "recent" {
		return "at the last hour's rate"
	}
	return "at this pace"
}

// windowWords names a window in a sentence: "weekly window".
func windowWords(name string) string {
	if model, ok := strings.CutPrefix(name, "week ("); ok {
		return strings.TrimSuffix(model, ")") + " weekly window"
	}
	switch name {
	case "5h":
		return "session window"
	case "week":
		return "weekly window"
	case "day":
		return "daily window"
	case "month":
		return "monthly window"
	}
	if strings.HasSuffix(name, "limit") || strings.HasSuffix(name, "credits") {
		return name
	}
	return name + " window"
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// settings are the menu bar's own preferences.
type settings struct {
	// Alerts is whether windows notify; nil is on.
	Alerts *bool `json:"alerts,omitempty"`
	// Ring is the provider whose plan the icon shows; empty is Auto, the
	// tightest plan across every one.
	Ring string `json:"ring,omitempty"`
	// Open is true while the app runs and false once the person quits it
	// from its menu; nil from an app that did not record it. Every daemon
	// start reads it to reopen the app (internal/infra/menubarapp.Wanted
	// reads the same keys): when recorded it decides alone, and only when
	// it is nil does LaunchAtLogin.
	Open *bool `json:"open,omitempty"`
	// LaunchAtLogin mirrors the Launch at Login item.
	LaunchAtLogin bool `json:"launch_at_login,omitempty"`
}

func (s settings) alertsOn() bool { return s.Alerts == nil || *s.Alerts }

// settingsPath is where the menu bar keeps its preferences.
func settingsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "TokenOps", "menubar.json"), nil
}

// loadSettings reads the preferences; a missing or unreadable file is the
// defaults.
func loadSettings(path string) settings {
	var s settings
	b, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

func saveSettings(path string, s settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
