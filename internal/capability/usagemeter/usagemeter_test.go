package usagemeter

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/claudeusagemeter"
	"go.klarlabs.de/tokenops/internal/infra/browsercookie"
)

func TestApplyKeepsABrowserSessionReadFromTheBrowser(t *testing.T) {
	conn := Connection{Org: claudeusagemeter.OrgEntry{UUID: "work"}}
	var cfg config.Config
	Apply(&cfg, Session{Key: "k", Clearance: "cf", UserAgent: "ua", Browser: "Chrome"}, conn)
	m := cfg.VendorUsage.ClaudeUsageMeter
	if !m.Enabled || !m.FromBrowser || m.Browser != "Chrome" || m.Clearance != "cf" || m.UserAgent != "ua" || m.OrgID != "work" {
		t.Errorf("browser session applied as %+v", m)
	}

	// A pasted key reads nothing from a browser, and replaces one that did.
	Apply(&cfg, Session{Key: "pasted"}, conn)
	m = cfg.VendorUsage.ClaudeUsageMeter
	if m.FromBrowser || m.SessionKey != "pasted" || m.Clearance != "" {
		t.Errorf("pasted key applied as %+v", m)
	}
}

func arcSession() browsercookie.Found {
	return browsercookie.Found{
		Browser: browsercookie.Browser{Name: "Arc"},
		Cookies: []browsercookie.Cookie{
			{Name: "sessionKey", Value: "key"},
			{Name: "cf_clearance", Value: "clearance", Updated: time.Unix(1, 0)},
		},
	}
}

// A clearance travels with the agent of the browser it came from (#1099).
func TestSessionFromSendsTheClearanceWithItsBrowsersAgent(t *testing.T) {
	s := sessionFrom(arcSession(), "arc-agent", nil)
	if s.Key != "key" || s.Clearance != "clearance" || s.UserAgent != "arc-agent" || s.Browser != "Arc" || s.ClearanceWithheld != "" {
		t.Errorf("session = %+v", s)
	}
}

// When the browser's agent is unknown, its clearance is not sent beside
// the client's built-in agent, which Cloudflare refuses it under, and the
// session says why (#1099).
func TestSessionFromWithholdsAClearanceWithoutItsAgent(t *testing.T) {
	err := fmt.Errorf("%w: Arc: no ArcCore.framework", browsercookie.ErrUnknownUserAgent)
	s := sessionFrom(arcSession(), "", err)
	if s.Key != "key" {
		t.Errorf("key = %q, want the session key still sent", s.Key)
	}
	if s.Clearance != "" || !s.ClearanceUpdated.IsZero() || s.UserAgent != "" {
		t.Errorf("clearance sent without its agent: %+v", s)
	}
	if !strings.Contains(s.ClearanceWithheld, "Arc") || !strings.Contains(s.ClearanceWithheld, "User-Agent") {
		t.Errorf("ClearanceWithheld = %q, want why, naming Arc", s.ClearanceWithheld)
	}

	// No clearance, nothing withheld.
	found := arcSession()
	found.Cookies = found.Cookies[:1]
	if s := sessionFrom(found, "", err); s.ClearanceWithheld != "" {
		t.Errorf("ClearanceWithheld = %q with no clearance found", s.ClearanceWithheld)
	}
}
