package analytics

import (
	"context"
	"errors"
	"time"
)

// ErrNotInitialised reports an Aggregator with no store to read. A Store
// implementation returns it too when it is itself nil (a nil *sqlite.Store
// passed to New), so the two read the same to a caller.
var ErrNotInitialised = errors.New("analytics: aggregator not initialised")

// Store is the port the aggregator reads the event store through.
// *sqlite.Store implements it over the events table. It answers sums and
// groupings only; pricing, provenance and coverage are the aggregator's.
//
// Every method narrows to the prompt events that carry usage, by the
// Filter, with Filter.ExcludedSources applied.
type Store interface {
	// BucketUsage reads the window once and returns its usage per
	// (bucket, group key), with the pricing groups the aggregator prices
	// those rows from. widthSec is the bucket width.
	BucketUsage(ctx context.Context, f Filter, widthSec int64, group Group) (BucketUsage, error)
	// WindowUsage reads the window once and returns its totals, with the
	// pricing groups the aggregator prices them from.
	WindowUsage(ctx context.Context, f Filter) (WindowUsage, error)
	// CacheTotals sums input, cache-read input and output tokens.
	CacheTotals(ctx context.Context, f Filter) (CacheTotals, error)
	// SessionUsage lists each event that belongs to a session, oldest
	// first.
	SessionUsage(ctx context.Context, f Filter) ([]SessionUsage, error)
}

// The pricing groups split a window's events by how their cost is
// accounted:
//
//   - Uncosted is metered traffic stored without a cost: what the
//     aggregator recomputes from the rate card. Plan-included and trial
//     events are zero-cost by design and never repriced as spend.
//   - PlanCovered is plan-included and trial traffic: what the
//     API-equivalent figure values at list price.
//
// Metered events stored with a cost are in neither: their stored cost is
// authoritative.

// BucketUsage is a window's usage per (bucket, group key).
type BucketUsage struct {
	// Rows has one Row per (bucket, group key), in that order, with
	// BucketStart, GroupKey, Requests, the token sums and the stored
	// CostUSD set.
	Rows []Row
	// Uncosted and PlanCovered sum their events per (bucket, group key,
	// provider, model), in that order. PricingGroup.At is the bucket
	// start, GroupKey the row's key.
	Uncosted, PlanCovered []PricingGroup
}

// WindowUsage is a window's usage in total.
type WindowUsage struct {
	// Totals has Requests, the token sums and the stored CostUSD.
	Totals Summary
	// Uncosted and PlanCovered sum their events per (UTC day, provider,
	// model). PricingGroup.At is the group's latest event: the rate card
	// in effect then prices it. Uncosted is ordered by provider, model and
	// day; PlanCovered by day, provider and model.
	Uncosted, PlanCovered []PricingGroup
}

// PricingGroup is the usage of one provider and model inside a group,
// summed so a single rate-card lookup prices all of it.
type PricingGroup struct {
	// At is when the group is priced: its bucket start, or for a daily
	// group its latest event.
	At       time.Time
	GroupKey string
	Provider string
	Model    string
	Events   int64
	// InputTokens includes the cache portions below.
	InputTokens, OutputTokens         int64
	CacheReadTokens, CacheWriteTokens int64
	CacheWrite1hTokens                int64
	// LongPrompts says every request in the group had a prompt over
	// spend.LongPromptTokens; otherwise none did.
	LongPrompts bool
	// PromptLengthUnknown says the group is summed usage above
	// spend.LongPromptTokens: which of its requests were long is not
	// recorded (LongPrompts is then false).
	PromptLengthUnknown bool
}

// TokenSplit is a part of a figure's tokens, by kind. Input includes the
// cache portions, as everywhere.
type TokenSplit struct {
	Input, Output, CacheRead, CacheWrite, CacheWrite1h int64
}

// Plus is s and o together.
func (s TokenSplit) Plus(o TokenSplit) TokenSplit {
	return TokenSplit{s.Input + o.Input, s.Output + o.Output, s.CacheRead + o.CacheRead,
		s.CacheWrite + o.CacheWrite, s.CacheWrite1h + o.CacheWrite1h}
}

// Minus is s without o, no field below zero.
func (s TokenSplit) Minus(o TokenSplit) TokenSplit {
	return TokenSplit{max(s.Input-o.Input, 0), max(s.Output-o.Output, 0), max(s.CacheRead-o.CacheRead, 0),
		max(s.CacheWrite-o.CacheWrite, 0), max(s.CacheWrite1h-o.CacheWrite1h, 0)}
}

// CacheTotals is the cache split of a window's input.
type CacheTotals struct {
	InputTokens, CachedInputTokens, OutputTokens int64
}

// SessionUsage is one session event's usage as stored.
type SessionUsage struct {
	SessionID string
	At        time.Time
	Provider  string
	Model     string
	// InputTokens includes the cache portions below.
	InputTokens, OutputTokens, TotalTokens int64
	CacheReadTokens, CacheWriteTokens      int64
	CacheWrite1hTokens                     int64
	// CostUSD is the stored cost, 0 when none was stored.
	CostUSD float64
	// WorkflowID and ExecutionID are what the turn was recorded under,
	// empty when nothing named them.
	WorkflowID, ExecutionID string // Source is the reader or client that recorded the turn; Endpoint
	// the route it went through (ADR 0009), empty when none is recorded.
	Source, Endpoint string
	// PlanCovered is plan-included or trial usage, billed nothing.
	PlanCovered bool
	// Latency is how long the turn took, zero when not recorded.
	Latency time.Duration
}
