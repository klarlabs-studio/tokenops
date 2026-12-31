package spend

import (
	"errors"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// DatedTable pairs a pricing Table with the instant from which it takes
// effect. It is the effective-dating primitive: an Engine built from a
// series of DatedTables prices each event at the rate card that was in
// force at the event's timestamp (ADR 0002 Phase 2).
type DatedTable struct {
	// EffectiveFrom is the UTC instant this table becomes authoritative.
	// A table is selected for an event whose Timestamp is >= EffectiveFrom
	// and < the next table's EffectiveFrom. The zero time matches every
	// event, which is how a single-table Engine (NewEngine) prices
	// timestamp-independently.
	EffectiveFrom time.Time
	// Table is the rate card in effect from EffectiveFrom onward.
	Table Table
}

// Engine computes monetary cost from observed PromptEvents. Internally it
// holds one or more effective-dated Tables sorted ascending by
// EffectiveFrom; each Compute selects the table in force at the event's
// timestamp. It is safe for concurrent use after construction; the tables
// are treated as immutable.
type Engine struct {
	// tables is sorted ascending by EffectiveFrom and always has len >= 1.
	//
	// Held atomically because a running daemon can refresh its rate card
	// while the proxy is pricing requests on other goroutines. The
	// pointer is swapped whole; a reader either sees the old card or the
	// new one, never a half-applied mix.
	tables atomic.Pointer[[]DatedTable]
	// rates remembers LookupAt's answers for the card set in tables.
	rates atomic.Pointer[rateMemo]
	// revision counts the card sets Replace installed.
	revision atomic.Uint64
}

// Revision identifies the card set the engine prices from: it changes
// whenever Replace installs a new one. What was priced at one revision
// can be kept while the revision holds. A nil engine is at 0.
func (e *Engine) Revision() uint64 {
	if e == nil {
		return 0
	}
	return e.revision.Load()
}

// rateMemo is LookupAt's answers for one card set, by the card in effect
// and the model. A month of turns names a few dozen models, so a report
// pricing each turn looked the same few rates up hundreds of thousands
// of times, and a model a card keys by a wildcard or a gateway name was
// found by walking every rate on the card.
//
// It belongs to the card set it was filled from: Replace installs a new
// set, and the first LookupAt after it starts a new memo, so no answer
// outlives the cards it came from. The cards are immutable once built.
type rateMemo struct {
	tables *[]DatedTable
	mu     sync.RWMutex
	rates  map[rateKey]rateAnswer
}

// rateKey is one LookupAt: the index of the card in effect, and the model.
type rateKey struct {
	card     int
	provider eventschema.Provider
	model    string
}

type rateAnswer struct {
	rate Rate
	err  error
}

// rateMemoCap bounds a memo: past it, answers are looked up, not kept.
const rateMemoCap = 4096

// memoFor is the memo of the card set tables, started when the one held
// is of another set.
func (e *Engine) memoFor(tables *[]DatedTable) *rateMemo {
	m := e.rates.Load()
	if m != nil && m.tables == tables {
		return m
	}
	fresh := &rateMemo{tables: tables, rates: map[rateKey]rateAnswer{}}
	if e.rates.CompareAndSwap(m, fresh) {
		return fresh
	}
	if m = e.rates.Load(); m != nil && m.tables == tables {
		return m
	}
	// Another set was installed meanwhile; this lookup keeps its own.
	return fresh
}

// dated returns the current card set. Never nil once the Engine is built.
func (e *Engine) dated() []DatedTable { return *e.tables.Load() }

// Replace swaps in a new set of dated tables, for a daemon that refreshed
// its rate card without restarting.
//
// A refresh that writes a snapshot the running process never reads is a
// no-op wearing the clothes of an update — the whole reason this exists.
// An empty set is ignored rather than installed: losing every rate is
// strictly worse than keeping a stale one.
func (e *Engine) Replace(tables []DatedTable) {
	normalized := normalizeTables(tables)
	if len(normalized) == 0 {
		return
	}
	e.tables.Store(&normalized)
	e.revision.Add(1)
}

// NewEngine builds an Engine over a single Table effective from the zero
// time, so it matches every event regardless of timestamp. Pass
// DefaultTable() (optionally merged with overrides) for production usage.
// Backward-compatible: a single-table Engine prices identically to the
// pre-effective-dating engine.
func NewEngine(t Table) *Engine {
	return NewDatedEngine([]DatedTable{{EffectiveFrom: time.Time{}, Table: t}})
}

// NewDatedEngine builds an Engine over a series of effective-dated tables.
// The tables are stored sorted ascending by EffectiveFrom. Compute selects
// the table with the greatest EffectiveFrom <= the event's Timestamp; an
// event that predates every table (or carries a zero Timestamp) uses the
// EARLIEST table, so pricing never fails for lack of a dated table.
//
// An empty tables slice yields an engine over a single empty table (every
// Lookup returns ErrUnknownModel) rather than a nil-deref hazard.
func NewDatedEngine(tables []DatedTable) *Engine {
	if len(tables) == 0 {
		tables = []DatedTable{{}}
	}
	normalized := normalizeTables(tables)
	e := &Engine{}
	e.tables.Store(&normalized)
	return e
}

// normalizeTables fills defaults and sorts ascending by EffectiveFrom.
func normalizeTables(tables []DatedTable) []DatedTable {
	normalized := make([]DatedTable, len(tables))
	copy(normalized, tables)
	for i := range normalized {
		if normalized[i].Table.Rates == nil {
			normalized[i].Table.Rates = map[Key]Rate{}
		}
		if normalized[i].Table.Currency == "" {
			normalized[i].Table.Currency = "USD"
		}
	}
	sort.SliceStable(normalized, func(i, j int) bool {
		return normalized[i].EffectiveFrom.Before(normalized[j].EffectiveFrom)
	})
	return normalized
}

// tableFor returns the rate card in effect at ts: the table with the
// greatest EffectiveFrom <= ts. When ts predates every table (including the
// zero time), it returns the earliest table so pricing never fails for lack
// of a dated table.
func (e *Engine) tableFor(ts time.Time) Table {
	tables := e.dated()
	return tables[indexFor(tables, ts)].Table
}

// indexFor is the index of the table in effect at ts in tables, sorted
// ascending: the earliest when ts predates them all.
func indexFor(tables []DatedTable, ts time.Time) int {
	selected := 0
	for i, dt := range tables {
		if dt.EffectiveFrom.After(ts) {
			break
		}
		selected = i
	}
	return selected
}

// LookupAt is provider's model on the rate card in effect at ts. The card
// in force is authoritative for every model it prices. A model it does not
// price is priced by the nearest card that does: the latest earlier one,
// whose rate was in force when the model was last listed, else the
// earliest later one, which first listed it. A turn that was recorded used
// a model that existed, so the card nearest in time is better evidence of
// its price than none (ADR 0002, amended 2026-10-29).
func (e *Engine) LookupAt(provider eventschema.Provider, model string, ts time.Time) (Rate, error) {
	set := e.tables.Load()
	tables := *set
	at := indexFor(tables, ts)
	m := e.memoFor(set)
	k := rateKey{card: at, provider: provider, model: model}
	m.mu.RLock()
	a, ok := m.rates[k]
	m.mu.RUnlock()
	if ok {
		return a.rate, a.err
	}
	rate, err := lookupIn(tables, at, provider, model)
	m.mu.Lock()
	if len(m.rates) < rateMemoCap {
		m.rates[k] = rateAnswer{rate: rate, err: err}
	}
	m.mu.Unlock()
	return rate, err
}

// lookupIn is LookupAt on tables, the card at index at in effect.
func lookupIn(tables []DatedTable, at int, provider eventschema.Provider, model string) (Rate, error) {
	rate, err := tables[at].Table.Lookup(provider, model)
	if err == nil || !errors.Is(err, ErrUnknownModel) {
		return rate, err
	}
	for i := at - 1; i >= 0; i-- {
		if r, lerr := tables[i].Table.Lookup(provider, model); lerr == nil {
			return r, nil
		}
	}
	for i := at + 1; i < len(tables); i++ {
		if r, lerr := tables[i].Table.Lookup(provider, model); lerr == nil {
			return r, nil
		}
	}
	return Rate{}, err
}

// Currency returns the ISO 4217 code costs are denominated in, taken from
// the latest-effective table.
func (e *Engine) Currency() string { t := e.dated(); return t[len(t)-1].Table.Currency }

// Table returns the LATEST-effective pricing table — the "current rates"
// most callers want. Historical repricing goes through Compute, which
// selects per-event. Callers must not mutate the returned table.
func (e *Engine) Table() Table { t := e.dated(); return t[len(t)-1].Table }

// TableAt returns the rate card that was in effect at ts.
//
// Exported for callers that price with their own arithmetic rather than
// through Compute — the coaching hook, which has to split cache reads
// from cache writes differently per client. They still need the DATED
// card: pricing a turn from three weeks ago at today's rates, or at a
// baseline that predates the model entirely, is the same mistake in two
// directions.
func (e *Engine) TableAt(ts time.Time) Table { return e.tableFor(ts) }

// Compute returns the monetary cost of a PromptEvent. Cached input tokens
// are billed at the cached rate when set; the remaining input tokens use
// the regular input rate. Returns ErrUnknownModel when the event's
// (provider, model) is not in the table — callers commonly fall back to
// zero cost and emit a structured warning.
//
// Plan-included and trial events short-circuit to zero cost: the
// request is covered by a flat-rate subscription or vendor-issued
// credit, so per-token billing does not apply. The token counts still
// flow through the analytics pipeline so plan quota / headroom math
// (internal/contexts/spend/plans) sees them.
func (e *Engine) Compute(p *eventschema.PromptEvent) (float64, error) {
	return e.ComputeAt(p, time.Time{})
}

// ComputeAt is Compute priced at the rate card in effect at the instant at
// (ADR 0002 Phase 2 effective dating). The PromptEvent itself carries no
// occurrence time — it lives on the enclosing Envelope — so callers that
// know the event's timestamp (the analytics repricing pipeline, the proxy
// envelope path) pass it here to price historical events at the rate that
// was in force then. A zero at (or an event predating every dated table)
// prices at the earliest table, so costing never fails for lack of a dated
// table. For a single-table Engine (NewEngine) at is irrelevant: every
// instant selects the one table, so ComputeAt == Compute.
func (e *Engine) ComputeAt(p *eventschema.PromptEvent, at time.Time) (float64, error) {
	return e.compute(p, at, p != nil && p.InputTokens > LongPromptTokens)
}

// ComputeSumAt is ComputeAt for the summed usage of several requests, which
// all had a long prompt or all did not: the sum's own length says nothing
// about what each request paid (see LongPromptTokens).
func (e *Engine) ComputeSumAt(p *eventschema.PromptEvent, longPrompts bool, at time.Time) (float64, error) {
	return e.compute(p, at, longPrompts)
}

// SummedUsageSource names the events that each hold the summed usage of
// every request in a bucket of time: the Anthropic Admin API usage report.
const SummedUsageSource = "vendor-usage-anthropic"

// ErrLongPromptUnknown means summed usage holds more input than one short
// prompt, of a model that prices long prompts higher: whether any request
// in it was long is not recorded, so it has no price.
var ErrLongPromptUnknown = errors.New("spend: prompt lengths unknown, so no price for a model with a long-prompt price")

// ComputeSummedAt is ComputeAt for usage summed over requests nobody
// recorded one by one. A sum within LongPromptTokens holds only short
// requests; above it, a model with a long-prompt price has no price
// (ErrLongPromptUnknown) rather than a guessed one.
func (e *Engine) ComputeSummedAt(p *eventschema.PromptEvent, at time.Time) (float64, error) {
	if p != nil && p.InputTokens > LongPromptTokens &&
		p.CostSource != eventschema.CostSourcePlanIncluded && p.CostSource != eventschema.CostSourceTrial {
		model := p.RequestModel
		if p.ResponseModel != "" {
			model = p.ResponseModel
		}
		rate, err := e.LookupAt(p.Provider, model, at)
		if err != nil {
			return 0, err
		}
		if rate.LongPromptTimes > 0 {
			return 0, ErrLongPromptUnknown
		}
	}
	return e.compute(p, at, false)
}

func (e *Engine) compute(p *eventschema.PromptEvent, at time.Time, long bool) (float64, error) {
	if p == nil {
		return 0, ErrUnknownModel
	}
	switch p.CostSource {
	case eventschema.CostSourcePlanIncluded, eventschema.CostSourceTrial:
		return 0, nil
	}
	model := p.RequestModel
	if p.ResponseModel != "" {
		// Prefer the model the provider actually billed against.
		model = p.ResponseModel
	}
	// Price at the rate card that was in effect at the event's timestamp,
	// or the nearest one that lists the model.
	rate, err := e.LookupAt(p.Provider, model, at)
	if err != nil {
		return 0, err
	}
	if long {
		rate = rate.long()
	}
	// Cache reads and writes are both portions of InputTokens. Reported
	// counts are clamped to the input they belong to, reads first.
	cached := clampTokens(p.CachedInputTokens, p.InputTokens)
	written := clampTokens(p.CacheWriteInputTokens, p.InputTokens-cached)
	written1h := clampTokens(p.CacheWrite1hInputTokens, written)
	uncached := p.InputTokens - cached - written

	cost := perMillion(uncached, rate.InputPerMillion) +
		perMillion(cached, rate.CacheReadRate()) +
		perMillion(written-written1h, rate.CacheWriteRate()) +
		perMillion(written1h, rate.CacheWrite1hRate()) +
		perMillion(p.OutputTokens, rate.OutputPerMillion)
	return cost, nil
}

// Apply stamps Compute's result onto p.CostUSD. Errors leave the value
// untouched so a missing-rate entry does not zero out a previously
// computed cost.
func (e *Engine) Apply(p *eventschema.PromptEvent) error {
	return e.ApplyAt(p, time.Time{})
}

// ApplyAt is Apply priced at the rate card in effect at at (see ComputeAt).
func (e *Engine) ApplyAt(p *eventschema.PromptEvent, at time.Time) error {
	cost, err := e.ComputeAt(p, at)
	if err != nil {
		return err
	}
	p.CostUSD = cost
	return nil
}

// ApplyToEnvelope is a convenience that calls ApplyAt when env carries a
// PromptEvent payload and is a no-op otherwise. The envelope's Timestamp is
// the event's occurrence time, so the cost is stamped at the rate card in
// effect then (effective dating). Workflow / Optimization / Coaching events
// do not carry direct token counts wired to a model, so they are left to
// the analytics aggregator to roll up.
func (e *Engine) ApplyToEnvelope(env *eventschema.Envelope) error {
	if env == nil {
		return nil
	}
	p, ok := env.Payload.(*eventschema.PromptEvent)
	if !ok {
		return nil
	}
	return e.ApplyAt(p, env.Timestamp)
}

// perMillion is a small helper that turns a token count and a $/M rate
// into a USD figure. Kept private because the math is trivial but the
// accidental swap of factors would silently mis-cost everything.
// clampTokens bounds a reported token count to [0, limit].
func clampTokens(n, limit int64) int64 {
	return max(0, min(n, limit))
}

// orRate returns rate, or fallback when the card leaves rate unset.
func orRate(rate, fallback float64) float64 {
	if rate == 0 {
		return fallback
	}
	return rate
}

func perMillion(tokens int64, ratePerMillion float64) float64 {
	if tokens <= 0 || ratePerMillion <= 0 {
		return 0
	}
	return float64(tokens) * ratePerMillion / 1_000_000.0
}
