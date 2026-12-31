package cli

import (
	"bytes"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/capability/spending"
)

// The warning names the reason, and advises a pricing update only where
// one can help.
func TestSpendTextSaysWhyUsageHasNoPrice(t *testing.T) {
	length := spending.UnpricedModel{Provider: "anthropic", Model: "claude-haiku-5-5", Requests: 1, Reason: spending.ReasonPromptLengthUnknown}
	noRate := spending.UnpricedModel{Provider: "openai", Model: "no-such", Requests: 2}
	for name, tc := range map[string]struct {
		unpriced    []spending.UnpricedModel
		rate, sizes bool
	}{
		"lengths": {[]spending.UnpricedModel{length}, false, true},
		"no rate": {[]spending.UnpricedModel{noRate}, true, false},
		"both":    {[]spending.UnpricedModel{length, noRate}, true, true},
	} {
		var out bytes.Buffer
		v := spendView{Summary: spending.Totals{Unpriced: tc.unpriced}}
		if err := writeSpendText(&out, v); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		if strings.Contains(text, "no API rate") != tc.rate || strings.Contains(text, "long prompt") != tc.sizes ||
			strings.Contains(text, "update pricing") != tc.rate {
			t.Errorf("%s:\n%s", name, text)
		}
	}
}
