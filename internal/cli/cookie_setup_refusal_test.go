package cli

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/usagemeter"
	"go.klarlabs.de/tokenops/internal/config"
)

const (
	refusalTestKey       = "sk-ant-sid-refusal-test-key"
	refusalTestClearance = "clearance-refusal-test-value"
	refusalTestBotCookie = "bm-refusal-test-value"
)

// serveForbidden answers every claude.ai request with a 403 carrying
// header and body.
func serveForbidden(t *testing.T, header map[string]string, body string) {
	t.Helper()
	meterServing(t, func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(body))
	})
}

// Every 403 from claude.ai gets the advice for its own cause, and setup
// says what it sent without a single secret value (#1092).
func TestSetupAdvisesEachRefusalByItsCause(t *testing.T) {
	const (
		challengePage = `<!DOCTYPE html><html lang="en-US"><head><title>Just a moment...</title></head><body><script>window._cf_chl_opt={cType:'managed'}</script></body></html>`
		blockPage     = `<!DOCTYPE html><html><head><title>Attention Required! | Cloudflare</title></head><body><h1 data-translate="block_headline">Sorry, you have been blocked</h1></body></html>`
		apiForbidden  = `{"type":"error","error":{"type":"permission_error","message":"not a member of this organization"}}`
	)
	challenge := map[string]string{"Cf-Mitigated": "challenge", "Content-Type": "text/html"}
	pastedKey := []string{"--paste"}
	copiedRequest := []string{"--paste-request"}
	copied := `curl 'https://claude.ai/api/organizations/org-test/usage' -H 'cookie: sessionKey=` + refusalTestKey +
		`; cf_clearance=` + refusalTestClearance + `; __cf_bm=` + refusalTestBotCookie +
		`' -H 'user-agent: Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36'`

	cases := []struct {
		name    string
		flags   []string
		stdin   string
		header  map[string]string
		body    string
		want    []string
		absent  []string
		outWant []string
	}{
		{
			name: "challenge, no clearance sent", flags: pastedKey, stdin: refusalTestKey + "\n",
			header: challenge, body: challengePage,
			want:    []string{"no cf_clearance cookie was sent", "--paste-request"},
			absent:  []string{"refused for this client or network", "firewall"},
			outWant: []string{"cf_clearance: none", "User-Agent:   TokenOps' built-in agent (Chrome 124)"},
		},
		{
			name: "challenge, clearance sent and refused", flags: copiedRequest, stdin: copied + "\n",
			header: challenge, body: challengePage,
			want: []string{"refused", "stale", "copy the request again from a claude.ai tab you have just loaded",
				"If that does not help", "for this client or network", "binds", "browser and the connection", "VPN or proxy",
				"TLS fingerprint", "Run the copied cURL command in this same terminal",
				"If curl is refused too, it is the network", "If curl gets an answer and TokenOps does not"},
			absent: []string{"missing or expired", "no cf_clearance cookie was sent"},
			outWant: []string{"cf_clearance: found in the copied request (its age is not recorded there)",
				"User-Agent:   Chrome 143 (from the copied request)"},
		},
		{
			name: "challenge interstitial without the header, clearance sent", flags: copiedRequest, stdin: copied + "\n",
			body:   challengePage,
			want:   []string{"for this client or network"},
			absent: []string{"missing or expired"},
		},
		{
			name: "WAF block", flags: copiedRequest, stdin: copied + "\n",
			header: map[string]string{"Content-Type": "text/html"}, body: blockPage,
			want:   []string{"firewall blocked", "no cookie or page load clears it", "network"},
			absent: []string{"cf_clearance cookie is missing", "one page load", "bot check refused"},
		},
		{
			name: "other 403", flags: pastedKey, stdin: refusalTestKey + "\n",
			header: map[string]string{"Content-Type": "application/json"}, body: apiForbidden,
			want:   []string{"403", "not a Cloudflare challenge or block", "--org"},
			absent: []string{"cf_clearance", "page load", "bot check"},
		},
		{
			name: "a 403 that only mentions cloudflare", flags: pastedKey, stdin: refusalTestKey + "\n",
			header: map[string]string{"Server": "cloudflare"}, body: `<html><body><h1>403 Forbidden</h1><hr>cloudflare</body></html>`,
			want:   []string{"not a Cloudflare challenge or block"},
			absent: []string{"bot check refused", "page load"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			serveForbidden(t, tc.header, tc.body)
			path := seedConfig(t)
			args := append([]string{"claude-subscription", "--config", path, "--no-restart"}, tc.flags...)
			out, err := runCookieSetupCmd(t, tc.stdin, args...)
			if err == nil {
				t.Fatalf("a refused request was accepted:\n%s", out)
			}
			msg := err.Error()
			if strings.Contains(msg, "not accepted") {
				t.Errorf("a 403 was reported as a bad key: %v", err)
			}
			for _, w := range tc.want {
				if !strings.Contains(msg, w) {
					t.Errorf("advice omits %q:\n%s", w, msg)
				}
			}
			for _, a := range tc.absent {
				if strings.Contains(msg, a) {
					t.Errorf("advice says %q:\n%s", a, msg)
				}
			}
			for _, w := range tc.outWant {
				if !strings.Contains(out, w) {
					t.Errorf("setup output omits %q:\n%s", w, out)
				}
			}
			for _, secret := range []string{refusalTestKey, refusalTestClearance, refusalTestBotCookie} {
				if strings.Contains(out, secret) || strings.Contains(msg, secret) {
					t.Errorf("a secret value was printed: %q", secret)
				}
			}
			cfg, rerr := config.ReadMutable(path)
			if rerr != nil {
				t.Fatalf("read back: %v", rerr)
			}
			if cfg.VendorUsage.ClaudeUsageMeter.Enabled || cfg.VendorUsage.ClaudeUsageMeter.SessionKey != "" {
				t.Errorf("a refused session was persisted: %+v", cfg.VendorUsage.ClaudeUsageMeter)
			}
		})
	}
}

// The advice names the browser the session came from, and only a challenge
// that got no clearance is sent to reload claude.ai.
func TestRefusalAdviceNamesTheBrowser(t *testing.T) {
	chrome := browserSession{key: refusalTestKey, clearance: refusalTestClearance, browser: "Chrome",
		userAgent: "Mozilla/5.0 (Macintosh) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.0.0 Safari/537.36"}
	noClearance := chrome
	noClearance.clearance = ""
	cases := []struct {
		name    string
		err     error
		session browserSession
		want    []string
		absent  []string
	}{
		{name: "no clearance", err: usagemeter.ErrChallengeNoClearance, session: noClearance,
			want: []string{"open https://claude.ai in Chrome", "renews"}},
		{name: "clearance refused", err: usagemeter.ErrClearanceRefused, session: chrome,
			want: []string{"from Chrome was found and sent", "stale", "load https://claude.ai once in Chrome and run this again",
				"If that does not help", "for this client or network", "VPN or proxy", "TLS fingerprint",
				"In Chrome's developer tools", "Copy as cURL", "run it in this same terminal",
				"If curl is refused too, it is the network", "--paste-request"},
			absent: []string{"missing or expired"}},
		{name: "clearance withheld", err: usagemeter.ErrChallengeNoClearance,
			session: browserSession{key: refusalTestKey, browser: "Arc", clearanceWithheld: "cannot tell the User-Agent: Arc: no ArcCore.framework"},
			want:    []string{"Arc's cf_clearance was not sent", "no ArcCore.framework", "--paste-request", "Copy as cURL"},
			absent:  []string{"open https://claude.ai", "renews"}},
		{name: "blocked", err: usagemeter.ErrCloudflareBlocked, session: chrome,
			want: []string{"firewall"}, absent: []string{"open https://claude.ai"}},
		{name: "other", err: fmt.Errorf("%w (/api/organizations): status 403", usagemeter.ErrForbidden), session: chrome,
			want: []string{"403"}, absent: []string{"open https://claude.ai", "cf_clearance"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := refusalAdvice(tc.err, tc.session)
			if err == nil {
				t.Fatal("no advice")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("advice omits %q:\n%s", w, err)
				}
			}
			for _, a := range tc.absent {
				if strings.Contains(err.Error(), a) {
					t.Errorf("advice says %q:\n%s", a, err)
				}
			}
		})
	}
}

var sentReportNow = time.Date(2026, 12, 17, 14, 0, 0, 0, time.UTC)

// What setup reports it sent names where the clearance came from and the
// agent's major version, never a cookie or the full agent string.
func TestSentReportShowsNoSecret(t *testing.T) {
	cases := []struct {
		name    string
		session browserSession
		want    []string
	}{
		{name: "chrome with clearance", session: browserSession{key: refusalTestKey, clearance: refusalTestClearance, browser: "Chrome",
			userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/141.0.7390.122 Safari/537.36"},
			want: []string{"cf_clearance: found in Chrome (its age is not recorded there)", "User-Agent:   Chrome 141 (from Chrome)"}},
		{name: "chrome with a recorded clearance age", session: browserSession{key: refusalTestKey, clearance: refusalTestClearance, browser: "Chrome",
			userAgent: "Mozilla/5.0 Chrome/141.0.0.0 Safari/537.36", clearanceUpdated: sentReportNow.Add(-3*time.Hour - 12*time.Minute)},
			want: []string{"cf_clearance: found in Chrome, last set 3h 12m ago"}},
		{name: "chrome without clearance", session: browserSession{key: refusalTestKey, browser: "Chrome",
			userAgent: "Mozilla/5.0 Chrome/141.0.0.0 Safari/537.36"},
			want: []string{"cf_clearance: not found in Chrome", "Chrome 141"}},
		{name: "edge", session: browserSession{key: refusalTestKey, browser: "Edge",
			userAgent: "Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.3485.66"},
			want: []string{"Edge 140"}},
		{name: "firefox", session: browserSession{key: refusalTestKey, browser: "Firefox",
			userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:144.0) Gecko/20100101 Firefox/144.0"},
			want: []string{"Firefox 144"}},
		{name: "safari", session: browserSession{key: refusalTestKey, browser: "Safari",
			userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Safari/605.1.15"},
			want: []string{"Safari 26"}},
		{name: "unrecognised agent", session: browserSession{key: refusalTestKey, browser: "Arc", userAgent: "SomethingElse"},
			want: []string{"User-Agent:   unrecognised (from Arc)"}},
		{name: "pasted key", session: browserSession{key: refusalTestKey},
			want: []string{"cf_clearance: none", "a pasted session key carries none", "TokenOps' built-in agent (Chrome 124)"}},
		// #1099: a browser whose agent TokenOps cannot tell keeps its
		// clearance, and the report says why rather than "not found".
		{name: "agent unknown", session: browserSession{key: refusalTestKey, browser: "Arc",
			clearanceWithheld: "browsercookie: cannot tell the User-Agent this browser sends: Arc: no ArcCore.framework"},
			want: []string{"cf_clearance: found in Arc, not sent", "no ArcCore.framework", "refuses it under any other",
				"TokenOps' built-in agent (Chrome 124)"}},
		// A copied request without its User-Agent header: the client
		// sends no clearance beside the built-in agent.
		{name: "copied without agent", session: browserSession{key: refusalTestKey, clearance: refusalTestClearance, copied: true},
			want: []string{"cf_clearance: found in the copied request, not sent", "no User-Agent"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sentReport(tc.session, sentReportNow)
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("report omits %q:\n%s", w, got)
				}
			}
			for _, secret := range []string{refusalTestKey, refusalTestClearance, tc.session.userAgent} {
				if secret != "" && len(secret) > 12 && strings.Contains(got, secret) {
					t.Errorf("report prints %q:\n%s", secret, got)
				}
			}
		})
	}
}

// An organization billed only by usage (Claude Enterprise) has no 5-hour or
// 7-day windows; setup says so, from the usage response it already read.
// Pro and Max can turn extra usage on beside their windows, and windows
// that failed to decode are not windows that do not exist: neither gets
// the note.
func TestSetupNotesAnOrganizationBilledOnlyByUsage(t *testing.T) {
	const extra = `"extra_usage":{"is_enabled":true,"monthly_limit":150000,"used_credits":109563,"utilization":73.0,"currency":"USD","decimal_places":2}`
	const note = "reports no 5-hour or 7-day windows and is billed by usage"
	cases := []struct {
		name, body string
		want       bool
	}{
		{name: "enterprise", body: `{"five_hour":null,"seven_day":null,` + extra + `}`, want: true},
		{name: "max with extra usage", body: `{"limits":[{"kind":"session","percent":12,"resets_at":"2030-01-01T00:00:00Z"}],` + extra + `}`},
		{name: "max with an unreadable limit and extra usage", body: `{"limits":[{"kind":"session","percent":"12"}],` + extra + `}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			meterServing(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/organizations" {
					_, _ = w.Write([]byte(`[{"uuid":"org-1","name":"Work"}]`))
					return
				}
				_, _ = w.Write([]byte(tc.body))
			})
			path := seedConfig(t)
			out, err := runCookieSetupCmd(t, refusalTestKey+"\n", "claude-subscription", "--paste", "--config", path, "--no-restart")
			if err != nil {
				t.Fatalf("setup: %v\n%s", err, out)
			}
			if got := strings.Contains(out, note); got != tc.want {
				t.Errorf("note shown = %v, want %v:\n%s", got, tc.want, out)
			}
			if strings.Contains(out, "Enterprise") {
				t.Errorf("setup names a plan it did not read:\n%s", out)
			}
		})
	}
}
