package claudeusagemeter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/heartbeat"
	"go.klarlabs.de/tokenops/internal/contexts/spend/vendorusage/pollnow"
	"go.klarlabs.de/tokenops/internal/events"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// SourceTag identifies envelopes emitted by this poller. signal_quality
// promotes Anthropic confidence to HIGH on observation with an
// explicit ToS-grey caveat.
const SourceTag = "claude-usage-meter"

// PollerOptions configures the periodic /usage poll.
type PollerOptions struct {
	// Health, when set, receives this poller's own success/failure
	// record. It is what lets a status surface tell a reader being
	// refused apart from a vendor nobody is using — both produce no
	// events. nil disables the reporting.
	Health         *freshness.Recorder
	SessionKey     string
	Clearance      string
	UserAgent      string
	BrowserHeaders map[string]string
	BrowserCookies map[string]string
	OrgID          string        // empty → resolved via /api/organizations on first scan
	Interval       time.Duration // defaults 5 minutes
	Logger         *slog.Logger
	// NewClient builds the claude.ai client from the session above.
	// Required; the daemon passes the HTTP client from
	// internal/infra/vendorusage/claudeusagemeter.
	NewClient func(ClientConfig) SessionClient
	// Cookies, when set, re-reads the claude.ai session and Cloudflare
	// clearance from the operator's browser. The clearance cookie expires
	// within hours and is bound to the browser's address, so a meter that
	// only ever read it once works today and is refused tomorrow. Called
	// at startup and again whenever a request is refused.
	Cookies func(ctx context.Context) (Session, error)
	// CookieStamp, when set, fingerprints the browser's cookie store (its
	// files' sizes and modification times). After a read finds no newer
	// session, the browser is not read again until the fingerprint
	// changes: an expired session otherwise meant a private copy of the
	// store, and two warnings, on every poll for as long as nobody signed
	// in again. nil reads on every refusal.
	CookieStamp func() string
	// Now is the clock a reading is stamped with; nil is time.Now.
	Now func() time.Time
}

// Session is what a browser holds for claude.ai: the login, the proof it
// passed the bot check, and the agent string that proof is bound to.
type Session struct {
	Key       string
	Clearance string
	UserAgent string
	// Browser names where it came from, for logs.
	Browser string
	// ClearanceWithheld says why the browser's clearance is not sent,
	// empty when it is: TokenOps could not tell the User-Agent that
	// browser sends, and Cloudflare refuses a clearance under any other.
	ClearanceWithheld string
}

// Poller wraps the cookie-auth claude.ai client with a tick loop and
// envelope emission. Each reading that differs from the last one stored
// becomes its own event, and an unchanged one is stored again every
// heartbeat.Every, so the newest, which is what headroom reads, is never
// old while the meter works.
type Poller struct {
	bus  events.Bus
	opts PollerOptions

	mu          sync.Mutex
	client      SessionClient
	orgID       string
	publishes   int64
	lastErr     error
	lastErrTime time.Time
	// kept is the last reading stored and when, so an unchanged reading
	// is stored again only when its heartbeat is due.
	kept heartbeat.Keeper
	// lastUnrecognised is the last set of unreadable blocks reported, so
	// the warning is logged when it changes rather than every poll.
	lastUnrecognised string
	// staleStamp is the cookie store's fingerprint when the browser was
	// last read and had no newer session; empty when that is not known.
	staleStamp string
	// expiredLogged holds the expiry warning to one line until a reading
	// succeeds or the browser's cookie store changes.
	expiredLogged bool
	// withheld is why the last session read from the browser went without
	// its clearance, and withheldFrom the browser; empty when it went with
	// it.
	withheld, withheldFrom string
}

func NewPoller(bus events.Bus, opts PollerOptions) *Poller {
	if opts.Interval <= 0 {
		opts.Interval = 5 * time.Minute
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Poller{bus: bus, opts: opts, orgID: opts.OrgID}
}

func (p *Poller) Run(ctx context.Context) error {
	if err := p.ensureClient(); err != nil {
		return err
	}
	t := pollnow.NewTicker(ctx, p.opts.Interval)
	defer t.Stop()
	p.scan(ctx)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
			p.scan(ctx)
		}
	}
}

// PublishCount reports envelopes emitted since boot.
func (p *Poller) PublishCount() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.publishes
}

// LastError exposes the most recent scan error.
func (p *Poller) LastError() (time.Time, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lastErrTime, p.lastErr
}

// errNoClientFactory reports a poller wired without PollerOptions.NewClient.
var errNoClientFactory = errors.New("claude-usage-meter: no client factory configured")

func (p *Poller) ensureClient() error {
	if p.opts.SessionKey == "" && p.opts.Cookies == nil {
		return ErrMissingCookie
	}
	if p.opts.NewClient == nil {
		return errNoClientFactory
	}
	p.client = p.opts.NewClient(ClientConfig{
		SessionKey: p.opts.SessionKey, Clearance: p.opts.Clearance, UserAgent: p.opts.UserAgent,
		BrowserHeaders: p.opts.BrowserHeaders, BrowserCookies: p.opts.BrowserCookies,
	})
	return nil
}

// refreshCookies re-reads the session and clearance from the browser. It is
// how the meter keeps working: the clearance cookie expires within hours,
// and the alternative is an operator re-running setup every morning.
func (p *Poller) refreshCookies(ctx context.Context) bool {
	if p.opts.Cookies == nil || p.client == nil {
		return false
	}
	stamp := p.cookieStamp()
	if stamp != "" && stamp == p.staleStamp {
		return false // nothing in the browser has changed since it had none
	}
	p.staleStamp = ""
	p.expiredLogged = false
	s, err := p.opts.Cookies(ctx)
	if err != nil || s.Key == "" {
		if err != nil {
			p.opts.Logger.Warn("claude-usage-meter: could not re-read the browser session", "err", err)
		}
		p.staleStamp = stamp
		return false
	}
	p.withheld, p.withheldFrom = s.ClearanceWithheld, s.Browser
	if s.ClearanceWithheld != "" {
		p.opts.Logger.Warn(withheldMessage(s.Browser), "reason", s.ClearanceWithheld)
	}
	cur := p.client.Session()
	changed := s.Key != cur.Key || s.Clearance != cur.Clearance
	p.client.SetSession(s)
	if !changed {
		p.staleStamp = stamp
		return false
	}
	p.opts.Logger.Info("claude-usage-meter: refreshed the session from the browser", "browser", s.Browser)
	return true
}

func (p *Poller) cookieStamp() string {
	if p.opts.CookieStamp == nil {
		return ""
	}
	return p.opts.CookieStamp()
}

// logExpired warns that the session has expired once, then quietly until a
// reading succeeds or the browser's cookies change. Every refused poll is
// still recorded, so the stale-reading finding keeps saying how to
// reconnect.
func (p *Poller) logExpired(err error) {
	if p.expiredLogged {
		p.opts.Logger.Debug(p.expiredMessage(), "err", err)
		return
	}
	p.expiredLogged = true
	p.opts.Logger.Warn(p.expiredMessage(), "err", err)
}

// expiredMessage says what an expired session means for this meter: one
// read from a browser found no newer session there; a pasted one is not
// read from a browser at all, so it needs connecting again.
func (p *Poller) expiredMessage() string {
	if p.opts.Cookies == nil {
		return "claude-usage-meter: the claude.ai session has expired; run `tokenops vendor-usage setup claude-subscription` to connect it again"
	}
	return "claude-usage-meter: the claude.ai session has expired and the browser had no newer one"
}

// refusedRequest reports whether err is the kind a fresh cookie fixes.
func refusedRequest(err error) bool {
	return errors.Is(err, ErrBotCheck) || errors.Is(err, ErrUnauthorized)
}

// withheldMessage says that browser's clearance is held back, and what
// sends it with the browser's own agent instead.
func withheldMessage(browser string) string {
	if browser == "" {
		browser = "the browser"
	} else {
		browser += "'s"
	}
	return "claude-usage-meter: not sending " + browser + " cf_clearance: TokenOps cannot tell the User-Agent it was issued to, " +
		"and Cloudflare refuses it under any other; run `tokenops vendor-usage setup claude-subscription --paste-request` " +
		"(Copy as cURL), which carries the browser's own"
}

// refusal words a 403 for the daemon log: a challenge that got no
// clearance because the browser's was withheld says so, not "open
// claude.ai", which would set a clearance that is withheld again.
func (p *Poller) refusal(err error) string {
	if p.withheld != "" && errors.Is(err, ErrChallengeNoClearance) {
		return "claude-usage-meter: Cloudflare's bot check refused the request; " +
			strings.TrimPrefix(withheldMessage(p.withheldFrom), "claude-usage-meter: ")
	}
	return refusalMessage(err)
}

// refusalMessage words a 403 for the daemon log by what refused it, or
// returns "" for an error that is no 403 refusal. Each class has its own
// fix, and only a challenge without a clearance is fixed by a page load.
func refusalMessage(err error) string {
	switch {
	case errors.Is(err, ErrChallengeNoClearance):
		return "claude-usage-meter: Cloudflare's bot check refused the request, and no cf_clearance cookie was sent; open claude.ai once in the browser the session comes from, which sets one"
	case errors.Is(err, ErrClearanceRefused):
		return "claude-usage-meter: Cloudflare's bot check refused the cf_clearance cookie that was sent; " +
			"it refuses one it considers stale while the browser still keeps it, which one load of claude.ai in the browser renews; " +
			"if that does not help, it is refusing it for this client or network: a clearance is bound to the browser and connection that solved the challenge " +
			"(a VPN or proxy only the browser uses, or this client's TLS fingerprint); " +
			"run `tokenops vendor-usage setup claude-subscription --paste-request` (Copy as cURL) to tell the causes apart"
	case errors.Is(err, ErrBotCheck):
		return "claude-usage-meter: Cloudflare's bot check refused the request"
	case errors.Is(err, ErrCloudflareBlocked):
		return "claude-usage-meter: Cloudflare's firewall blocked the request; no cookie or page load clears that — it is this network or request, not the session"
	case errors.Is(err, ErrForbidden):
		return "claude-usage-meter: claude.ai refused the request (403), not as a Cloudflare challenge or block and not as an expired session"
	}
	return ""
}

func (p *Poller) scan(ctx context.Context) {
	if p.client == nil {
		if err := p.ensureClient(); err != nil {
			p.recordErr(err)
			if errors.Is(err, ErrMissingCookie) {
				p.opts.Logger.Debug("claude-usage-meter: session_key missing; idle")
				return
			}
			p.opts.Logger.Warn("claude-usage-meter: client init failed", "err", err)
			return
		}
	}
	if p.client.Session().Key == "" {
		p.refreshCookies(ctx)
	}
	if p.orgID == "" {
		orgID, err := p.resolveOrg(ctx)
		if err != nil && refusedRequest(err) && p.refreshCookies(ctx) {
			orgID, err = p.resolveOrg(ctx)
		}
		if err != nil {
			p.recordErr(err)
			if errors.Is(err, ErrUnauthorized) {
				p.logExpired(err)
				return
			}
			if msg := p.refusal(err); msg != "" {
				p.opts.Logger.Warn(msg, "err", err)
				return
			}
			p.opts.Logger.Warn("claude-usage-meter: organizations lookup failed", "err", err)
			return
		}
		p.orgID = orgID
	}
	usage, err := p.client.Usage(ctx, p.orgID)
	if err != nil && refusedRequest(err) && p.refreshCookies(ctx) {
		// The browser had a fresher session; one retry rather than
		// waiting a whole interval to use it.
		usage, err = p.client.Usage(ctx, p.orgID)
	}
	if err != nil {
		p.recordErr(err)
		if msg := p.refusal(err); msg != "" {
			p.opts.Logger.Warn(msg, "err", err)
			return
		}
		if errors.Is(err, ErrUnauthorized) {
			p.logExpired(err)
			return
		}
		p.opts.Logger.Warn("claude-usage-meter: Usage() failed", "err", err)
		return
	}
	p.expiredLogged = false
	p.recordSuccess()
	p.reportUnrecognised(usage.Unrecognised)
	if !usage.HasSignal() {
		p.opts.Logger.Debug("claude-usage-meter: Anthropic reports nothing to meter for this org")
		return
	}
	now := p.opts.Now().UTC()
	env := newEnvelope(now, p.orgID, usage)
	key := attrsKey(env.Attributes)
	if !p.kept.Due(key, now) {
		return
	}
	p.kept.Stamp(env.Attributes, key, p.opts.Interval)
	// The reading is remembered once the store has taken it: remembered
	// before, one the store refused was not stored until it changed.
	if p.bus != nil && !p.publishWait(ctx, env) {
		return
	}
	p.kept.Stored(key, now)
}

// resolveOrg picks the organization to meter when config names none. An
// account can belong to several — a Claude Enterprise org and a personal
// chat-only one, say — and only some carry usage. The first with anything
// to meter wins; with none, the first listed.
func (p *Poller) resolveOrg(ctx context.Context) (string, error) {
	orgs, err := p.client.Organizations(ctx)
	if err != nil {
		return "", err
	}
	if len(orgs) == 0 {
		return "", errors.New("no organizations returned for sessionKey")
	}
	var refused error
	for _, o := range orgs {
		u, err := p.client.Usage(ctx, o.UUID)
		if err != nil {
			if refusedRequest(err) {
				refused = err
			}
			continue
		}
		if u.HasSignal() {
			p.opts.Logger.Info("claude-usage-meter: resolved org_id", "org_id", o.UUID)
			return o.UUID, nil
		}
	}
	if refused != nil {
		return "", refused
	}
	p.opts.Logger.Info("claude-usage-meter: resolved org_id; no organization reports usage yet", "org_id", orgs[0].UUID)
	return orgs[0].UUID, nil
}

// reportUnrecognised warns when Anthropic returned a block this meter cannot
// read. Those blocks are dropped rather than read as zeros, so without this
// the meter would go quiet with no reason given.
func (p *Poller) reportUnrecognised(names []string) {
	key := strings.Join(names, ",")
	p.mu.Lock()
	changed := key != p.lastUnrecognised
	p.lastUnrecognised = key
	p.mu.Unlock()
	if changed && key != "" {
		p.opts.Logger.Warn("claude-usage-meter: Anthropic returned usage in a shape this version cannot read; "+
			"those readings are skipped, not reported as zero", "blocks", key)
	}
}

func attrsKey(attrs map[string]string) string { return AttributesKey(attrs) }

// AttributesKey identifies a reading's content, so a source can skip
// storing a reading identical to its last.
func AttributesKey(attrs map[string]string) string {
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k + "=" + attrs[k] + ";")
	}
	return b.String()
}

func (p *Poller) recordErr(err error) {
	p.opts.Health.Failed(err, time.Now())
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastErr = err
	p.lastErrTime = time.Now()
}

func (p *Poller) recordSuccess() {
	p.opts.Health.Succeeded(time.Now())
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastErr = nil
}

// newEnvelope serialises one usage reading into a PromptEvent envelope.
// Only blocks Anthropic reported are written: a window it did not return
// has no attribute, so headroom falls back to its estimate instead of
// reading a 0% nobody measured. Payload token counts stay zero — this is a
// quota-state snapshot, not a per-turn record.
//
// The ID is per reading. It used to be derived from the five-hour reset
// time, and the store keeps the first event per ID, so only the first poll
// after each reset was ever stored — and on Enterprise, with no window, the
// first reading ever.
func newEnvelope(ts time.Time, orgID string, u *UsageResponse) *eventschema.Envelope {
	return NewReading(SourceTag, ts, orgID, u)
}

// NewReading is a usage snapshot as an event under source, in the
// attribute shape every Claude window source writes (ADR 0011).
func NewReading(source string, ts time.Time, orgID string, u *UsageResponse) *eventschema.Envelope {
	h := sha256.Sum256([]byte(source + "|" + orgID + "|" + strconv.FormatInt(ts.UnixNano(), 10)))
	attrs := map[string]string{}
	if orgID != "" {
		attrs["org_id"] = orgID
	}
	for label, window := range u.Windows {
		attrs[label+"_used_pct"] = fmt.Sprintf("%.2f", *window.Utilization)
		if window.ResetsAt != "" {
			attrs[label+"_reset_at"] = window.ResetsAt
		}
		if window.Kind != "" {
			attrs[label+"_kind"] = window.Kind
		}
		if window.ModelScope != "" {
			attrs[label+"_model_scope"] = window.ModelScope
		}
		if window.SurfaceScope != "" {
			attrs[label+"_surface_scope"] = window.SurfaceScope
		}
	}
	if e := u.ExtraUsage; e != nil {
		used, limit := e.Amounts()
		attrs["extra_usage_used"] = fmt.Sprintf("%.2f", used)
		attrs["extra_usage_limit"] = fmt.Sprintf("%.2f", limit)
		attrs["extra_usage_currency"] = e.Currency
		attrs["extra_usage_limit_reached"] = strconv.FormatBool(e.SpendLimitReached)
	}
	return &eventschema.Envelope{
		ID:            "ack-" + hex.EncodeToString(h[:8]),
		SchemaVersion: eventschema.SchemaVersion,
		Type:          eventschema.EventTypePrompt,
		Timestamp:     ts,
		Source:        source,
		Attributes:    attrs,
		Payload: &eventschema.PromptEvent{
			Provider: eventschema.ProviderAnthropic,
			Status:   200,
		},
	}
}

// publishWait hands env to the bus, waiting for room rather than letting
// it be dropped, and reports whether the bus took it. A reading it did not
// take is not remembered as stored, so the next poll offers it again.
func (p *Poller) publishWait(ctx context.Context, env *eventschema.Envelope) bool {
	if env == nil {
		return false
	}
	if err := p.bus.PublishWait(ctx, env); err != nil {
		p.opts.Logger.Warn("usage event not stored", "err", err)
		return false
	}
	p.mu.Lock()
	p.publishes++
	p.mu.Unlock()
	return true
}
