package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// usageEvent is one request a fakeSpendDaemon holds.
type usageEvent struct {
	at       time.Time
	tokens   int64
	model    string
	unpriced bool
}

// fakeSpendDaemon answers GET /api/spend/summary over the events it
// holds, with the daemon's window rules: since is inclusive and accepts
// RFC 3339 or a duration back from now, until is exclusive and RFC 3339.
type fakeSpendDaemon struct {
	mu     sync.Mutex
	events []usageEvent
	// queries are the since/until pairs asked for, in order.
	queries []string
	// failSpans fails every bounded read shorter than a day.
	failSpans bool
}

func (f *fakeSpendDaemon) add(e usageEvent) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
}

func (f *fakeSpendDaemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/spend/summary" {
		_, _ = w.Write([]byte(`{"rows":[]}`))
		return
	}
	q := r.URL.Query()
	since, err := windowEdge(q.Get("since"))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var until time.Time
	if u := q.Get("until"); u != "" {
		if until, err = time.Parse(time.RFC3339Nano, u); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q.Get("since")+".."+q.Get("until"))
	if f.failSpans && !until.IsZero() && until.Sub(since) < 24*time.Hour {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	var (
		requests, tokens int64
		unpriced         = map[string]int64{}
	)
	for _, e := range f.events {
		if e.at.Before(since) || (!until.IsZero() && !e.at.Before(until)) {
			continue
		}
		requests++
		tokens += e.tokens
		if e.unpriced {
			unpriced[e.model]++
		}
	}
	type unpricedModel struct {
		Provider string
		Model    string
		Requests int64
	}
	type summary struct {
		Requests         int64
		TotalTokens      int64
		CostUSD          float64
		APIEquivalentUSD float64
		Unpriced         []unpricedModel
	}
	body := struct {
		Summary summary `json:"summary"`
	}{summary{Requests: requests, TotalTokens: tokens, Unpriced: []unpricedModel{}}}
	for m, n := range unpriced {
		body.Summary.Unpriced = append(body.Summary.Unpriced, unpricedModel{"fireworks", m, n})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

// windowEdge reads a since parameter as the daemon does.
func windowEdge(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return time.Time{}, err
	}
	return time.Now().Add(-d), nil
}

func menubarOver(t *testing.T, f *fakeSpendDaemon) *menubar {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	d := &daemon{urlFile: filepath.Join(t.TempDir(), "daemon.url"), hc: srv.Client()}
	if err := os.WriteFile(d.urlFile, []byte(`{"url":"`+srv.URL+`","dashboard_token":"tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return &menubar{daemon: d}
}

const fireworksGlance = `{"plan_headroom":{"reports":[{"provider":"fireworks"}]}}`

// The 30 days hold today: however today's figure grows between two reads
// of the 30 days, the 30-day total is never below it. Fireworks read
// "Today tokens 7M, Last 30 days tokens 6M" (#1100): the 30 days were
// kept for ten minutes while today was read every minute.
func TestCostsNeverShowFewerTokensOver30DaysThanToday(t *testing.T) {
	f := &fakeSpendDaemon{}
	now := time.Now()
	f.add(usageEvent{at: now.Add(-3 * 24 * time.Hour), tokens: 500_000})
	f.add(usageEvent{at: now.Add(-time.Hour), tokens: 6_000_000})
	m := menubarOver(t, f)
	first := m.costs(context.Background(), json.RawMessage(fireworksGlance))["fireworks"]
	if first.Today.Tokens != 6_000_000 || first.Last30.Tokens != 6_500_000 {
		t.Fatalf("first read: today %d, 30 days %d; want 6000000 and 6500000", first.Today.Tokens, first.Last30.Tokens)
	}
	// A million more today, read before the 30 days are read again.
	f.add(usageEvent{at: time.Now(), tokens: 1_000_000})
	second := m.costs(context.Background(), json.RawMessage(fireworksGlance))["fireworks"]
	if second.Today.Tokens != 7_000_000 {
		t.Fatalf("today = %d, want 7000000", second.Today.Tokens)
	}
	if second.Last30.Tokens < second.Today.Tokens {
		t.Errorf("30 days %d < today %d", second.Last30.Tokens, second.Today.Tokens)
	}
	if second.Last30.Tokens != 7_500_000 {
		t.Errorf("30 days = %d, want 7500000: the days before today plus today", second.Last30.Tokens)
	}
}

// Today and the 30 days split at one instant, now less 24 hours: a request
// made at that instant is today's, and is counted once in the 30 days; one
// a nanosecond earlier is only the 30 days'. The 30 days start 720 hours
// before now, that instant included.
func TestCostsSplitTodayAndThe30DaysAtOneBoundary(t *testing.T) {
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	dayStart := now.Add(-24 * time.Hour)
	f := &fakeSpendDaemon{}
	f.add(usageEvent{at: now.Add(-720 * time.Hour), tokens: 1})
	f.add(usageEvent{at: now.Add(-720*time.Hour - time.Nanosecond), tokens: 1000}) // before the 30 days
	f.add(usageEvent{at: dayStart.Add(-time.Nanosecond), tokens: 20})
	f.add(usageEvent{at: dayStart, tokens: 300})
	f.add(usageEvent{at: now.Add(-time.Nanosecond), tokens: 4000})
	m := menubarOver(t, f)
	c := m.costsAt(context.Background(), json.RawMessage(fireworksGlance), now)["fireworks"]
	if c.Today.Tokens != 4300 {
		t.Errorf("today = %d, want 4300 (the boundary's request and the last)", c.Today.Tokens)
	}
	if c.Last30.Tokens != 4321 {
		t.Errorf("30 days = %d, want 4321 (each request once)", c.Last30.Tokens)
	}
	if c.Last30.Requests != 4 || c.Today.Requests != 2 {
		t.Errorf("requests: today %d, 30 days %d; want 2 and 4", c.Today.Requests, c.Last30.Requests)
	}
	want := []string{
		dayStart.Format(time.RFC3339Nano) + "..",
		now.Add(-720*time.Hour).Format(time.RFC3339Nano) + ".." + dayStart.Format(time.RFC3339Nano),
	}
	f.mu.Lock()
	got := append([]string(nil), f.queries...)
	f.mu.Unlock()
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("windows read %q, want %q", got, want)
	}
}

// The models without a list price are kept by name, today's and the
// earlier days' together, so the cost tile can say which one it is.
func TestCostsNameTheUnpricedModels(t *testing.T) {
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	f := &fakeSpendDaemon{}
	model := "accounts/fireworks/models/qwen9-coder"
	f.add(usageEvent{at: now.Add(-48 * time.Hour), tokens: 10, model: model, unpriced: true})
	f.add(usageEvent{at: now.Add(-time.Hour), tokens: 10, model: model, unpriced: true})
	f.add(usageEvent{at: now.Add(-time.Hour), tokens: 10, model: "kimi-k3"})
	m := menubarOver(t, f)
	c := m.costsAt(context.Background(), json.RawMessage(fireworksGlance), now)["fireworks"]
	if c.Today.Unpriced != 1 || len(c.Today.UnpricedModels) != 1 || c.Today.UnpricedModels[0] != (unpricedModel{Model: model, Requests: 1}) {
		t.Errorf("today = %+v", c.Today)
	}
	if c.Last30.Unpriced != 2 || len(c.Last30.UnpricedModels) != 1 || c.Last30.UnpricedModels[0] != (unpricedModel{Model: model, Requests: 2}) {
		t.Errorf("30 days = %+v", c.Last30)
	}
}

// A share that is not a number is never drawn as one: left is 100 for
// NaN (nothing measured as used), and an infinite share is clamped.
func TestLeftIsAlwaysAShare(t *testing.T) {
	for used, want := range map[float64]float64{math.NaN(): 100, math.Inf(1): 0, math.Inf(-1): 100, 0: 100, 12.5: 87.5, 140: 0} {
		if got := left(used); got != want {
			t.Errorf("left(%v) = %v, want %v", used, got, want)
		}
	}
}

// While the days before today are kept, the span between the instant they
// end and the start of today's 24 hours is read on its own: a request in
// it is in neither the kept days nor today, and was dropped from the 30
// days for up to monthEvery after each read of them.
func TestCostsKeepTheSpanBetweenTheKeptDaysAndToday(t *testing.T) {
	at := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	f := &fakeSpendDaemon{}
	f.add(usageEvent{at: at.Add(-24*time.Hour + 5*time.Minute), tokens: 5_000_000})
	f.add(usageEvent{at: at.Add(-time.Hour), tokens: 1000})
	m := menubarOver(t, f)
	g := json.RawMessage(fireworksGlance)
	first := m.costsAt(context.Background(), g, at)["fireworks"]
	if first.Last30.Tokens != 5_001_000 {
		t.Fatalf("at the read: 30 days = %d, want 5001000", first.Last30.Tokens)
	}
	later := m.costsAt(context.Background(), g, at.Add(9*time.Minute))["fireworks"]
	if later.Today.Tokens != 1000 {
		t.Fatalf("nine minutes on: today = %d, want 1000", later.Today.Tokens)
	}
	if later.Last30.Tokens != 5_001_000 || later.Last30Unread {
		t.Errorf("nine minutes on: 30 days = %d (unread %v), want 5001000", later.Last30.Tokens, later.Last30Unread)
	}
	f.mu.Lock()
	queries := strings.Join(f.queries, " ")
	f.mu.Unlock()
	want := at.Add(-24*time.Hour).Format(time.RFC3339Nano) + ".." + at.Add(9*time.Minute-24*time.Hour).Format(time.RFC3339Nano)
	if !strings.Contains(queries, want) {
		t.Errorf("the span %q was not read; read %q", want, queries)
	}
}

// When the span cannot be read, the 30 days are marked unread rather than
// shown short of it.
func TestCostsMarkThe30DaysUnreadWhenTheSpanFails(t *testing.T) {
	at := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	f := &fakeSpendDaemon{}
	f.add(usageEvent{at: at.Add(-time.Hour), tokens: 1000})
	m := menubarOver(t, f)
	g := json.RawMessage(fireworksGlance)
	if c := m.costsAt(context.Background(), g, at)["fireworks"]; c.Last30Unread {
		t.Fatalf("first read unread: %+v", c)
	}
	f.mu.Lock()
	f.failSpans = true
	f.mu.Unlock()
	c := m.costsAt(context.Background(), g, at.Add(9*time.Minute))["fireworks"]
	if !c.Last30Unread || c.Last30.Tokens != 0 || c.Today.Tokens != 1000 {
		t.Errorf("cost = %+v, want today and the 30 days marked unread", c)
	}
}
