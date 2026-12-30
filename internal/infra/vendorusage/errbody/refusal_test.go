package errbody

import (
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
)

// Only the vendor turning the credential away is a refusal: a proxy asking
// for its own sign-in is not.
func TestErrorMarksOnlyAVendorRefusal(t *testing.T) {
	for status, want := range map[int]freshness.Failure{
		401: freshness.FailureRefused, 403: freshness.FailureRefused,
		407: freshness.FailureError, 500: freshness.FailureError,
	} {
		if got := freshness.FailureOf(Error(status, nil)); got != want {
			t.Errorf("status %d: FailureOf = %q, want %q", status, got, want)
		}
	}
}
