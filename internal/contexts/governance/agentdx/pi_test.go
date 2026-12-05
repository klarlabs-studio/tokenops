package agentdx

import "testing"

func TestPiResponseStatusUsesTerminalAdapterEvidence(t *testing.T) {
	for _, test := range []struct {
		stop, api, message string
		want               ResponseStatus
	}{
		{"error", "openai-responses", "429 status code (no body)", ResponseRateLimited},
		{"error", "openai-completions", "429: private detail", ResponseRateLimited},
		{"error", "anthropic-messages", "429 private detail", ResponseRateLimited},
		{"error", "openai-codex-responses", "You have hit your ChatGPT usage limit (pro plan). Try again in ~2 min.", ResponseRateLimited},
		{"error", "openai-responses", "503 upstream mentioned 429", ResponseAPIError},
		{"error", "unknown", "429: private detail", ResponseAPIError},
		{"aborted", "anthropic-messages", "429 private detail", ResponseUnobserved},
		{"toolUse", "openai-responses", "", ResponseReceived},
	} {
		if got := piResponseStatus(test.stop, test.api, test.message); got != test.want {
			t.Errorf("%s %s %q: got %v, want %v", test.api, test.stop, test.message, got, test.want)
		}
	}
}
