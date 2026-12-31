package plans

import (
	"context"
	"sort"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/spend/spend"

	"go.klarlabs.de/tokenops/internal/contexts/spend/biller"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// EventReader is the read-side port consumption tallies depend on.
// sqlite-backed adapters implement it inside the CLI / MCP packages
// so this package never imports infrastructure.
type EventReader interface {
	ReadEvents(ctx context.Context, t eventschema.EventType, since time.Time) ([]*eventschema.Envelope, error)
}

// Consumption captures plan-included token totals for the headroom
// calculator. Month-to-date drives ConsumedTokens; the last seven days
// of activity drive Last7DayTokens (the burn-rate denominator).
type Consumption struct {
	ConsumedTokens int64
	Last7DayTokens int64
}

// WindowConsumption is the rolling-window counterpart to Consumption.
// MessagesInWindow is the count of plan-included PromptEvents in the
// trailing RateLimitWindow; TokensInWindow rolls up the same events'
// token totals for callers that want a token-based ratio.
type WindowConsumption struct {
	MessagesInWindow int64
	TokensInWindow   int64
	// FirstActivityAt is the earliest plan-covered event inside the
	// window, zero when there is none. A rolling window opens with its
	// first message, so this is what an estimated reset is measured from.
	FirstActivityAt time.Time
}

// ConsumptionFor sums plan_included PromptEvent tokens for the given
// provider over the current calendar month + a rolling 7-day window.
// Events without a CostSource (or set to metered/trial) are ignored.
// The `now` parameter lets tests pin the clock; production passes
// time.Now().UTC().
func ConsumptionFor(ctx context.Context, r EventReader, provider string, now time.Time) (Consumption, error) {
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	since := monthStart
	if w := now.AddDate(0, 0, -7); w.Before(monthStart) {
		// Always read at least the rolling-7-day window so the burn
		// rate is computable on the first days of a new month.
		since = w
	}

	weekCutoff := now.Add(-7 * 24 * time.Hour)
	var out Consumption
	err := scanEvents(ctx, r, since, func(env *eventschema.Envelope) {
		p, ok := env.Payload.(*eventschema.PromptEvent)
		if !ok || p.CostSource != eventschema.CostSourcePlanIncluded || string(p.Provider) != provider {
			return
		}
		tokens := p.TotalTokens
		if tokens == 0 {
			tokens = p.InputTokens + p.OutputTokens
		}
		if !env.Timestamp.Before(monthStart) {
			out.ConsumedTokens += tokens
		}
		if !env.Timestamp.Before(weekCutoff) {
			out.Last7DayTokens += tokens
		}
	})
	if err != nil {
		return Consumption{}, err
	}
	return out, nil
}

// ConsumptionInWindow tallies plan-included PromptEvents for the given
// provider over the trailing `window`. Window <= 0 returns a zero
// report — callers should branch on Plan.RateLimitWindow > 0 before
// invoking. The reader sees events going back to `window`, so the
// returned counts exhaustively cover that span.
func ConsumptionInWindow(ctx context.Context, r EventReader, provider string, now time.Time, window time.Duration) (WindowConsumption, error) {
	var out WindowConsumption
	if window <= 0 {
		return out, nil
	}
	cutoff := now.Add(-window)
	err := scanEvents(ctx, r, cutoff, func(env *eventschema.Envelope) {
		p, ok := env.Payload.(*eventschema.PromptEvent)
		if !ok || p.CostSource != eventschema.CostSourcePlanIncluded || string(p.Provider) != provider ||
			env.Timestamp.Before(cutoff) {
			return
		}
		if out.FirstActivityAt.IsZero() || env.Timestamp.Before(out.FirstActivityAt) {
			out.FirstActivityAt = env.Timestamp
		}
		if countsAsMessage(env) {
			out.MessagesInWindow++
		}
		tokens := p.TotalTokens
		if tokens == 0 {
			tokens = p.InputTokens + p.OutputTokens
		}
		out.TokensInWindow += tokens
	})
	if err != nil {
		return WindowConsumption{}, err
	}
	return out, nil
}

// perRequest reports whether an event is priced from its tokens: one
// request, or a session's aggregate that no per-turn event repeats
// (Copilot CLI writes tokens only at a session's end), rather than a
// vendor aggregate (a daily bucket, a quota snapshot). An aggregate that
// repeats tokens the per-turn events already carry is not priced:
// pricing both would count the usage twice.
func perRequest(env *eventschema.Envelope) bool {
	switch env.Attributes["granularity"] {
	case "", "assistant_turn", "request", "session":
		return true
	default:
		return false
	}
}

// countsAsMessage reports whether an event approximates one entry on
// the vendor's "messages" meter (a user prompt). Sources that emit
// finer- or coarser-grained events declare it via the granularity
// attribute: the claude-code / codex JSONL readers emit one event per
// ASSISTANT TURN (a single prompt fans out into many tool-use turns)
// and the retired stats-cache poller emitted one event per (day, model).
// Counting those against a 200-messages-per-window cap would inflate
// the meter by an order of magnitude; their tokens still count.
func countsAsMessage(env *eventschema.Envelope) bool {
	// A per-turn source that can identify which turn answered a typed
	// prompt reports it explicitly. That flag is the vendor's "messages"
	// unit, so it wins over the coarse granularity check below: without
	// it an assistant_turn stream contributes nothing at all and the
	// window meter reads 0 forever.
	if v, ok := env.Attributes["starts_user_message"]; ok {
		return v == "true"
	}
	switch env.Attributes["granularity"] {
	case "assistant_turn", "session", "daily", "bucket", "quota_snapshot", "monthly_snapshot":
		return false
	default:
		return true
	}
}

// MeteredProviders lists providers with usage billed per token this month
// (UTC): requests not covered by a plan. Headroom shows each one that has
// no plan bound as pay-as-you-go, so a gateway or API key in use appears
// without being set up.
//
// A read failure is returned, not read as "none": callers infer plan
// bindings from this, and no evidence is not the same as no plan.
func MeteredProviders(ctx context.Context, reader EventReader, now time.Time) ([]string, error) {
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	var out []string
	err := scanEvents(ctx, reader, monthStart, func(env *eventschema.Envelope) {
		if !perRequest(env) {
			return
		}
		p, ok := env.Payload.(*eventschema.PromptEvent)
		if !ok || p.CostSource != eventschema.CostSourceMetered {
			return
		}
		name := string(p.Provider)
		if name == "" || p.Provider == eventschema.ProviderUnknown || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// SpendWindowStart returns the start of the period a spend limit covers.
// An unrecognised or empty window means monthly, which is how vendor
// consoles state org limits.
func SpendWindowStart(now time.Time, window string) time.Time {
	switch strings.ToLower(strings.TrimSpace(window)) {
	case "daily", "day":
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	case "weekly", "week":
		offset := (int(now.Weekday()) + 6) % 7 // ISO weeks start Monday
		d := now.AddDate(0, 0, -offset)
		return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	default:
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
}

// SpendWindowEnd is when the spend period that began at start resets.
func SpendWindowEnd(start time.Time, window string) time.Time {
	switch strings.ToLower(strings.TrimSpace(window)) {
	case "daily", "day":
		return start.AddDate(0, 0, 1)
	case "weekly", "week":
		return start.AddDate(0, 0, 7)
	default:
		return start.AddDate(0, 1, 0)
	}
}

// SpendInWindow is what provider's usage cost since the spend window began.
//
// It is the numerator of a spend-denominated plan (usage-based Enterprise),
// which is billed at API rates from the first token, so every request
// counts at its price: the cost the proxy measured when there is one,
// otherwise the list price from price. A request stamped as covered by a
// plan still counts. That stamp was wrong for this kind of plan, and such
// usage stayed in the store at $0 until it is re-marked, so the limit
// must not read 0% because of it.
func SpendInWindow(ctx context.Context, reader EventReader, provider string, now time.Time, window string, price Pricer) (float64, error) {
	usd, _, err := spendInWindow(ctx, reader, provider, now, window, price, true)
	return usd, err
}

// BilledSpendInWindow is everything provider billed per token since the
// spend window began, through any endpoint. It is the numerator of
// pay-as-you-go: an API key is billed for every turn it runs, whether the
// harness called the vendor directly or a router passed the key on
// (FireRouter running Claude on the operator's Anthropic key).
func BilledSpendInWindow(ctx context.Context, reader EventReader, provider string, now time.Time, window string, price Pricer) (float64, error) {
	usd, _, err := spendInWindow(ctx, reader, provider, now, window, price, false)
	return usd, err
}

func spendInWindow(ctx context.Context, reader EventReader, provider string, now time.Time, window string, price Pricer, ownEndpointOnly bool) (total float64, unpriced int, err error) {
	err = scanEvents(ctx, reader, SpendWindowStart(now, window), func(env *eventschema.Envelope) {
		p, ok := env.Payload.(*eventschema.PromptEvent)
		if !ok || string(p.Provider) != provider {
			return
		}
		// The plan's limit counts only what went through the vendor's
		// own endpoint; a gateway's turn ran on an API key (ADR 0009).
		if ownEndpointOnly && !biller.PlanApplies(provider, env.Attributes["endpoint"], env.Source) {
			return
		}
		if p.CostUSD > 0 || price == nil || !perRequest(env) {
			total += p.CostUSD
			return
		}
		billed := *p
		billed.CostSource = eventschema.CostSourceMetered
		c, err := price(&billed, env.Timestamp)
		if err != nil {
			model := p.RequestModel
			if p.ResponseModel != "" {
				model = p.ResponseModel
			}
			if !spend.IsSelfTelemetryModel(model) {
				unpriced++
			}
			return
		}
		total += c
	})
	if err != nil {
		return 0, 0, err
	}
	return total, unpriced, nil
}
