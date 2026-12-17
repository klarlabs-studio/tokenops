package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// errNoDaemon is a daemon that is not running, or never ran here.
var errNoDaemon = errors.New("the TokenOps daemon is not running")

// errSlow is a daemon that is running but did not answer in time.
var errSlow = errors.New("the TokenOps daemon did not answer in time")

// daemon is the local TokenOps daemon's API (ADR 0010). The app reads it
// with the token the daemon leaves in ~/.tokenops/daemon.url; the token
// stays in this process and never reaches the panel.
type daemon struct {
	// urlFile is where the daemon publishes its address and token.
	urlFile string
	hc      *http.Client
}

func newDaemon() *daemon {
	home, _ := os.UserHomeDir()
	return &daemon{
		urlFile: filepath.Join(home, ".tokenops", "daemon.url"),
		// A daemon busy ingesting can take seconds to answer; the menu bar
		// keeps its last reading meanwhile.
		hc: &http.Client{Timeout: 45 * time.Second},
	}
}

// endpoint is what the daemon publishes about itself.
type endpoint struct {
	URL   string `json:"url"`
	Token string `json:"dashboard_token"`
}

func (d *daemon) endpoint() (endpoint, error) {
	b, err := os.ReadFile(d.urlFile)
	if errors.Is(err, os.ErrNotExist) {
		return endpoint{}, errNoDaemon
	}
	if err != nil {
		return endpoint{}, err
	}
	var e endpoint
	if err := json.Unmarshal(b, &e); err != nil || e.URL == "" {
		return endpoint{}, fmt.Errorf("unreadable %s", d.urlFile)
	}
	return e, nil
}

// do calls the API and decodes the answer into out.
func (d *daemon) do(ctx context.Context, method, path string, body, out any) error {
	return d.doWith(ctx, d.hc, method, path, body, out)
}

// doWithin is do for a call that may take up to timeout, longer than a
// read: a grant waits on macOS's Keychain prompt.
func (d *daemon) doWithin(ctx context.Context, timeout time.Duration, method, path string, body, out any) error {
	hc := *d.hc
	hc.Timeout = timeout
	return d.doWith(ctx, &hc, method, path, body, out)
}

func (d *daemon) doWith(ctx context.Context, hc *http.Client, method, path string, body, out any) error {
	e, err := d.endpoint()
	if err != nil {
		return err
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, e.URL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+e.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := hc.Do(req)
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return errSlow
		}
		return errNoDaemon
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error != "" {
			return &statusError{code: resp.StatusCode, body: b, msg: e.Error}
		}
		return &statusError{code: resp.StatusCode, body: b, msg: fmt.Sprintf("%s %s: status %d", method, path, resp.StatusCode)}
	}
	return json.Unmarshal(b, out)
}

// statusError is a daemon answer outside 2xx, kept whole so a caller can
// read an answer it expects, such as a refresh refused as too soon.
type statusError struct {
	code int
	body []byte
	msg  string
}

func (e *statusError) Error() string { return e.msg }

// sourcesRefresh is the daemon's answer to a refresh.
type sourcesRefresh struct {
	Requested bool      `json:"requested"`
	Pollers   int       `json:"pollers"`
	NextAt    time.Time `json:"next_at"`
	// Unsupported is a daemon from before the route: nothing to poll,
	// and not an error.
	Unsupported bool `json:"-"`
}

// refreshSources asks the daemon's usage readers to poll now
// (POST /api/sources/refresh).
func (d *daemon) refreshSources(ctx context.Context) (sourcesRefresh, error) {
	var out sourcesRefresh
	err := d.do(ctx, http.MethodPost, "/api/sources/refresh", nil, &out)
	var se *statusError
	switch {
	case err == nil:
		return out, nil
	case errors.As(err, &se) && se.code == http.StatusTooManyRequests:
		_ = json.Unmarshal(se.body, &out)
		out.Requested = false
		return out, nil
	case errors.As(err, &se) && (se.code == http.StatusNotFound || se.code == http.StatusMethodNotAllowed):
		return sourcesRefresh{Unsupported: true}, nil
	}
	return sourcesRefresh{}, err
}

// note says what the refresh did, for the panel.
func (r sourcesRefresh) note(now time.Time) string {
	switch {
	case r.Unsupported:
		return "This daemon cannot poll on demand; showing its latest readings."
	case r.Requested:
		return fmt.Sprintf("Asked %d readers to poll now; new readings arrive as they answer.", r.Pollers)
	}
	wait := r.NextAt.Sub(now).Round(time.Second)
	if wait < time.Second {
		wait = time.Second
	}
	return fmt.Sprintf("Refreshed moments ago; the next refresh is allowed in %s.", wait)
}

// glance is the one-call view: session budgets, plan headroom, insight.
func (d *daemon) glance(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	err := d.do(ctx, http.MethodGet, "/api/glance", nil, &out)
	return out, err
}

// coach is the coach's dials and preset.
func (d *daemon) coach(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	err := d.do(ctx, http.MethodGet, "/api/coach", nil, &out)
	return out, err
}

// findings reads GET /api/findings: what the coach and the session
// analysis observed, ranked.
func (d *daemon) findings(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	err := d.do(ctx, http.MethodGet, "/api/findings", nil, &out)
	return out, err
}

// boundaries reads GET /api/boundaries: each boundary rule and the
// decisions waiting on the operator (ADR 0014).
func (d *daemon) boundaries(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	err := d.do(ctx, http.MethodGet, "/api/boundaries", nil, &out)
	return out, err
}

// denyBoundary refuses a waiting decision. A deny needs no signature; an
// approval does (see presence.go and approve.go).
func (d *daemon) denyBoundary(ctx context.Context, id string, session bool) error {
	var out json.RawMessage
	return d.do(ctx, http.MethodPost, "/api/boundaries/decisions",
		map[string]any{"id": id, "decision": "deny", "session": session}, &out)
}

// setPreset applies a coach preset through the API, which audits it.
func (d *daemon) setPreset(ctx context.Context, preset string) (json.RawMessage, error) {
	var out json.RawMessage
	err := d.do(ctx, http.MethodPost, "/api/coach", map[string]string{"preset": preset}, &out)
	return out, err
}

// spend is what a provider used over a window: tokens, money billed, and
// what the same usage costs at API list prices (its value on a plan).
type spend struct {
	Tokens        int64   `json:"tokens"`
	CostUSD       float64 `json:"cost_usd"`
	APIEquivalent float64 `json:"api_equivalent_usd"`
	// Requests counts every call; Unpriced those whose model has no list
	// price yet, which the money figures leave out, and UnpricedModels
	// names those models, most requests first.
	Requests       int64           `json:"requests"`
	Unpriced       int64           `json:"unpriced_requests"`
	UnpricedModels []unpricedModel `json:"unpriced_models,omitempty"`
}

// unpricedModel is a model with no list price yet and its requests.
type unpricedModel struct {
	Model    string `json:"model"`
	Requests int64  `json:"requests"`
}

// plus is s and o over their two windows together: windows that meet but
// do not overlap, so each request is counted once.
func (s spend) plus(o spend) spend {
	sum := spend{
		Tokens: s.Tokens + o.Tokens, CostUSD: s.CostUSD + o.CostUSD, APIEquivalent: s.APIEquivalent + o.APIEquivalent,
		Requests: s.Requests + o.Requests, Unpriced: s.Unpriced + o.Unpriced,
	}
	sum.UnpricedModels = mergeUnpriced(s.UnpricedModels, o.UnpricedModels)
	return sum
}

// mergeUnpriced sums the requests of each model in lists, most requests
// first, then by name; nil when there are none.
func mergeUnpriced(lists ...[]unpricedModel) []unpricedModel {
	byModel := map[string]int64{}
	for _, list := range lists {
		for _, u := range list {
			byModel[u.Model] += u.Requests
		}
	}
	if len(byModel) == 0 {
		return nil
	}
	out := make([]unpricedModel, 0, len(byModel))
	for m, n := range byModel {
		out = append(out, unpricedModel{Model: m, Requests: n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Requests != out[j].Requests {
			return out[i].Requests > out[j].Requests
		}
		return out[i].Model < out[j].Model
	})
	return out
}

// spendIn reads GET /api/spend/summary for one provider from since up to
// until, until excluded; a zero until is up to now. Both are sent as
// instants, so two reads split at one instant meet exactly there.
func (d *daemon) spendIn(ctx context.Context, provider string, since, until time.Time) (spend, error) {
	var out struct {
		Summary struct {
			Requests         int64   `json:"Requests"`
			TotalTokens      int64   `json:"TotalTokens"`
			CostUSD          float64 `json:"CostUSD"`
			APIEquivalentUSD float64 `json:"APIEquivalentUSD"`
			Unpriced         []struct {
				Model    string `json:"Model"`
				Requests int64  `json:"Requests"`
			} `json:"Unpriced"`
		} `json:"summary"`
	}
	q := url.Values{"provider": {provider}, "since": {since.UTC().Format(time.RFC3339Nano)}}
	if !until.IsZero() {
		q.Set("until", until.UTC().Format(time.RFC3339Nano))
	}
	if err := d.do(ctx, http.MethodGet, "/api/spend/summary?"+q.Encode(), nil, &out); err != nil {
		return spend{}, err
	}
	sp := spend{Tokens: out.Summary.TotalTokens, CostUSD: out.Summary.CostUSD,
		APIEquivalent: out.Summary.APIEquivalentUSD, Requests: out.Summary.Requests}
	var models []unpricedModel
	for _, u := range out.Summary.Unpriced {
		sp.Unpriced += u.Requests
		models = append(models, unpricedModel{Model: u.Model, Requests: u.Requests})
	}
	sp.UnpricedModels = mergeUnpriced(models)
	return sp, nil
}

// day is one day of a provider's usage.
type day struct {
	Date          string  `json:"date"`
	Tokens        int64   `json:"tokens"`
	CostUSD       float64 `json:"cost_usd"`
	APIEquivalent float64 `json:"api_equivalent_usd"`
}

// seriesRow is a row of GET /api/spend/series.
type seriesRow struct {
	BucketStart      time.Time `json:"BucketStart"`
	GroupKey         string    `json:"GroupKey"`
	TotalTokens      int64     `json:"TotalTokens"`
	CostUSD          float64   `json:"CostUSD"`
	APIEquivalentUSD float64   `json:"APIEquivalentUSD"`
}

// series reads a provider's last 30 days by day, grouped as asked.
func (d *daemon) series(ctx context.Context, provider, group string) ([]seriesRow, error) {
	var out struct {
		Rows []seriesRow `json:"rows"`
	}
	q := url.Values{"provider": {provider}, "since": {"720h"}, "bucket": {"day"}}
	if group != "" {
		q.Set("group", group)
	}
	err := d.do(ctx, http.MethodGet, "/api/spend/series?"+q.Encode(), nil, &out)
	return out.Rows, err
}

// daily is a provider's last 30 days, one entry per day with usage, oldest
// first.
func (d *daemon) daily(ctx context.Context, provider string) ([]day, error) {
	rows, err := d.series(ctx, provider, "")
	if err != nil {
		return nil, err
	}
	out := make([]day, 0, len(rows))
	for _, r := range rows {
		out = append(out, day{Date: r.BucketStart.Format("2006-01-02"), Tokens: r.TotalTokens,
			CostUSD: r.CostUSD, APIEquivalent: r.APIEquivalentUSD})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out, nil
}

// topModel is the model with the most tokens over a provider's last 30
// days; empty when it used none.
func (d *daemon) topModel(ctx context.Context, provider string) (string, error) {
	rows, err := d.series(ctx, provider, "model")
	if err != nil {
		return "", err
	}
	totals := map[string]int64{}
	for _, r := range rows {
		if r.GroupKey != "" {
			totals[r.GroupKey] += r.TotalTokens
		}
	}
	var top string
	for m, t := range totals {
		if t > totals[top] || (t == totals[top] && m < top) {
			top = m
		}
	}
	return top, nil
}
