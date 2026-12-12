package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/headroom"
	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

type planEvents struct{ events []*eventschema.Envelope }

func (p planEvents) ReadEvents(context.Context, eventschema.EventType, time.Time) ([]*eventschema.Envelope, error) {
	return p.events, nil
}

func (p planEvents) CountBySource(context.Context, time.Time, time.Time) (map[string]int64, error) {
	return map[string]int64{}, nil
}

func getAPI(t *testing.T, s *Server, path string, into any) int {
	t.Helper()
	rec := httptest.NewRecorder()
	s.apiMux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
		t.Fatalf("GET %s: %v: %s", path, err, rec.Body.String())
	}
	return rec.Code
}

// No plan bound is an answer, in the same {error, hint} shape the MCP
// tools give, not a failure.
func TestPlanRoutesAnswerUnconfigured(t *testing.T) {
	s := New("127.0.0.1:0", WithPlans(func() headroom.Deps { return headroom.Deps{} }))
	for _, path := range []string{"/api/plans/headroom", "/api/plans/session-budget"} {
		var body struct{ Error, Hint string }
		if code := getAPI(t, s, path, &body); code != http.StatusOK || body.Error != headroom.ErrPlansUnconfigured || body.Hint == "" {
			t.Errorf("GET %s = %d %+v", path, code, body)
		}
	}
	var glance headroom.GlancePayload
	if code := getAPI(t, s, "/api/glance", &glance); code != http.StatusOK || glance.Insight.Level != "unavailable" {
		t.Errorf("GET /api/glance = %d %+v", code, glance.Insight)
	}
}

// The routes serve the vendor's windows the capability computes.
func TestPlanRoutesServeTheVendorWindows(t *testing.T) {
	now := time.Now().UTC()
	reading := &eventschema.Envelope{Source: "claude-code-statusline", Timestamp: now.Add(-time.Minute),
		Type: eventschema.EventTypePrompt, Payload: &eventschema.PromptEvent{Provider: eventschema.ProviderAnthropic},
		Attributes: map[string]string{
			"five_hour_used_pct": "72.00", "five_hour_reset_at": now.Add(time.Hour).Format(time.RFC3339),
			"granularity": "quota_snapshot",
		}}
	cfg := &config.Config{Plans: map[string]string{"anthropic": "claude-ultra"}}
	s := New("127.0.0.1:0", WithPlans(func() headroom.Deps {
		return headroom.Deps{Config: cfg, Reader: planEvents{[]*eventschema.Envelope{reading}}}
	}))

	var head headroom.HeadroomPayload
	if code := getAPI(t, s, "/api/plans/headroom", &head); code != http.StatusOK || len(head.Reports) != 1 {
		t.Fatalf("headroom = %d %+v", code, head)
	}
	if w := head.Reports[0].Windows; len(w) != 1 || w[0].UsedPct != 72 {
		t.Errorf("windows = %+v", w)
	}
	var budget headroom.BudgetPayload
	if code := getAPI(t, s, "/api/plans/session-budget", &budget); code != http.StatusOK || len(budget.Budgets) != 1 {
		t.Fatalf("session budget = %d %+v", code, budget)
	}
	if !s.ServesAPI(http.MethodGet, "/api/glance") || s.ServesAPI(http.MethodGet, "/api/nothing") {
		t.Error("ServesAPI does not reflect the routes")
	}
}

// GET /api/plans/advice answers from the capability `tokenops plan advise`
// and tokenops_glance (view=plan_advice) use; a bad period is a 400.
func TestPlanAdviceRoute(t *testing.T) {
	cfg := &config.Config{Plans: map[string]string{"anthropic": "claude-ultra"}}
	s := New("127.0.0.1:0", WithPlans(func() headroom.Deps {
		return headroom.Deps{Config: cfg, Reader: planEvents{}}
	}))
	var body headroom.AdvicePayload
	if code := getAPI(t, s, "/api/plans/advice?days=60", &body); code != http.StatusOK || body.Days != 60 || len(body.Providers) != 1 {
		t.Fatalf("advice = %d %+v", code, body)
	}
	if a := body.Providers[0]; a.Plan != "claude-ultra" || a.Confidence != "low" {
		t.Errorf("advice = %+v, want low confidence with no readings", a)
	}
	for _, bad := range []string{"/api/plans/advice?days=x", "/api/plans/advice?days=91"} {
		var e struct{ Error string }
		if code := getAPI(t, s, bad, &e); code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", bad, code)
		}
	}
}

// countedEvents is planEvents that counts its reads and takes delay over
// each, as a month of events read at background priority does.
type countedEvents struct {
	planEvents
	delay time.Duration
	reads atomic.Int32
}

func (c *countedEvents) ReadEvents(ctx context.Context, t eventschema.EventType, since time.Time) ([]*eventschema.Envelope, error) {
	c.reads.Add(1)
	time.Sleep(c.delay)
	return c.planEvents.ReadEvents(ctx, t, since)
}

// Plan headroom is answered from the glance the daemon holds: once warm it
// reads no events and answers at once, the same reports a computation
// gives, with when they were computed. It replayed the month of events on
// every request, and plan headroom took 12-14 s on a ready daemon (#1086).
func TestPlanHeadroomIsAnsweredFromTheGlance(t *testing.T) {
	now := time.Now().UTC()
	reading := &eventschema.Envelope{Source: "claude-code-statusline", Timestamp: now.Add(-time.Minute),
		Type: eventschema.EventTypePrompt, Payload: &eventschema.PromptEvent{Provider: eventschema.ProviderAnthropic},
		Attributes: map[string]string{
			"five_hour_used_pct": "72.00", "five_hour_reset_at": now.Add(time.Hour).Format(time.RFC3339),
			"granularity": "quota_snapshot",
		}}
	cfg := &config.Config{Plans: map[string]string{"anthropic": "claude-ultra"}}
	events := &countedEvents{planEvents: planEvents{[]*eventschema.Envelope{reading}}, delay: 50 * time.Millisecond}
	deps := func() headroom.Deps { return headroom.Deps{Config: cfg, Reader: events} }
	s := New("127.0.0.1:0", WithPlans(deps))

	var glance headroom.GlancePayload
	if code := getAPI(t, s, "/api/glance", &glance); code != http.StatusOK {
		t.Fatalf("glance = %d", code)
	}
	before := events.reads.Load()
	start := time.Now()
	var head headroom.HeadroomPayload
	if code := getAPI(t, s, "/api/plans/headroom", &head); code != http.StatusOK {
		t.Fatalf("headroom = %d %+v", code, head)
	}
	if took := time.Since(start); took > 40*time.Millisecond {
		t.Errorf("a warm headroom request took %s, more than one event read", took)
	}
	if n := events.reads.Load() - before; n != 0 {
		t.Errorf("a warm headroom request read events %d times", n)
	}
	if head.ComputedAt.IsZero() {
		t.Error("the answer does not say when it was computed")
	}

	direct, err := headroom.Compute(context.Background(), headroom.Deps{Config: cfg, Reader: planEvents{[]*eventschema.Envelope{reading}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := json.Marshal(direct.Payload().Reports)
	got, _ := json.Marshal(head.Reports)
	if string(got) != string(want) {
		t.Errorf("the glance's headroom differs from a computation:\n got %s\nwant %s", got, want)
	}
}

// With no recent glance (a start, nothing saved, or the saved one older
// than headroomMaxAge) headroom is computed alone: the request neither
// waits on a whole glance nor starts one. Waiting on the glance made a
// cold plan headroom many times slower than computing it.
func TestPlanHeadroomWithNoRecentGlanceIsComputedAlone(t *testing.T) {
	cfg := &config.Config{Plans: map[string]string{"anthropic": "claude-ultra"}}
	events := &countedEvents{}
	s := New("127.0.0.1:0", WithPlans(func() headroom.Deps { return headroom.Deps{Config: cfg, Reader: events} }))

	var head headroom.HeadroomPayload
	if code := getAPI(t, s, "/api/plans/headroom", &head); code != http.StatusOK || len(head.Reports) != 1 {
		t.Fatalf("cold headroom = %d %+v", code, head)
	}
	if events.reads.Load() == 0 || s.glances.running != nil || s.glances.ok {
		t.Fatalf("cold: read %d times, glance running %v, held %v; want computed alone",
			events.reads.Load(), s.glances.running != nil, s.glances.ok)
	}

	if code := getAPI(t, s, "/api/glance", &headroom.GlancePayload{}); code != http.StatusOK {
		t.Fatal("glance")
	}
	old := time.Now().UTC().Add(-time.Hour)
	s.glances.mu.Lock()
	s.glances.at = old
	s.glances.mu.Unlock()
	before := events.reads.Load()
	if code := getAPI(t, s, "/api/plans/headroom", &head); code != http.StatusOK {
		t.Fatalf("headroom = %d %+v", code, head)
	}
	if events.reads.Load() == before || !head.ComputedAt.After(old) {
		t.Errorf("answered the glance computed at %s, older than %s", head.ComputedAt, headroomMaxAge)
	}
}
