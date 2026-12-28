package spend

import (
	"errors"
	"math"
	"testing"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

const epsilon = 1e-9

func approxEqual(a, b float64) bool {
	return math.Abs(a-b) <= epsilon
}

func TestComputeOpenAIGPT4oMini(t *testing.T) {
	e := NewEngine(DefaultTable())
	p := &eventschema.PromptEvent{
		Provider:     eventschema.ProviderOpenAI,
		RequestModel: "gpt-4o-mini",
		InputTokens:  1_000_000,
		OutputTokens: 1_000_000,
	}
	cost, err := e.Compute(p)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	want := 0.15 + 0.60
	if !approxEqual(cost, want) {
		t.Errorf("cost = %.6f, want %.6f", cost, want)
	}
}

func TestComputePrefersResponseModel(t *testing.T) {
	e := NewEngine(DefaultTable())
	p := &eventschema.PromptEvent{
		Provider:      eventschema.ProviderOpenAI,
		RequestModel:  "gpt-4o-mini", // cheap
		ResponseModel: "gpt-4o-2024-08-06",
		InputTokens:   1_000_000,
		OutputTokens:  0,
	}
	cost, err := e.Compute(p)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	// gpt-4o* input rate is $2.50/M, mini is $0.15/M — must bill the gpt-4o.
	if !approxEqual(cost, 2.50) {
		t.Errorf("cost = %.6f, want 2.50 (gpt-4o input rate)", cost)
	}
}

func TestComputeCachedInputBilling(t *testing.T) {
	e := NewEngine(DefaultTable())
	// 1M total input, 500K cached, 0 output. Cached is half rate ($0.075/M)
	// vs. regular ($0.15/M) for gpt-4o-mini.
	p := &eventschema.PromptEvent{
		Provider:          eventschema.ProviderOpenAI,
		RequestModel:      "gpt-4o-mini",
		InputTokens:       1_000_000,
		CachedInputTokens: 500_000,
	}
	cost, err := e.Compute(p)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	want := perMillion(500_000, 0.15) + perMillion(500_000, 0.075)
	if !approxEqual(cost, want) {
		t.Errorf("cost = %.6f, want %.6f", cost, want)
	}
}

func TestComputeCachedFallsBackToInputWhenZero(t *testing.T) {
	e := NewEngine(DefaultTable())
	// gpt-4-turbo has no cached rate set in default table.
	p := &eventschema.PromptEvent{
		Provider:          eventschema.ProviderOpenAI,
		RequestModel:      "gpt-4-turbo-2024-04-09",
		InputTokens:       1_000_000,
		CachedInputTokens: 1_000_000,
	}
	cost, err := e.Compute(p)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	if !approxEqual(cost, 10.00) {
		t.Errorf("cost = %.6f, want 10.00 (full input rate)", cost)
	}
}

func TestComputeUnknownModel(t *testing.T) {
	e := NewEngine(DefaultTable())
	_, err := e.Compute(&eventschema.PromptEvent{
		Provider: eventschema.ProviderOpenAI, RequestModel: "nonsense-model",
	})
	if !errors.Is(err, ErrUnknownModel) {
		t.Errorf("err = %v, want ErrUnknownModel", err)
	}
}

func TestPrefixLookupChoosesLongestMatch(t *testing.T) {
	tab := Table{
		Currency: "USD",
		Rates: map[Key]Rate{
			{eventschema.ProviderOpenAI, "gpt-4*"}:      {InputPerMillion: 1, OutputPerMillion: 1},
			{eventschema.ProviderOpenAI, "gpt-4-0613*"}: {InputPerMillion: 5, OutputPerMillion: 5},
		},
	}
	r, err := tab.Lookup(eventschema.ProviderOpenAI, "gpt-4-0613-preview")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if r.InputPerMillion != 5 {
		t.Errorf("expected longer-prefix match (rate=5), got %f", r.InputPerMillion)
	}
}

func TestExactMatchBeatsPrefix(t *testing.T) {
	tab := Table{
		Currency: "USD",
		Rates: map[Key]Rate{
			{eventschema.ProviderOpenAI, "gpt-4o*"}:           {InputPerMillion: 2.50, OutputPerMillion: 10},
			{eventschema.ProviderOpenAI, "gpt-4o-2024-08-06"}: {InputPerMillion: 1.00, OutputPerMillion: 4},
		},
	}
	r, err := tab.Lookup(eventschema.ProviderOpenAI, "gpt-4o-2024-08-06")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if r.InputPerMillion != 1.00 {
		t.Errorf("exact match lost: %f", r.InputPerMillion)
	}
}

func TestApplyStampsCost(t *testing.T) {
	e := NewEngine(DefaultTable())
	p := &eventschema.PromptEvent{
		Provider: eventschema.ProviderAnthropic, RequestModel: "claude-sonnet-4-6",
		InputTokens: 100_000, OutputTokens: 50_000,
	}
	if err := e.Apply(p); err != nil {
		t.Fatalf("apply: %v", err)
	}
	want := perMillion(100_000, 3.00) + perMillion(50_000, 15.00)
	if !approxEqual(p.CostUSD, want) {
		t.Errorf("CostUSD = %.6f, want %.6f", p.CostUSD, want)
	}
}

func TestApplyToEnvelopeIgnoresNonPrompt(t *testing.T) {
	e := NewEngine(DefaultTable())
	env := &eventschema.Envelope{
		Type: eventschema.EventTypeWorkflow,
		Payload: &eventschema.WorkflowEvent{
			WorkflowID: "wf", State: eventschema.WorkflowStateProgress,
		},
	}
	if err := e.ApplyToEnvelope(env); err != nil {
		t.Errorf("non-prompt envelope: err = %v", err)
	}
}

func TestApplyToEnvelopeNilSafe(t *testing.T) {
	e := NewEngine(DefaultTable())
	if err := e.ApplyToEnvelope(nil); err != nil {
		t.Errorf("nil envelope: %v", err)
	}
}

func TestMergeOverridesLayersRates(t *testing.T) {
	base := DefaultTable()
	override := Table{
		Rates: map[Key]Rate{
			{eventschema.ProviderOpenAI, "gpt-4o-mini*"}: {InputPerMillion: 0.05},
		},
	}
	merged := base.MergeOverrides(override)
	r, err := merged.Lookup(eventschema.ProviderOpenAI, "gpt-4o-mini")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if r.InputPerMillion != 0.05 {
		t.Errorf("override input lost: %f", r.InputPerMillion)
	}
	// Output rate should be inherited from base because override left it 0.
	if r.OutputPerMillion != 0.60 {
		t.Errorf("inherited output rate lost: %f", r.OutputPerMillion)
	}
}

func TestMergeOverridesAddsNewModel(t *testing.T) {
	base := DefaultTable()
	override := Table{
		Rates: map[Key]Rate{
			{eventschema.ProviderOpenAI, "custom-model-a"}: {
				InputPerMillion: 9, OutputPerMillion: 9,
			},
		},
	}
	merged := base.MergeOverrides(override)
	r, err := merged.Lookup(eventschema.ProviderOpenAI, "custom-model-a")
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if r.InputPerMillion != 9 || r.OutputPerMillion != 9 {
		t.Errorf("new entry lost: %+v", r)
	}
}

func TestCurrencyOverride(t *testing.T) {
	tab := DefaultTable().MergeOverrides(Table{Currency: "EUR"})
	if NewEngine(tab).Currency() != "EUR" {
		t.Errorf("currency override lost: %s", tab.Currency)
	}
}

func TestEmptyEngineCurrencyDefault(t *testing.T) {
	e := NewEngine(Table{})
	if e.Currency() != "USD" {
		t.Errorf("default currency = %s, want USD", e.Currency())
	}
}

func TestComputeNilInput(t *testing.T) {
	e := NewEngine(DefaultTable())
	if _, err := e.Compute(nil); !errors.Is(err, ErrUnknownModel) {
		t.Errorf("nil prompt: err = %v", err)
	}
}

func TestPerMillionGuardsZero(t *testing.T) {
	if v := perMillion(0, 5); v != 0 {
		t.Errorf("zero tokens: %f", v)
	}
	if v := perMillion(1000, 0); v != 0 {
		t.Errorf("zero rate: %f", v)
	}
	if v := perMillion(-5, 5); v != 0 {
		t.Errorf("negative tokens: %f", v)
	}
}

func TestCachedExceedingInputClamps(t *testing.T) {
	e := NewEngine(DefaultTable())
	p := &eventschema.PromptEvent{
		Provider: eventschema.ProviderOpenAI, RequestModel: "gpt-4o-mini",
		InputTokens: 1000, CachedInputTokens: 9999, // bogus reporter
	}
	cost, err := e.Compute(p)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	// All input clamped to cached; expect 1000 * 0.075 / 1M.
	want := perMillion(1000, 0.075)
	if !approxEqual(cost, want) {
		t.Errorf("cost = %.9f, want %.9f", cost, want)
	}
}

func TestComputePlanIncludedReturnsZero(t *testing.T) {
	e := NewEngine(DefaultTable())
	p := &eventschema.PromptEvent{
		Provider:     eventschema.ProviderAnthropic,
		RequestModel: "claude-opus-4-7", // would otherwise be expensive
		InputTokens:  1_000_000,
		OutputTokens: 500_000,
		CostSource:   eventschema.CostSourcePlanIncluded,
	}
	cost, err := e.Compute(p)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	if cost != 0 {
		t.Errorf("plan-included cost = %.6f, want 0 (flat-rate subscription)", cost)
	}
}

func TestComputeTrialReturnsZero(t *testing.T) {
	e := NewEngine(DefaultTable())
	p := &eventschema.PromptEvent{
		Provider:     eventschema.ProviderOpenAI,
		RequestModel: "gpt-4o",
		InputTokens:  10_000,
		OutputTokens: 5_000,
		CostSource:   eventschema.CostSourceTrial,
	}
	cost, err := e.Compute(p)
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	if cost != 0 {
		t.Errorf("trial cost = %.6f, want 0 (vendor credit)", cost)
	}
}

func TestComputeMeteredStillBills(t *testing.T) {
	// Explicit metered tag must produce the same answer as default
	// (empty) tag — backward compat guard.
	e := NewEngine(DefaultTable())
	base := &eventschema.PromptEvent{
		Provider:     eventschema.ProviderOpenAI,
		RequestModel: "gpt-4o-mini",
		InputTokens:  500_000,
		OutputTokens: 100_000,
	}
	tagged := *base
	tagged.CostSource = eventschema.CostSourceMetered

	baseCost, err := e.Compute(base)
	if err != nil {
		t.Fatalf("compute base: %v", err)
	}
	taggedCost, err := e.Compute(&tagged)
	if err != nil {
		t.Fatalf("compute tagged: %v", err)
	}
	if baseCost != taggedCost {
		t.Errorf("metered tag changed cost: base=%.6f tagged=%.6f", baseCost, taggedCost)
	}
	if baseCost == 0 {
		t.Errorf("expected non-zero metered cost, got %.6f", baseCost)
	}
}

func TestCheapestPicksLowestBlendedRate(t *testing.T) {
	tab := DefaultTable()
	for _, c := range []struct {
		provider  eventschema.Provider
		wantModel string
	}{
		{eventschema.ProviderOpenAI, "gpt-6-luna"},
		// claude-3-5-haiku is intentionally cheaper than 4-5 haiku in
		// the seeded table; the test exists to prove Cheapest picks
		// on price, not on version recency.
		{eventschema.ProviderAnthropic, "claude-3-5-haiku*"},
		{eventschema.ProviderGemini, "gemini-1.5-flash*"},
	} {
		got, rate, err := tab.Cheapest(c.provider)
		if err != nil {
			t.Errorf("Cheapest(%s) err: %v", c.provider, err)
			continue
		}
		if got != c.wantModel {
			t.Errorf("Cheapest(%s) = %q, want %q", c.provider, got, c.wantModel)
		}
		if rate.InputPerMillion <= 0 {
			t.Errorf("Cheapest(%s) returned zero input rate", c.provider)
		}
	}
}

func TestCheapestErrorsForUnknownProvider(t *testing.T) {
	tab := DefaultTable()
	_, _, err := tab.Cheapest(eventschema.Provider("nonexistent"))
	if err == nil {
		t.Fatal("expected error for unknown provider")
	}
}

func TestDefaultTableHasExpectedProviders(t *testing.T) {
	tab := DefaultTable()
	for _, p := range []eventschema.Provider{
		eventschema.ProviderOpenAI, eventschema.ProviderAnthropic, eventschema.ProviderGemini,
	} {
		found := false
		for k := range tab.Rates {
			if k.Provider == p {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no rates for provider %s", p)
		}
	}
}
