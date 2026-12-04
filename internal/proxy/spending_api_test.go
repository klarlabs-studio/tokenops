package proxy

import (
	"net/http"
	"strings"
	"testing"
)

func TestPRBatchRequiresRecordedRepository(t *testing.T) {
	store, done := seedAnalyticsStore(t)
	defer done()
	url := "http://" + startAnalyticsProxy(t, store) + "/api/spend/pr-batch"
	for _, tc := range []struct {
		body string
		want int
	}{
		{body: `{"repo":"/some/checkout"}`, want: http.StatusBadRequest},
		{body: `{"workflow_id":"missing","merge_shas":["a","b"],"windows":[{"start":"2026-12-03T00:00:00Z","end":"2026-12-04T00:00:00Z"}]}`, want: http.StatusUnprocessableEntity},
	} {
		resp, err := http.Post(url, "application/json", strings.NewReader(tc.body))
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("POST %s = %d, want %d", tc.body, resp.StatusCode, tc.want)
		}
	}
}

func TestSpendingRoutesAnswer(t *testing.T) {
	store, done := seedAnalyticsStore(t)
	defer done()
	base := "http://" + startAnalyticsProxy(t, store)

	top := getJSON(t, base+"/api/spend/top?by=workflow&top=1")
	if top["by"] != "workflow" || len(top["top"].([]any)) != 1 {
		t.Errorf("top = %v", top)
	}
	burn := getJSON(t, base+"/api/spend/burn-rate?hours=6")
	if burn["hours"] != float64(6) || burn["tokens"] != float64(3600) {
		t.Errorf("burn = %v", burn)
	}
	units := getJSON(t, base+"/api/spend/units?since=168h")
	for _, k := range []string{"commits", "merged_prs", "outcomes", "achieved_outcomes", "classes", "baseline_since"} {
		if _, ok := units[k]; !ok {
			t.Errorf("units has no %q: %v", k, units)
		}
	}
	wasted := getJSON(t, base+"/api/spend/waste?since=168h")
	for _, k := range []string{"usage", "avoidable", "classes", "realized", "guardrails", "attribution"} {
		if _, ok := wasted[k]; !ok {
			t.Errorf("waste has no %q: %v", k, wasted)
		}
	}
	if card := getJSON(t, base+"/api/scorecard?since_days=7"); card == nil {
		t.Error("no scorecard")
	}
	pricing := getJSON(t, base+"/api/pricing?provider=anthropic&limit=2")
	if rates, _ := pricing["rates"].([]any); len(rates) == 0 || len(rates) > 2 {
		t.Errorf("pricing = %v", pricing)
	}
	for _, bad := range []string{"/api/spend/top?by=colour", "/api/spend/units?since=yesterday", "/api/spend/waste?since=yesterday", "/api/spend/burn-rate?hours=x", "/api/pricing?limit=x"} {
		resp, err := http.Get(base + bad)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", bad, resp.StatusCode)
		}
	}
}

func TestDecisionRoutesAnswer(t *testing.T) {
	store, done := seedAnalyticsStore(t)
	defer done()
	base := "http://" + startAnalyticsProxy(t, store)

	if p := getJSON(t, base+"/api/routing/proposals"); p["pending"] == nil {
		t.Errorf("proposals = %v", p)
	}
	resp, err := http.Get(base + "/api/decisions/decision:unknown")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown decision = %d, want 404", resp.StatusCode)
	}
}
