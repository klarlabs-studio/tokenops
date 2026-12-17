package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const glanceSample = `{"insight":{"level":"clear","summary":"Claude Max 20x recommends continuing."},
 "plan_headroom":{"reports":[
  {"provider":"anthropic","display":"Claude Max 20x","windows":[
    {"name":"5h","used_pct":6,"resets_in":"4h25m0s"},{"name":"week","used_pct":15,"resets_in":"146h45m0s"}]},
  {"provider":"openai","display":"ChatGPT Pro","windows":[{"name":"week","used_pct":49}]},
  {"provider":"fireworks","display":"Pay as you go","spend_usd":41.5,"spend_limit_usd":100,"spend_pct":41.5}]}}`

// The tray shows whatever stops work first, across every plan.
func TestStatusShowsTheBusiestWindow(t *testing.T) {
	st := statusOf([]byte(glanceSample), "")
	if st.Title != "Codex 51% left" || st.Pct != 49 || !st.Known {
		t.Fatalf("status %+v", st)
	}
	lines := st.Tooltip
	for _, want := range []string{"Claude · Weekly 85% left · resets in 6d 2h", "Claude · Session 94% left · resets in 4h 25m", "Codex · Weekly 51% left", "Fireworks · spend 59% left · $41.50 of $100 used"} {
		if !strings.Contains(lines, want) {
			t.Errorf("tooltip lacks %q:\n%s", want, lines)
		}
	}
}

// An unstarted window has no reset to count down to; the tooltip says it
// starts at the next request.
func TestStatusSaysAnUnstartedWindowStartsAtTheNextRequest(t *testing.T) {
	st := statusOf([]byte(`{"plan_headroom":{"reports":[{"provider":"openai","display":"ChatGPT Pro",
	 "windows":[{"name":"week","used_pct":0,"not_started":true}]}]}}`), "")
	if !strings.Contains(st.Tooltip, "Codex · Weekly 100% left · starts at your next request") || strings.Contains(st.Tooltip, "resets in") {
		t.Errorf("tooltip:\n%s", st.Tooltip)
	}
}

// The gauge follows the tightest window of any plan, and a stale reading
// is flagged rather than shown as a level.
func TestStatusIsTheTightestWindow(t *testing.T) {
	st := statusOf([]byte(`{"plan_headroom":{"reports":[
	  {"provider":"anthropic","windows":[{"name":"5h","used_pct":70},{"name":"week","used_pct":20}]},
	  {"provider":"openai","windows":[{"name":"week","used_pct":40}]}]}}`), "")
	if st.Pct != 70 || !st.Known || st.Stale {
		t.Errorf("status %+v", st)
	}
	st = statusOf([]byte(`{"plan_headroom":{"reports":[{"provider":"anthropic","windows":[{"name":"5h","used_pct":30,"stale":true}]}]}}`), "")
	if !st.Stale || gaugeLevel(st) != gaugeUnknown {
		t.Errorf("stale %+v", st)
	}
}

// A window that has reset since its reading is named in the tooltip and
// measures nothing: the gauge follows the windows that have been read.
func TestStatusLeavesOutAWindowThatHasReset(t *testing.T) {
	st := statusOf([]byte(`{"plan_headroom":{"reports":[
	  {"provider":"openai","windows":[{"name":"5h","used_pct":90,"lapsed":true},{"name":"week","used_pct":40}]}]}}`), "")
	if st.Pct != 40 || st.Title != "Codex 60% left" || !st.Known || st.Stale {
		t.Errorf("status %+v", st)
	}
	if !strings.Contains(st.Tooltip, "Codex · Session reset since it was last read") || strings.Contains(st.Tooltip, "10% left") {
		t.Errorf("tooltip:\n%s", st.Tooltip)
	}
	// Nothing read since: no level, and no "100% left" either.
	st = statusOf([]byte(`{"plan_headroom":{"reports":[{"provider":"openai","windows":[{"name":"5h","used_pct":90,"lapsed":true}]}]}}`), "")
	if gaugeLevel(st) != gaugeUnknown || strings.Contains(st.Title, "left") {
		t.Errorf("status %+v", st)
	}
}

func TestStatusWithNothingToShow(t *testing.T) {
	if st := statusOf([]byte(`{"plan_headroom":{"error":"plans_unconfigured","hint":"bind a plan"}}`), ""); st.Title != "—" || !strings.Contains(st.Tooltip, "bind a plan") || gaugeLevel(st) != gaugeUnknown {
		t.Errorf("unconfigured %+v", st)
	}
	if st := statusOf([]byte(`not json`), ""); st.Title != "—" {
		t.Errorf("garbage %+v", st)
	}
}

func TestHumanDuration(t *testing.T) {
	for in, want := range map[string]string{"146h45m0s": "6d 2h", "4h25m0s": "4h 25m", "12m30s": "13m", "nonsense": "nonsense"} {
		if got := humanDuration(in); got != want {
			t.Errorf("%s → %q, want %q", in, got, want)
		}
	}
}

// Empty strictly means used up; headroom never rounds down to empty, and
// only 100% left is full; unknown is its own state.
func TestGaugeLevel(t *testing.T) {
	for _, c := range []struct {
		name string
		st   status
		want int
	}{
		{"used up", status{Pct: 100, Known: true}, 0},
		{"over used", status{Pct: 130, Known: true}, 0},
		{"a sliver left", status{Pct: 99.9, Known: true}, 1},
		{"1% left", status{Pct: 99, Known: true}, 1},
		{"a quarter left", status{Pct: 75, Known: true}, 2},
		{"half left", status{Pct: 50, Known: true}, 4},
		{"just under full", status{Pct: 0.1, Known: true}, gaugeSteps - 1},
		{"nothing used", status{Pct: 0, Known: true}, gaugeSteps},
		{"stale", status{Pct: 10, Known: true, Stale: true}, gaugeUnknown},
		{"never read", status{}, gaugeUnknown},
		{"not a number", status{Pct: math.NaN(), Known: true}, gaugeUnknown},
	} {
		if got := gaugeLevel(c.st); got != c.want {
			t.Errorf("%s: level %d, want %d", c.name, got, c.want)
		}
	}
}

func TestTrayIconIsATemplateGauge(t *testing.T) {
	decode := func(level int) func(x, y int) uint32 {
		img, err := png.Decode(bytes.NewReader(trayIcon(level)))
		if err != nil || img.Bounds().Dx() != iconSize {
			t.Fatalf("icon %v %v", img, err)
		}
		return func(x, y int) uint32 { _, _, _, a := img.At(x, y).RGBA(); return a >> 8 }
	}
	full, empty, unknown, half := decode(gaugeSteps), decode(0), decode(gaugeUnknown), decode(gaugeSteps/2)
	if full(0, 0) != 0 || full(18, 2) != 0xff {
		t.Error("corner not transparent, or outline missing")
	}
	// Tank bottom, centre and just under the top of the tank.
	if full(18, 28) != 0xff || full(18, 18) != 0xff || full(18, 8) != 0xff {
		t.Error("full tank is not filled")
	}
	if empty(18, 2) != 0xff || empty(18, 28) != 0 || empty(18, 18) != 0 {
		t.Error("empty gauge is not an outline alone")
	}
	if half(18, 28) != 0xff || half(18, 12) != 0 {
		t.Errorf("half tank: bottom %x, upper %x", half(18, 28), half(18, 12))
	}
	if unknown(18, 18) != 0xff || unknown(18, 28) != 0 {
		t.Error("unknown shows a centre dot over an empty tank")
	}
	if string(trayIcon(0)) == string(trayIcon(gaugeUnknown)) {
		t.Error("empty and unknown must differ")
	}
}

// A new reading changes the tray: setTray is handed the icon of the new level.
func TestTrayFollowsTheReading(t *testing.T) {
	a := trayIcon(gaugeLevel(statusOf([]byte(`{"plan_headroom":{"reports":[{"provider":"anthropic","windows":[{"name":"week","used_pct":10}]}]}}`), "")))
	b := trayIcon(gaugeLevel(statusOf([]byte(`{"plan_headroom":{"reports":[{"provider":"anthropic","windows":[{"name":"week","used_pct":100}]}]}}`), "")))
	if string(a) == string(b) {
		t.Error("a used-up plan draws the same icon as a nearly full one")
	}
}

// The client sends the daemon's token, and tells a daemon that is not
// there from one that is slow.
func TestDaemonClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/slow" {
			time.Sleep(200 * time.Millisecond)
		}
		_, _ = w.Write([]byte(glanceSample))
	}))
	defer srv.Close()
	dir := t.TempDir()
	d := &daemon{urlFile: filepath.Join(dir, "daemon.url"), hc: &http.Client{Timeout: 50 * time.Millisecond}}
	ctx := context.Background()

	if _, err := d.glance(ctx); !errors.Is(err, errNoDaemon) {
		t.Fatalf("no url file: %v", err)
	}
	if err := os.WriteFile(d.urlFile, []byte(`{"url":"`+srv.URL+`","dashboard_token":"tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if g, err := d.glance(ctx); err != nil || !strings.Contains(string(g), "Claude Max 20x") {
		t.Fatalf("glance %s %v", g, err)
	}
	var out map[string]any
	if err := d.do(ctx, http.MethodGet, "/api/slow", nil, &out); !errors.Is(err, errSlow) {
		t.Errorf("slow daemon: %v", err)
	}
	srv.Close()
	if _, err := d.glance(ctx); !errors.Is(err, errNoDaemon) {
		t.Errorf("stopped daemon: %v", err)
	}
}

// Spend reads one provider's window, between two instants, and counts and
// names the requests whose model has no list price, which the money
// leaves out.
func TestSpendIn(t *testing.T) {
	since := time.Date(2026, 11, 17, 9, 30, 0, 500, time.UTC)
	until := since.Add(29 * 24 * time.Hour)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/api/spend/summary" || q.Get("provider") != "openai" ||
			q.Get("since") != "2026-11-17T09:30:00.0000005Z" || q.Get("until") != "2026-12-16T09:30:00.0000005Z" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"summary":{"Requests":10,"TotalTokens":2240000000,"CostUSD":0,"APIEquivalentUSD":5.83,
			"Unpriced":[{"Model":"gpt-6.1-sol","Requests":6},{"Model":"codex-auto-review","Requests":2}]}}`))
	}))
	defer srv.Close()
	dir := t.TempDir()
	d := &daemon{urlFile: filepath.Join(dir, "daemon.url"), hc: srv.Client()}
	if err := os.WriteFile(d.urlFile, []byte(`{"url":"`+srv.URL+`","dashboard_token":"tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := d.spendIn(context.Background(), "openai", since, until)
	if err != nil {
		t.Fatal(err)
	}
	want := spend{Tokens: 2240000000, APIEquivalent: 5.83, Requests: 10, Unpriced: 8,
		UnpricedModels: []unpricedModel{{"gpt-6.1-sol", 6}, {"codex-auto-review", 2}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("spend = %+v, want %+v", got, want)
	}
}

// The chart is a provider's days oldest first; the top model is the one
// with the most tokens over them.
func TestDailyAndTopModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/api/spend/series" || q.Get("provider") != "openai" || q.Get("bucket") != "day" || q.Get("since") != "720h" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if q.Get("group") == "model" {
			_, _ = w.Write([]byte(`{"rows":[{"GroupKey":"gpt-5.5","TotalTokens":300},{"GroupKey":"gpt-6","TotalTokens":250},{"GroupKey":"gpt-6","TotalTokens":100}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"rows":[{"BucketStart":"2026-10-05T00:00:00Z","TotalTokens":7,"APIEquivalentUSD":1.5},{"BucketStart":"2026-10-04T00:00:00Z","TotalTokens":3}]}`))
	}))
	defer srv.Close()
	d := &daemon{urlFile: filepath.Join(t.TempDir(), "daemon.url"), hc: srv.Client()}
	if err := os.WriteFile(d.urlFile, []byte(`{"url":"`+srv.URL+`","dashboard_token":"tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	days, err := d.daily(context.Background(), "openai")
	if err != nil || len(days) != 2 || days[0].Date != "2026-10-04" || days[1].Tokens != 7 || days[1].APIEquivalent != 1.5 {
		t.Fatalf("daily %+v %v", days, err)
	}
	if top, err := d.topModel(context.Background(), "openai"); err != nil || top != "gpt-6" {
		t.Errorf("top model %q %v", top, err)
	}
}

// Refresh asks the daemon to poll now. A refresh too soon after the last
// says when the next is allowed, and an older daemon without the route
// is not an error: the panel re-reads what it has.
func TestRefreshSources(t *testing.T) {
	answer := http.StatusAccepted
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/sources/refresh" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(answer)
		switch answer {
		case http.StatusAccepted:
			_, _ = w.Write([]byte(`{"requested":true,"pollers":9,"next_at":"2026-10-07T12:00:30Z"}`))
		case http.StatusTooManyRequests:
			_, _ = w.Write([]byte(`{"requested":false,"pollers":0,"next_at":"2026-10-07T12:00:30Z"}`))
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	d := &daemon{urlFile: filepath.Join(dir, "daemon.url"), hc: &http.Client{Timeout: time.Second}}
	if err := os.WriteFile(d.urlFile, []byte(`{"url":"`+srv.URL+`","dashboard_token":"tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if r, err := d.refreshSources(ctx); err != nil || !r.Requested || r.Pollers != 9 {
		t.Errorf("accepted: %+v %v", r, err)
	}
	answer = http.StatusTooManyRequests
	if r, err := d.refreshSources(ctx); err != nil || r.Requested || r.NextAt.IsZero() {
		t.Errorf("too soon: %+v %v", r, err)
	}
	answer = http.StatusNotFound
	if r, err := d.refreshSources(ctx); err != nil || r.Requested || !r.Unsupported {
		t.Errorf("older daemon: %+v %v", r, err)
	}
}

func TestRefreshNote(t *testing.T) {
	now := time.Date(2026, 10, 7, 12, 0, 10, 0, time.UTC)
	cases := map[string]sourcesRefresh{
		"Asked 9 readers to poll now; new readings arrive as they answer.": {Requested: true, Pollers: 9},
		"Refreshed moments ago; the next refresh is allowed in 20s.":       {NextAt: now.Add(20 * time.Second)},
		"This daemon cannot poll on demand; showing its latest readings.":  {Unsupported: true},
	}
	for want, r := range cases {
		if got := r.note(now); got != want {
			t.Errorf("note(%+v) = %q, want %q", r, got, want)
		}
	}
}

// A provider whose 30 days the daemon could not read still shows what
// today cost; the 30 days are marked unread rather than shown as zero.
func TestCostsKeepTodayWhenThe30DaysFail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/spend/summary" || r.URL.Query().Get("until") != "" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"summary":{"Requests":4,"TotalTokens":1000,"CostUSD":0,"APIEquivalentUSD":1.25}}`))
	}))
	defer srv.Close()
	dir := t.TempDir()
	d := &daemon{urlFile: filepath.Join(dir, "daemon.url"), hc: srv.Client()}
	if err := os.WriteFile(d.urlFile, []byte(`{"url":"`+srv.URL+`","dashboard_token":"tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &menubar{daemon: d}
	got := m.costs(context.Background(), json.RawMessage(`{"plan_headroom":{"reports":[{"provider":"openai"}]}}`))
	c, ok := got["openai"]
	if !ok {
		t.Fatalf("costs %+v: today's figure dropped with the 30 days", got)
	}
	if c.Today.Tokens != 1000 || c.Today.APIEquivalent != 1.25 || !c.Last30Unread || !reflect.DeepEqual(c.Last30, spend{}) {
		t.Errorf("cost = %+v, want today and the 30 days marked unread", c)
	}
}

// The 30 days are read once every monthEvery, today on every refresh.
func TestCostsReadThe30DaysEveryTenMinutes(t *testing.T) {
	var today, month int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		since, _ := time.Parse(time.RFC3339Nano, q.Get("since"))
		until, _ := time.Parse(time.RFC3339Nano, q.Get("until"))
		switch {
		case r.URL.Path == "/api/spend/summary" && q.Get("until") == "":
			today++
			_, _ = w.Write([]byte(`{"summary":{"Requests":4,"TotalTokens":1000}}`))
		case r.URL.Path == "/api/spend/summary" && until.Sub(since) < 24*time.Hour:
			// The span between the kept days and today: nothing in it.
			_, _ = w.Write([]byte(`{"summary":{}}`))
		case r.URL.Path == "/api/spend/summary":
			month++
			_, _ = w.Write([]byte(`{"summary":{"Requests":36,"TotalTokens":29000}}`))
		default:
			_, _ = w.Write([]byte(`{"rows":[]}`))
		}
	}))
	defer srv.Close()
	dir := t.TempDir()
	d := &daemon{urlFile: filepath.Join(dir, "daemon.url"), hc: srv.Client()}
	if err := os.WriteFile(d.urlFile, []byte(`{"url":"`+srv.URL+`","dashboard_token":"tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &menubar{daemon: d}
	g := json.RawMessage(`{"plan_headroom":{"reports":[{"provider":"openai"}]}}`)
	for range 3 {
		c := m.costs(context.Background(), g)["openai"]
		if c.Today.Tokens != 1000 || c.Last30.Tokens != 30000 || c.Last30Unread {
			t.Fatalf("cost = %+v", c)
		}
	}
	if today != 3 || month != 1 {
		t.Errorf("read today %d times and the 30 days %d times; want 3 and 1", today, month)
	}
	m.keepMonth("openai", monthCosts{at: time.Now().Add(-monthEvery), earlier: spend{Tokens: 29000}})
	m.costs(context.Background(), g)
	if month != 2 {
		t.Errorf("30 days older than %v were not read again", monthEvery)
	}
}

// A spend figure whose reader has stopped is the last one read: the
// tooltip says so and the gauge shows no level for it.
func TestStatusMarksASpendFigureItsReaderStoppedReplacing(t *testing.T) {
	at := func(stale bool, source string) status {
		return statusOf([]byte(fmt.Sprintf(`{"plan_headroom":{"reports":[{"provider":"fireworks","display":"Pay as you go",
		 "spend_usd":96,"spend_limit_usd":100,"spend_pct":96,"spend_source":%q,"spend_stale":%v}]}}`, source, stale)), "")
	}
	st := at(true, "vendor")
	if !st.Stale || !strings.Contains(st.Tooltip, "Fireworks · spend 4% left · $96 of $100 used when last read: its reader has stopped") {
		t.Errorf("status %+v", st)
	}
	if gaugeLevel(st) != gaugeUnknown {
		t.Errorf("gauge level %d for a figure nobody read", gaugeLevel(st))
	}
	for name, st := range map[string]status{"current": at(false, "vendor"), "an old balance beside a current spend": at(true, "estimate")} {
		if st.Stale || strings.Contains(st.Tooltip, "last read") || gaugeLevel(st) == gaugeUnknown {
			t.Errorf("%s: status %+v", name, st)
		}
	}
}

// The tooltip writes amounts and names windows as the panel does.
func TestTooltipWordsMatchThePanel(t *testing.T) {
	for _, tt := range []struct {
		v    float64
		want string
	}{{0, "$0"}, {40, "$40"}, {41.5, "$41.50"}, {12.345, "$12.35"}, {100, "$100"}, {2875.4, "$2,875"}, {1234567, "$1,234,567"}} {
		if got := dollars(tt.v); got != tt.want {
			t.Errorf("dollars(%v) = %q, want %q", tt.v, got, tt.want)
		}
	}
	for name, want := range map[string]string{"5h": "Session", "week": "Weekly", "week (Fable)": "Fable · weekly", "month": "Monthly", "day": "Day"} {
		if got := windowTitle(name); got != want {
			t.Errorf("windowTitle(%q) = %q, want %q", name, got, want)
		}
	}
}
