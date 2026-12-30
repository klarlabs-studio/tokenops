package claudeusagemeter

import (
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
)

// A bot check, or a 403 that names no session, shows nothing wrong with the
// sign-in.
func TestOnlyAnExpiredSessionIsARefusal(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want freshness.Failure
	}{
		{ErrUnauthorized, freshness.FailureRefused},
		{ErrBotCheck, freshness.FailureError},
		{ErrChallengeNoClearance, freshness.FailureError},
		{ErrClearanceRefused, freshness.FailureError},
		{ErrForbidden, freshness.FailureError},
	} {
		if got := freshness.FailureOf(tc.err); got != tc.want {
			t.Errorf("FailureOf(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}
