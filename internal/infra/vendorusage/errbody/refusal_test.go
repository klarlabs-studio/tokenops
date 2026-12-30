package errbody

import (
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
)

// Only an answer that turns the credential away is a refusal: a proxy asking
// for its own sign-in is not, and a 403 is also how a rate limit or an access
// policy is answered.
func TestErrorMarksOnlyAVendorRefusal(t *testing.T) {
	for status, want := range map[int]freshness.Failure{
		401: freshness.FailureRefused, 403: freshness.FailureError,
		407: freshness.FailureError, 500: freshness.FailureError,
	} {
		if got := freshness.FailureOf(Error(status, nil)); got != want {
			t.Errorf("status %d: FailureOf = %q, want %q", status, got, want)
		}
	}
}
