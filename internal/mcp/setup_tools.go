package mcp

import (
	"context"
	"errors"
	"os"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/capability/actions"
	"go.klarlabs.de/tokenops/internal/capability/usagemeter"

	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/infra/planhistory"
)

// SetupDeps wires the tools that bind a plan and connect the Claude usage
// meter — the two steps a Claude Enterprise user needs, reachable from an
// agent as well as from `tokenops plan set` and `tokenops vendor-usage
// setup`.
type SetupDeps struct {
	ConfigPath string
	// ApplyConfig makes a written config take effect; see applyConfig.
	ApplyConfig func() string
	// Getenv reads the session key's environment variable. nil uses
	// os.Getenv; tests inject.
	Getenv func(string) string
	// MeterBaseURL overrides claude.ai for tests.
	MeterBaseURL string
}

func (d SetupDeps) path() (string, error) {
	if d.ConfigPath != "" {
		return d.ConfigPath, nil
	}
	return config.DefaultPath()
}

func (d SetupDeps) getenv(k string) string {
	if d.Getenv != nil {
		return d.Getenv(k)
	}
	return os.Getenv(k)
}

type planSetInput struct {
	Provider      string  `json:"provider,omitempty" jsonschema:"description=Provider to bind, e.g. anthropic. Omit to list the current bindings."`
	Plan          string  `json:"plan,omitempty" jsonschema:"description=Plan name from the catalog, e.g. claude-ultra or claude-enterprise."`
	SpendLimitUSD float64 `json:"spend_limit_usd,omitempty" jsonschema:"description=Spend limit in USD for a plan billed at API rates (claude-enterprise). Not needed when the Claude usage meter is connected: Anthropic reports it."`
	LimitWindow   string  `json:"limit_window,omitempty" jsonschema:"enum=monthly,enum=weekly,enum=daily,description=Period the spend limit covers. Default monthly."`
	RateFactor    float64 `json:"rate_factor,omitempty" jsonschema:"description=Scale estimated spend to a negotiated rate (0.8 = 20% off list)."`
	Clear         bool    `json:"clear,omitempty" jsonschema:"description=Remove the provider's plan binding."`
	Price         float64 `json:"price,omitempty" jsonschema:"description=What the user pays per month for this plan as on their bill (regional price, tax included). Only when the user states it."`
	Currency      string  `json:"currency,omitempty" jsonschema:"description=ISO 4217 code of price, e.g. EUR. Default: the configured money.currency, else USD."`
	Since         string  `json:"since,omitempty" jsonschema:"description=Date the plan took effect (2026-09-01) when the user was on it before today. Re-marks the provider's usage recorded as billed since then as plan-covered. Only when the user says so."`
}

type meterSetupInput struct {
	Org string `json:"org,omitempty" jsonschema:"description=Organization to meter, by name or UUID. Omit to use the first one that reports usage."`
}

// meterKeyEnv is where the meter tool reads the session key. It never takes
// the key as an argument: a claude.ai session cookie logs in as the user,
// and a tool argument is written into the agent's transcript.
const meterKeyEnv = "TOKENOPS_CLAUDE_USAGE_METER_SESSION_KEY"

// RegisterSetupTools adds tokenops_configure (setting=plan) and tokenops_configure (setting=usage_meter).
func RegisterSetupTools(s *Server, d SetupDeps) error {
	s.Tool("tokenops_plan_set").
		Description("Bind a provider to a subscription plan (the MCP twin of `tokenops plan set`), or list the bindings and the recorded plan switches when provider is omitted. Pass since only when the user says they have been on the plan since that date: it re-marks usage recorded as billed since then as plan-covered. claude-enterprise is billed at API rates: its limit comes from the Claude usage meter when connected, otherwise pass spend_limit_usd. Restarts the supervised daemon so the change is live.").
		Handler(func(_ context.Context, in planSetInput) (string, error) {
			path, err := d.path()
			if err != nil {
				return "", inputError(err)
			}
			cfg, err := config.ReadMutable(path)
			if err != nil {
				return "", inputError(err)
			}
			provider := strings.TrimSpace(in.Provider)
			if provider == "" {
				listing := map[string]any{"plans": cfg.Plans, "plan_limits": cfg.PlanLimits, "config": path}
				if file, err := planhistory.Default(); err == nil {
					if h, err := file.Load(); err == nil && len(h) > 0 {
						listing["history"] = h
					}
				}
				return jsonString(listing), nil
			}
			change, err := actions.SetPlan(context.Background(), path, actions.PlanRequest{
				Provider: provider, Plan: in.Plan, SpendLimitUSD: in.SpendLimitUSD, LimitWindow: in.LimitWindow,
				RateFactor: in.RateFactor, Clear: in.Clear, Price: in.Price, Currency: in.Currency,
				Since: in.Since, Actor: "mcp",
			}, time.Now().UTC())
			if err != nil {
				return "", actionError(err)
			}
			return withNote(change, applyConfig(d.ApplyConfig)), nil
		})

	s.Tool("tokenops_vendor_usage_setup").
		Description("Connect Claude subscription telemetry (the MCP twin of `tokenops vendor-usage setup claude-subscription`): verifies the claude.ai session key with Anthropic, picks the organization, reports the subscription windows Anthropic shows, or Enterprise spend against your limit, and enables it. The key is read from the " + meterKeyEnv + " environment variable or existing config, never from a tool argument: never ask the user to paste it into the chat. It never reads a browser, which would open a macOS Keychain prompt the user did not start; without a key it says to ask the user to run the setup command.").
		Handler(func(ctx context.Context, in meterSetupInput) (string, error) {
			path, err := d.path()
			if err != nil {
				return "", inputError(err)
			}
			cfg, err := config.ReadMutable(path)
			if err != nil {
				return "", inputError(err)
			}
			session := usagemeter.Session{Key: strings.TrimSpace(d.getenv(meterKeyEnv))}
			if session.Key == "" {
				// The stored session, with what travels with it: setting
				// only the key would drop its clearance and its browser.
				m := cfg.VendorUsage.ClaudeUsageMeter
				session = usagemeter.Session{Key: m.SessionKey, Clearance: m.Clearance, UserAgent: m.UserAgent,
					BrowserHeaders: m.BrowserHeaders, BrowserCookies: m.BrowserCookies}
				if m.FromBrowser {
					session.Browser = m.Browser
				}
			}
			if session.Key == "" {
				return jsonString(map[string]any{
					"error": "session_key_missing",
					"hint": "the claude.ai session is a login that must not go through this chat, and this tool does not read browsers: " +
						"that opens the browser's Keychain item, a macOS prompt the user should start themselves. " +
						"Ask the user to run `tokenops vendor-usage setup claude-subscription` in a terminal, which says what it reads before macOS asks, " +
						"or to set " + meterKeyEnv + " for this MCP server and call this tool again",
				}), nil
			}
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			conn, err := usagemeter.Verify(ctx, session, in.Org, d.MeterBaseURL)
			if err != nil {
				if errors.Is(err, usagemeter.ErrUnauthorized) {
					return jsonString(map[string]any{
						"error": "session_key_rejected",
						"hint":  "Anthropic rejected the session key — cookies rotate every few weeks; the user needs a fresh one. Nothing was written.",
					}), nil
				}
				if code, hint := meterRefusal(err); code != "" {
					return jsonString(map[string]any{"error": code, "hint": hint}), nil
				}
				return "", inputError(err)
			}
			usagemeter.Apply(&cfg, session, conn)
			if err := config.WriteMutable(path, cfg); err != nil {
				return "", inputError(err)
			}
			orgs := make([]string, 0, len(conn.Orgs))
			for _, o := range conn.Orgs {
				orgs = append(orgs, o.Name)
			}
			resp := map[string]any{
				"organization":  conn.Org.Name,
				"organizations": orgs,
				"reports":       conn.Usage.Summary(),
				"config":        path,
				"note":          applyConfig(d.ApplyConfig),
			}
			if len(conn.Usage.Unrecognised) > 0 {
				resp["unreadable"] = conn.Usage.Unrecognised
			}
			return jsonString(resp), nil
		})
	return nil
}

// meterRefusal names a 403 from claude.ai by its cause, with a hint for
// that cause, or returns "" for an error that is none. Only a challenge
// that got no clearance is fixed by the browser's cookie; a refused one is
// bound to another client or network, and a firewall block is no bot check
// at all (#1092).
func meterRefusal(err error) (code, hint string) {
	switch {
	case errors.Is(err, usagemeter.ErrClearanceRefused):
		return "clearance_refused", "Cloudflare refused the stored cf_clearance cookie that was sent. It refuses one it considers stale " +
			"while the browser still keeps it: ask the user to load claude.ai once in their browser and run " +
			"`tokenops vendor-usage setup claude-subscription` in a terminal. If that does not help, Cloudflare is refusing it for this " +
			"client or network: it binds a clearance to the browser and connection that solved its challenge (a VPN or proxy only the " +
			"browser uses, or TokenOps' HTTP client told apart by its TLS fingerprint). Running the browser's request, copied as cURL, " +
			"in the same terminal tells them apart: refused too means the network, answered means TokenOps' client; " +
			"`--paste-request` imports that copied request. Nothing was written."
	case errors.Is(err, usagemeter.ErrBotCheck):
		return "bot_check", "claude.ai's Cloudflare bot check refused the request, and no cf_clearance cookie was sent: this tool does not read the browser's. " +
			"Ask the user to run `tokenops vendor-usage setup claude-subscription` in a terminal, or with --paste-request. Nothing was written."
	case errors.Is(err, usagemeter.ErrCloudflareBlocked):
		return "cloudflare_blocked", "Cloudflare's firewall blocked the request outright: not the bot check, so no cookie or page load clears it. " +
			"It blocks this network or the request; the user can try from another network or without a VPN or proxy. Nothing was written."
	case errors.Is(err, usagemeter.ErrForbidden):
		return "forbidden", "claude.ai refused the request (403), not as a Cloudflare challenge or block and not as an expired session: " +
			"the account may not have access to that organization's usage (the `org` argument picks another). Nothing was written."
	}
	return "", ""
}
