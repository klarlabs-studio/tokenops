package claudeusagemeter

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	usage "go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/claudeusagemeter"
)

// forbiddenFixture serves a 403 with the body and headers recorded under
// testdata/forbidden/<name>.{html,json} and <name>.headers.
func forbiddenFixture(t *testing.T, name string) (header http.Header, body []byte) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join("testdata", "forbidden", name+".*"))
	if err != nil {
		t.Fatal(err)
	}
	header = http.Header{}
	for _, path := range matches {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(path, ".headers") {
			scanner := bufio.NewScanner(strings.NewReader(string(raw)))
			for scanner.Scan() {
				name, value, ok := strings.Cut(scanner.Text(), ":")
				if ok {
					header.Add(strings.TrimSpace(name), strings.TrimSpace(value))
				}
			}
			continue
		}
		body = raw
	}
	if len(header) == 0 {
		t.Fatalf("no recorded headers for %s", name)
	}
	return header, body
}

// A 403 from claude.ai has four different causes with four different
// fixes, and calling every one of them "the cf_clearance cookie is missing
// or expired" sent an operator who was signed in, with a fresh clearance,
// to reload a page that could not help (#1092).
func TestClientClassifiesA403(t *testing.T) {
	cases := []struct {
		fixture   string
		clearance string
		want      error
		not       []error
	}{
		{fixture: "challenge", want: usage.ErrChallengeNoClearance,
			not: []error{usage.ErrClearanceRefused, usage.ErrCloudflareBlocked, usage.ErrForbidden}},
		{fixture: "challenge", clearance: "fresh-clearance", want: usage.ErrClearanceRefused,
			not: []error{usage.ErrChallengeNoClearance, usage.ErrCloudflareBlocked, usage.ErrForbidden}},
		{fixture: "challenge-header-only", clearance: "fresh-clearance", want: usage.ErrClearanceRefused},
		{fixture: "challenge-header-only", want: usage.ErrChallengeNoClearance},
		{fixture: "interstitial", want: usage.ErrChallengeNoClearance},
		{fixture: "interstitial", clearance: "fresh-clearance", want: usage.ErrClearanceRefused},
		{fixture: "waf-block", want: usage.ErrCloudflareBlocked,
			not: []error{usage.ErrBotCheck, usage.ErrForbidden}},
		{fixture: "waf-block", clearance: "fresh-clearance", want: usage.ErrCloudflareBlocked,
			not: []error{usage.ErrBotCheck}},
		{fixture: "access-denied-1020", want: usage.ErrCloudflareBlocked, not: []error{usage.ErrBotCheck}},
		{fixture: "plain-cloudflare", clearance: "fresh-clearance", want: usage.ErrForbidden,
			not: []error{usage.ErrBotCheck, usage.ErrCloudflareBlocked}},
		{fixture: "permission-error", want: usage.ErrForbidden,
			not: []error{usage.ErrBotCheck, usage.ErrCloudflareBlocked, usage.ErrUnauthorized}},
		{fixture: "session-invalid", want: usage.ErrUnauthorized,
			not: []error{usage.ErrBotCheck, usage.ErrForbidden}},
	}
	for _, tc := range cases {
		name := tc.fixture
		if tc.clearance != "" {
			name += "/clearance-sent"
		}
		t.Run(name, func(t *testing.T) {
			header, body := forbiddenFixture(t, tc.fixture)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				for k, vs := range header {
					for _, v := range vs {
						w.Header().Add(k, v)
					}
				}
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write(body)
			}))
			defer srv.Close()
			c := NewClient("sk-ant-sid-secret")
			c.BaseURL, c.Clearance = srv.URL, tc.clearance
			if tc.clearance != "" {
				// A clearance is only sent with its browser's agent.
				c.UserAgent = "Mozilla/5.0 Chrome/159.0.0.0"
			}

			_, err := c.Usage(context.Background(), "org-1")
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			for _, other := range tc.not {
				if errors.Is(err, other) {
					t.Errorf("err = %v also matches %v", err, other)
				}
			}
			msg := err.Error()
			for _, secret := range []string{"sk-ant-sid-secret", "fresh-clearance"} {
				if strings.Contains(msg, secret) {
					t.Errorf("err %q carries a secret value", msg)
				}
			}
			if errors.Is(err, usage.ErrClearanceRefused) && strings.Contains(msg, "missing or expired") {
				t.Errorf("a refused clearance is blamed on a missing one: %q", msg)
			}
		})
	}
}
