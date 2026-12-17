// Package claudeusagemeter is the HTTP adapter for claude.ai's
// session-authenticated organizations and usage endpoints. It sends the
// browser's sessionKey and Cloudflare clearance cookies and satisfies the
// SessionClient port of internal/contexts/spend/vendorusage/claudeusagemeter,
// whose poller turns the snapshot into envelopes.
package claudeusagemeter

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	usage "go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/claudeusagemeter"
	"go.klarlabs.de/tokenops/internal/infra/vendorusage/errbody"
)

// Client wraps the claude.ai cookie-authenticated endpoints.
type Client struct {
	HTTPClient *http.Client
	BaseURL    string
	SessionKey string
	// Clearance is Cloudflare's cf_clearance cookie from the browser the
	// session came from. claude.ai sits behind a bot check that answers
	// 403 "Just a moment..." to a client it does not recognise; that
	// cookie is the browser's proof of having passed it, and it is bound
	// to the browser's User-Agent, so the two travel together.
	Clearance string
	// UserAgent is that browser's own agent string. Empty falls back to a
	// plain Chrome string, which passes on its own only when the bot
	// check is not asking, and Clearance is then not sent: Cloudflare
	// refuses it under any agent but its browser's.
	UserAgent string
	// BrowserHeaders contains only the non-secret client-hint and fetch
	// metadata allowlisted by the copied-request importer.
	BrowserHeaders map[string]string
	// BrowserCookies contains only Cloudflare bot-management cookie names.
	// The request path enforces the allowlist again so hand-edited config
	// cannot turn this into arbitrary cookie replay.
	BrowserCookies map[string]string
}

// NewClient binds a session cookie and returns a Client with sensible
// defaults. The UA mimics a recent Chrome to avoid Cloudflare bot
// challenges; without it the request 403s.
func NewClient(sessionKey string) *Client {
	return &Client{
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
		BaseURL:    "https://claude.ai",
		SessionKey: sessionKey,
	}
}

// Organizations fetches the list of orgs the cookie belongs to.
// Used to discover an org_id when the operator hasn't pinned one in
// config; with a single-org account this is a one-line resolution.
func (c *Client) Organizations(ctx context.Context) ([]usage.OrgEntry, error) {
	if c.SessionKey == "" {
		return nil, usage.ErrMissingCookie
	}
	body, err := c.get(ctx, "/api/organizations")
	if err != nil {
		return nil, err
	}
	var orgs []usage.OrgEntry
	if err := json.Unmarshal(body, &orgs); err != nil {
		return nil, fmt.Errorf("claude-usage-meter: decode organizations: %w", err)
	}
	return orgs, nil
}

// Usage fetches the per-org usage snapshot.
func (c *Client) Usage(ctx context.Context, orgID string) (*usage.UsageResponse, error) {
	if c.SessionKey == "" {
		return nil, usage.ErrMissingCookie
	}
	if orgID == "" {
		return nil, fmt.Errorf("claude-usage-meter: org_id is required")
	}
	body, err := c.get(ctx, "/api/organizations/"+orgID+"/usage")
	if err != nil {
		return nil, err
	}
	return usage.ParseUsage(body)
}

func (c *Client) get(ctx context.Context, path string) ([]byte, error) {
	if c.BaseURL == "" {
		c.BaseURL = "https://claude.ai"
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: 30 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("claude-usage-meter: build request: %w", err)
	}
	req.AddCookie(&http.Cookie{Name: "sessionKey", Value: c.SessionKey})
	clearance := c.sentClearance()
	if clearance != "" {
		req.AddCookie(&http.Cookie{Name: "cf_clearance", Value: clearance})
	}
	for name, value := range c.BrowserCookies {
		if allowedBrowserCookie(name) && value != "" {
			req.AddCookie(&http.Cookie{Name: name, Value: value})
		}
	}
	req.Header.Set("Accept", "application/json")
	// Cloudflare in front of claude.ai 403s anything that doesn't look
	// like a browser. A vanilla Chrome UA is sufficient and tolerated
	// — we're identifying as the same caller every browser tab is.
	ua := c.UserAgent
	if ua == "" {
		ua = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
	}
	req.Header.Set("User-Agent", ua)
	for name, value := range c.BrowserHeaders {
		if allowedBrowserHeader(name) && value != "" && len(value) <= 1024 && !strings.ContainsAny(value, "\r\n") {
			req.Header.Set(name, value)
		}
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("claude-usage-meter: do request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, usage.ErrUnauthorized
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := errbody.Read(resp.Body)
		if resp.StatusCode == http.StatusForbidden {
			return nil, forbidden(path, resp.Header, snippet, clearance != "")
		}
		return nil, fmt.Errorf("claude-usage-meter: %s: %s", path, errbody.Status(resp.StatusCode, snippet))
	}
	return io.ReadAll(resp.Body)
}

func allowedBrowserHeader(name string) bool {
	switch strings.ToLower(name) {
	case "accept-language", "priority", "sec-ch-ua", "sec-ch-ua-mobile", "sec-ch-ua-platform",
		"sec-fetch-dest", "sec-fetch-mode", "sec-fetch-site":
		return true
	default:
		return false
	}
}

func allowedBrowserCookie(name string) bool {
	switch name {
	case "__cf_bm", "_cfuvid":
		return true
	default:
		return false
	}
}

// isExpiredSession recognises claude.ai's answer to an expired session: a
// 403 permission_error naming account_session_invalid rather than a 401.
func isExpiredSession(body []byte) bool {
	return strings.Contains(string(body), `"account_session_invalid"`)
}

// forbidden classifies a 403 by what refused it, each with its own fix:
// Cloudflare's challenge (split by whether a cf_clearance cookie was sent),
// Cloudflare's firewall, an expired session, or anything else. A bare
// mention of Cloudflare classifies nothing: every response through it says
// so, including claude.ai's own API errors.
func forbidden(path string, header http.Header, body []byte, clearanceSent bool) error {
	switch {
	case isChallenge(header, nil):
		return challengeRefusal(path, clearanceSent)
	case isExpiredSession(body):
		return usage.ErrUnauthorized
	case isFirewallBlock(body):
		return fmt.Errorf("%w (%s)", usage.ErrCloudflareBlocked, path)
	case isChallenge(nil, body):
		return challengeRefusal(path, clearanceSent)
	}
	return fmt.Errorf("%w (%s): %s", usage.ErrForbidden, path, errbody.Status(http.StatusForbidden, body))
}

func challengeRefusal(path string, clearanceSent bool) error {
	if clearanceSent {
		return fmt.Errorf("%w (%s)", usage.ErrClearanceRefused, path)
	}
	return fmt.Errorf("%w (%s)", usage.ErrChallengeNoClearance, path)
}

// isChallenge recognises Cloudflare's challenge: the cf-mitigated header it
// sets on a challenge response, or the "Just a moment..." interstitial.
func isChallenge(header http.Header, body []byte) bool {
	if strings.EqualFold(strings.TrimSpace(header.Get("Cf-Mitigated")), "challenge") {
		return true
	}
	b := strings.ToLower(string(body))
	return strings.Contains(b, "just a moment...") || strings.Contains(b, "cf-browser-verification")
}

// isFirewallBlock recognises Cloudflare's block pages: the WAF's "Sorry, you
// have been blocked" (titled "Attention Required! | Cloudflare") and the
// error 1020 page of a firewall rule.
func isFirewallBlock(body []byte) bool {
	b := strings.ToLower(string(body))
	return strings.Contains(b, "sorry, you have been blocked") ||
		strings.Contains(b, "<title>attention required") ||
		strings.Contains(b, "used cloudflare to restrict access")
}

// sentClearance is the clearance the request carries: none without the
// agent of the browser it came from. Cloudflare binds a clearance to that
// agent, so beside the built-in one it is refused, and the refusal would
// read as a stale clearance rather than a missing agent (#1099).
func (c *Client) sentClearance() string {
	if c.UserAgent == "" {
		return ""
	}
	return c.Clearance
}

// Session implements usage.SessionClient.
func (c *Client) Session() usage.Session {
	return usage.Session{Key: c.SessionKey, Clearance: c.Clearance, UserAgent: c.UserAgent}
}

// SetSession implements usage.SessionClient.
func (c *Client) SetSession(s usage.Session) {
	c.SessionKey, c.Clearance, c.UserAgent = s.Key, s.Clearance, s.UserAgent
}

// NewSessionClient is the poller's client factory: a Client on claude.ai
// carrying cfg's session, clearance, agent and allowlisted browser headers
// and cookies.
func NewSessionClient(cfg usage.ClientConfig) usage.SessionClient {
	c := NewClient(cfg.SessionKey)
	c.Clearance, c.UserAgent = cfg.Clearance, cfg.UserAgent
	c.BrowserHeaders = cfg.BrowserHeaders
	c.BrowserCookies = cfg.BrowserCookies
	return c
}

// Client satisfies the poller's port.
var _ usage.SessionClient = (*Client)(nil)
