package spend

import (
	"math"
	"testing"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// Claude Haiku 5.5 costs $0.10 / $0.50 per million tokens up to a prompt
// of 100,000 tokens and five times every rate above it (Anthropic's price
// list, read 2026-12-28). A prompt's length counts its cache reads and
// writes, and each request is priced on its own.
func TestHaiku55PricesByPromptLength(t *testing.T) {
	short := func(in int64) float64 {
		// 40,000 read, 10,000 written (half for an hour), 1,000 out.
		return (float64(in-50_000)*0.10 + 40_000*0.01 + 5_000*0.125 + 5_000*0.20 + 1_000*0.50) / 1e6
	}
	for _, model := range []string{"claude-haiku-5-5", "claude-haiku-5-5-20261001"} {
		for in, want := range map[int64]float64{100_000: short(100_000), 100_001: 5 * short(100_001)} {
			got, err := NewEngine(DefaultTable()).Compute(&eventschema.PromptEvent{
				Provider: eventschema.ProviderAnthropic, RequestModel: model,
				InputTokens: in, CachedInputTokens: 40_000, CacheWriteInputTokens: 10_000,
				CacheWrite1hInputTokens: 5_000, OutputTokens: 1_000,
			})
			if err != nil || math.Abs(got-want) > 1e-12 {
				t.Errorf("%s, %d tokens: %v, %v; want %v", model, in, got, err, want)
			}
		}
	}
}

// A fetched price list names one flat price under the exact model id. It
// must not replace the built-in row, which knows about long prompts.
func TestHaiku55KeepsItsLongPromptPriceOverAFetchedList(t *testing.T) {
	fetched := Table{Rates: map[Key]Rate{
		{eventschema.ProviderAnthropic, "claude-haiku-5-5"}: {InputPerMillion: 0.10, OutputPerMillion: 0.50},
	}}
	table := DefaultTable().MergeOverrides(fetched.Without(DefaultPinnedKeys()))
	got, err := NewEngine(table).Compute(&eventschema.PromptEvent{
		Provider: eventschema.ProviderAnthropic, RequestModel: "claude-haiku-5-5", InputTokens: 200_000,
	})
	if err != nil || math.Abs(got-0.10) > 1e-12 {
		t.Errorf("200,000 tokens: %v, %v; want 0.10", got, err)
	}
}

// A fetched list may name a dated id, which no built-in key equals. Its
// flat price is the short-prompt one, so long prompts still cost five times
// as much.
func TestDatedHaikuInAFetchedListKeepsTheLongPromptPrice(t *testing.T) {
	const dated = "claude-haiku-5-5-20261001"
	fetched := Table{Rates: map[Key]Rate{
		{eventschema.ProviderAnthropic, dated}: {InputPerMillion: 0.10, OutputPerMillion: 0.50},
	}}
	table := DefaultTable().MergeOverrides(fetched.Without(DefaultPinnedKeys()))
	got, err := NewEngine(table).Compute(&eventschema.PromptEvent{
		Provider: eventschema.ProviderAnthropic, RequestModel: dated, InputTokens: 200_000,
	})
	if err != nil || math.Abs(got-0.10) > 1e-12 {
		t.Errorf("200,000 tokens: %v, %v; want 0.10", got, err)
	}
}
