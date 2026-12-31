package spend

import (
	"testing"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// A fetched list adds rows under dated ids and, from a snapshot, as
// prefixes. Either keeps the long-prompt price of the row that priced the
// model until now.
func TestNewRowsKeepTheLongPromptPrice(t *testing.T) {
	for _, model := range []string{"claude-haiku-5-5-20261001", "claude-haiku-5-5-20261001*"} {
		key := Key{eventschema.ProviderAnthropic, model}
		merged := DefaultTable().MergeOverrides(Table{Rates: map[Key]Rate{
			key: {InputPerMillion: 0.10, OutputPerMillion: 0.50},
		}})
		if got := merged.Rates[key].LongPromptTimes; got != 5 {
			t.Errorf("%s: long-prompt multiplier = %v, want 5", model, got)
		}
	}
}
