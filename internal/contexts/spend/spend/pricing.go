// Package spend computes monetary cost for LLM requests. Pricing is held
// in a per-provider, per-model table; the engine looks up the rate for an
// observed PromptEvent and emits a USD figure (or a configurable currency).
//
// The package is intentionally a pure function over the event schema:
// callers (proxy-events, analytics aggregator) decide when to recompute,
// and the engine never touches storage. This keeps the data path simple —
// the proxy stamps a live cost on every envelope, and the analytics layer
// can reprice historical events with an updated table when rates change.
package spend

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// Rate captures the per-million-token price of a single model. Values are
// in the price table's Currency.
type Rate struct {
	// InputPerMillion is the price of one million input (prompt) tokens.
	InputPerMillion float64
	// OutputPerMillion is the price of one million output tokens.
	OutputPerMillion float64
	// CachedInputPerMillion is the price of cached input tokens. When zero,
	// callers must fall back to InputPerMillion.
	CachedInputPerMillion float64
	// CacheWritePerMillion is the price of input tokens written to the
	// prompt cache (a five-minute entry). When zero, callers fall back to
	// InputPerMillion.
	CacheWritePerMillion float64
	// CacheWrite1hPerMillion is the price of a one-hour cache write. When
	// zero, callers fall back to CacheWritePerMillion.
	CacheWrite1hPerMillion float64
	// LongPromptTimes multiplies every price for a request whose prompt is
	// over LongPromptTokens. Zero: one price at any length.
	LongPromptTimes float64
}

// LongPromptTokens is the prompt length above which a model with a long
// prompt price charges it. A prompt's length is all its input tokens, cache
// reads and writes included.
const LongPromptTokens = 100_000

// ForPrompt is the rate one request with a prompt of that many tokens pays.
func (r Rate) ForPrompt(tokens int64) Rate {
	if tokens > LongPromptTokens {
		return r.long()
	}
	return r
}

func (r Rate) long() Rate {
	if r.LongPromptTimes > 0 {
		r.InputPerMillion *= r.LongPromptTimes
		r.OutputPerMillion *= r.LongPromptTimes
		r.CachedInputPerMillion *= r.LongPromptTimes
		r.CacheWritePerMillion *= r.LongPromptTimes
		r.CacheWrite1hPerMillion *= r.LongPromptTimes
	}
	return r
}

// Effective returns r with zero values backfilled from a default Rate so
// partial overrides (e.g. a YAML override that only sets the output price)
// remain usable.
func (r Rate) Effective(def Rate) Rate {
	if r.InputPerMillion == 0 {
		r.InputPerMillion = def.InputPerMillion
	}
	if r.OutputPerMillion == 0 {
		r.OutputPerMillion = def.OutputPerMillion
	}
	if r.CachedInputPerMillion == 0 {
		r.CachedInputPerMillion = def.CachedInputPerMillion
	}
	if r.CacheWritePerMillion == 0 {
		r.CacheWritePerMillion = def.CacheWritePerMillion
	}
	if r.CacheWrite1hPerMillion == 0 {
		r.CacheWrite1hPerMillion = def.CacheWrite1hPerMillion
	}
	if r.LongPromptTimes == 0 {
		r.LongPromptTimes = def.LongPromptTimes
	}
	return r
}

// CacheReadRate is the price of a cache read, the input price when the
// card publishes none.
func (r Rate) CacheReadRate() float64 { return orRate(r.CachedInputPerMillion, r.InputPerMillion) }

// CacheWriteRate is the price of a five-minute cache write, the input
// price when the card publishes none.
func (r Rate) CacheWriteRate() float64 { return orRate(r.CacheWritePerMillion, r.InputPerMillion) }

// CacheWrite1hRate is the price of a one-hour cache write, the
// five-minute write price when the card publishes none.
func (r Rate) CacheWrite1hRate() float64 { return orRate(r.CacheWrite1hPerMillion, r.CacheWriteRate()) }

// Table is the lookup index from (provider, model) to Rate. Models are
// matched by exact ID first, then by a registered prefix ("gpt-4o*"), so a
// dated or aliased ID takes its model's rate without a row of its own (see
// IsVariantSuffix).
type Table struct {
	// Currency is the ISO 4217 code rates are denominated in (default USD).
	Currency string
	// Rates maps (provider, modelOrPrefix) → Rate. Lookup uses the raw key
	// for exact matches and the same key with a trailing "*" for prefix
	// matches, e.g. "gpt-4o-*".
	Rates map[Key]Rate
}

// Key uniquely identifies a row in Table.Rates.
type Key struct {
	Provider eventschema.Provider
	Model    string
}

// ErrUnknownModel is returned by Lookup when no rate matches the request.
// Callers use errors.Is to detect this condition and decide whether to
// charge zero, log a warning, or refuse to record cost.
var ErrUnknownModel = errors.New("spend: no rate for provider/model")

// ErrNoModelsForProvider is returned by Cheapest when the table has no
// rows for the requested provider. Callers (coaching router etc.) use
// this to fall back to a local backend or disable LLM features.
var ErrNoModelsForProvider = errors.New("spend: no models registered for provider")

// Cheapest returns the lowest-cost model identifier for provider, using
// blended input+output rate as the cost metric. Prefix rows ("gpt-4o-*")
// are returned with the literal "*" suffix because callers usually want
// a concrete model name; the caller is expected to resolve "*" to a real
// snapshot they support (or trim it for downstream APIs that accept the
// family name verbatim — Anthropic does).
//
// Rationale for blended (input + output) cost: real coaching workloads
// generate small output relative to input, so a model with a cheap input
// rate but expensive output rate often still wins. This metric tracks
// that. Future enhancements (token-weighted choice, latency-aware) can
// extend without breaking the signature.
func (t Table) Cheapest(provider eventschema.Provider) (string, Rate, error) {
	var (
		bestModel string
		bestRate  Rate
		bestCost  = -1.0
	)
	for k, r := range t.Rates {
		if k.Provider != provider {
			continue
		}
		cost := r.InputPerMillion + r.OutputPerMillion
		// Equal prices go to the first name, not to the map's order.
		if bestCost < 0 || cost < bestCost || cost == bestCost && k.Model < bestModel {
			bestCost = cost
			bestModel = k.Model
			bestRate = r
		}
	}
	if bestCost < 0 {
		return "", Rate{}, fmt.Errorf("%w: provider=%s", ErrNoModelsForProvider, provider)
	}
	return bestModel, bestRate, nil
}

// MergeOverrides returns a new Table that layers overrides on top of t.
// An override Rate that leaves a field zero inherits from the matching
// base row (per Rate.Effective), so partial YAML overrides are safe.
func (t Table) MergeOverrides(overrides Table) Table {
	merged := Table{
		Currency: t.Currency,
		Rates:    make(map[Key]Rate, len(t.Rates)+len(overrides.Rates)),
	}
	if overrides.Currency != "" {
		merged.Currency = overrides.Currency
	}
	maps.Copy(merged.Rates, t.Rates)
	for k, v := range overrides.Rates {
		if base, ok := merged.Rates[k]; ok {
			merged.Rates[k] = v.Effective(base)
		} else {
			// A new key, such as a dated id in a fetched list, keeps the
			// long-prompt price of the row that priced it until now.
			if _, r, err := t.match(k.Provider, strings.TrimSuffix(k.Model, "*")); err == nil && v.LongPromptTimes == 0 {
				v.LongPromptTimes = r.LongPromptTimes
			}
			merged.Rates[k] = v
		}
	}
	return merged
}

// Without returns a copy of t with the given keys removed. It is used to keep
// hand-verified ("pinned") baseline rows from being overridden by a fetched
// pricing snapshot: the snapshot's rows for those keys are dropped before it
// is merged, so the baseline value survives. An empty/nil key set is a copy.
func (t Table) Without(keys map[Key]bool) Table {
	out := Table{
		Currency: t.Currency,
		Rates:    make(map[Key]Rate, len(t.Rates)),
	}
	for k, v := range t.Rates {
		if keys[k] {
			continue
		}
		out.Rates[k] = v
	}
	return out
}

// Lookup resolves the rate for (provider, model). It first tries an exact
// match, then falls back to the longest-prefix entry whose key ends with
// "*" and whose model this is under another spelling — "gpt-4o-2024-08-06"
// matches "gpt-4o*", "claude-opus-5-6" does not match "claude-opus-5*".
// Returns ErrUnknownModel when nothing matches: a model the card does not
// list is unpriced, never priced as another.
func (t Table) Lookup(provider eventschema.Provider, model string) (Rate, error) {
	_, r, err := t.match(provider, model)
	return r, err
}

// CatalogModel is the row of t that prices provider's model: its ID with a
// prefix row's "*" dropped ("claude-opus-4-8" for
// "claude-opus-4-8-20261001"), under the provider whose row it is (a
// reseller's model is its vendor's). False when no row prices it, and for
// what is priced at nothing without a row: a router's free variant, a
// model run locally.
func (t Table) CatalogModel(provider eventschema.Provider, model string) (Key, bool) {
	k, _, err := t.match(provider, model)
	return k, err == nil && k.Model != ""
}

// match is Lookup with the key of the row that priced the model, the
// zero key when the price is nothing without a row.
func (t Table) match(provider eventschema.Provider, model string) (Key, Rate, error) {
	if model == "" {
		return Key{}, Rate{}, fmt.Errorf("%w: empty model", ErrUnknownModel)
	}
	if r, ok := t.Rates[Key{provider, model}]; ok {
		return Key{provider, model}, r, nil
	}
	var (
		bestRate Rate
		bestKey  Key
		bestLen  int
		found    bool
	)
	for k, v := range t.Rates {
		if k.Provider != provider {
			continue
		}
		if !strings.HasSuffix(k.Model, "*") {
			continue
		}
		prefix := strings.TrimSuffix(k.Model, "*")
		rest, ok := strings.CutPrefix(model, prefix)
		if !ok || !IsVariantSuffix(rest) {
			continue
		}
		if len(prefix) > bestLen {
			bestLen = len(prefix)
			bestRate = v
			bestKey = Key{provider, prefix}
			found = true
		}
	}
	if found {
		return bestKey, bestRate, nil
	}
	// A gateway records its own namespace ("accounts/fireworks/
	// models/kimi-k3"); the card keys the bare name. Retry once
	// without it.
	if bare := gatewayModel(model); bare != model {
		return t.match(provider, bare)
	}
	// A "-latest" alias points at the vendor's current version, which
	// the card keys by its own name ("gpt-5.2-chat-latest" is
	// "gpt-5.2-chat").
	if base, ok := strings.CutSuffix(model, "-latest"); ok && base != "" {
		return t.match(provider, base)
	}
	// A ":free" variant is a router's free tier of a model
	// (OpenRouter, Kilo): it costs nothing, whether or not the card
	// lists it, and catalogs drop the variants as they rotate.
	if strings.HasSuffix(model, FreeVariantSuffix) {
		return Key{}, Rate{}, nil
	}
	// A model run on the operator's own machine has no vendor bill.
	if LocalModel(provider, model) {
		return Key{}, Rate{}, nil
	}
	// A reseller's model its own list does not price is valued at
	// its vendor's list price, as the lists that do price it are.
	if vendor, vendorModel, ok := resoldModel(provider, model); ok {
		return t.match(vendor, vendorModel)
	}
	return Key{}, Rate{}, fmt.Errorf("%w: provider=%s model=%s", ErrUnknownModel, provider, model)
}

// resellers are the providers that serve other vendors' models at those
// vendors' list prices: models.dev's GitHub Copilot list prices each model
// at its vendor's rate, so a model missing from it takes the vendor's.
var resellers = map[eventschema.Provider]bool{eventschema.ProviderGitHub: true}

// vendorFamilies names the vendor behind a model by its family prefix.
var vendorFamilies = []struct {
	prefix string
	vendor eventschema.Provider
}{
	{"claude-", eventschema.ProviderAnthropic},
	{"gpt-", eventschema.ProviderOpenAI},
	{"gemini-", eventschema.ProviderGemini},
	{"grok-", eventschema.ProviderXAI},
}

// resoldModel is the vendor and the vendor's own ID of a model a reseller
// serves; false for a provider that is not a reseller or a model of no
// known family. Copilot writes Claude versions with dots
// ("claude-opus-4.6") where Anthropic writes dashes ("claude-opus-4-6").
func resoldModel(provider eventschema.Provider, model string) (eventschema.Provider, string, bool) {
	if !resellers[provider] {
		return "", "", false
	}
	for _, f := range vendorFamilies {
		if !strings.HasPrefix(model, f.prefix) {
			continue
		}
		if f.vendor == eventschema.ProviderAnthropic {
			model = strings.ReplaceAll(model, ".", "-")
		}
		return f.vendor, model, true
	}
	return "", "", false
}

// FreeVariantSuffix marks a router's free tier of a model.
const FreeVariantSuffix = ":free"

// localRuntimes run models on the operator's own machine.
var localRuntimes = map[eventschema.Provider]bool{
	eventschema.ProviderOllama: true, "llamacpp": true, eventschema.ProviderLMStudio: true,
}

// LocalModel reports a model run on the operator's own machine, which no
// vendor bills. Ollama also serves Ollama Cloud models, tagged "-cloud"
// ("gpt-oss:120b-cloud") or "cloud" ("glm-4.6:cloud"), which are billed.
func LocalModel(provider eventschema.Provider, model string) bool {
	if !localRuntimes[eventschema.Provider(strings.ToLower(string(provider)))] {
		return false
	}
	_, tag, ok := strings.Cut(model, ":")
	return !ok || (tag != "cloud" && !strings.HasSuffix(tag, "-cloud"))
}

// gatewayModel drops a gateway account namespace from a model ID,
// "accounts/<account>/models/<name>" or ".../routers/<name>".
func gatewayModel(model string) string {
	// "[1m]" names a context-window variant, which a gateway prices the
	// same as the base model.
	if i := strings.Index(model, "["); i > 0 && strings.HasSuffix(model, "]") {
		model = model[:i]
	}
	parts := strings.Split(model, "/")
	if len(parts) == 4 && parts[0] == "accounts" && (parts[2] == "models" || parts[2] == "routers") {
		return parts[3]
	}
	return model
}

// LookupAnyProvider prices a model when the vendor behind it is not
// known — the case a reseller creates.
//
// Cursor reports `grok-4.6` without saying whose model it is, and the
// card is keyed by (provider, model). Searching every provider answers
// it, but only when the answer is unambiguous: if two vendors both price
// a model of that name, this reports not-found rather than picking one.
// A rate chosen by coin flip is worse than an honest "unpriced", which
// the callers already surface.
func (t Table) LookupAnyProvider(model string) (Rate, eventschema.Provider, error) {
	if model == "" {
		return Rate{}, "", fmt.Errorf("%w: empty model", ErrUnknownModel)
	}
	var (
		found    []eventschema.Provider
		rate     Rate
		provider eventschema.Provider
	)
	seen := map[eventschema.Provider]bool{}
	for p := range providersIn(t) {
		r, err := t.Lookup(p, model)
		if err != nil || seen[p] {
			continue
		}
		seen[p] = true
		found = append(found, p)
		rate, provider = r, p
	}
	switch len(found) {
	case 0:
		return Rate{}, "", fmt.Errorf("%w: no provider prices %s", ErrUnknownModel, model)
	case 1:
		return rate, provider, nil
	default:
		return Rate{}, "", fmt.Errorf("%w: %s is priced by %d providers; ambiguous", ErrUnknownModel, model, len(found))
	}
}

// providersIn lists the distinct providers the table prices.
func providersIn(t Table) map[eventschema.Provider]struct{} {
	out := map[eventschema.Provider]struct{}{}
	for k := range t.Rates {
		out[k.Provider] = struct{}{}
	}
	return out
}

// SelfTelemetryModel is the pseudo-model TokenOps records its own activity
// under (a ping per MCP tool call).
const SelfTelemetryModel = "mcp-session"

// IsSelfTelemetryModel reports whether model is one of TokenOps' own
// pseudo-models. They are not model calls, so they will never have a rate
// and are no gap in the prices.
func IsSelfTelemetryModel(model string) bool { return model == SelfTelemetryModel }
