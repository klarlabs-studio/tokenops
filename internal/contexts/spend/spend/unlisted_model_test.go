package spend

import (
	"errors"
	"testing"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// Rates read from platform.claude.com/docs/en/about-claude/pricing on
// 2026-12-28, in USD per million tokens.
func TestVerifiedCurrentClaudeRates(t *testing.T) {
	tests := map[string]Rate{
		"claude-fable-5-2":  {8, 40, 0.20, 10, 16, 0},
		"claude-mythos-5-2": {8, 40, 0.20, 10, 16, 0},
		"claude-fable-5-1":  {10, 50, 0.25, 12.5, 20, 0},
		"claude-mythos-5-1": {10, 50, 0.25, 12.5, 20, 0},
		"claude-opus-5-6":   {4, 20, 0.20, 5, 8, 0},
		"claude-sonnet-5-6": {2, 10, 0.10, 2.5, 4, 0},
		"claude-sonnet-5-5": {2, 10, 0.10, 2.5, 4, 0},
	}
	for model, want := range tests {
		for _, id := range []string{model, model + "[1m]", model + "-20261201"} {
			got, err := DefaultTable().Lookup(eventschema.ProviderAnthropic, id)
			if err != nil {
				t.Errorf("%s not priced: %v", id, err)
				continue
			}
			if got != want {
				t.Errorf("%s rate = %+v, want %+v", id, got, want)
			}
		}
	}
}

func TestOpus56CacheReadCostsTwentyCentsPerMillion(t *testing.T) {
	cost, err := NewEngine(DefaultTable()).Compute(&eventschema.PromptEvent{
		Provider: eventschema.ProviderAnthropic, RequestModel: "claude-opus-5-6",
		InputTokens: 1_000_000, CachedInputTokens: 1_000_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cost != 0.20 {
		t.Errorf("cost = %v, want 0.20", cost)
	}
}

// A newer version or another product is another model: a row must not
// lend it its price.
func TestUnlistedModelTakesNoOtherModelsPrice(t *testing.T) {
	for provider, models := range map[eventschema.Provider][]string{
		eventschema.ProviderAnthropic: {"claude-opus-5-7", "claude-sonnet-5-7", "claude-fable-5-3", "claude-opus-5-6-fast"},
		eventschema.ProviderOpenAI:    {"gpt-4o-audio-preview", "o1-mini"},
		"xai":                         {"grok-3-mini"},
		eventschema.ProviderGemini:    {"gemini-2.5-flash-image"},
	} {
		for _, model := range models {
			if r, err := DefaultTable().Lookup(provider, model); !errors.Is(err, ErrUnknownModel) {
				t.Errorf("%s/%s priced at %+v (err %v), want ErrUnknownModel", provider, model, r, err)
			}
		}
	}
}

// Dates, aliases and serving variants are the same model as their row.
func TestVariantOfAListedModelKeepsItsPrice(t *testing.T) {
	for provider, models := range map[eventschema.Provider][]string{
		eventschema.ProviderAnthropic: {
			"claude-opus-5[1m]", "claude-opus-4-8-20261001", "claude-3-5-sonnet-latest",
			"claude-3-5-sonnet-v2@20241022", "claude-haiku-4-5-20251001-v1:0",
		},
		eventschema.ProviderOpenAI: {"gpt-4o-2024-08-06", "gpt-3.5-turbo-0125", "gpt-4-turbo-preview"},
		"mistral":                  {"mistral-large-2411", "mistral-large-latest"},
		eventschema.ProviderGemini: {"gemini-1.5-pro-002", "gemini-2.5-pro-preview-06-05"},
		"cohere":                   {"command-r-plus-08-2024"},
		"groq":                     {"llama-3.3-70b-versatile", "llama-3.1-8b-instant"},
	} {
		for _, model := range models {
			if _, err := DefaultTable().Lookup(provider, model); err != nil {
				t.Errorf("%s/%s not priced: %v", provider, model, err)
			}
		}
	}
}
