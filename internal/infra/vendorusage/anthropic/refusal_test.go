package anthropic

import (
	"testing"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
)

// Every 403 of the Spend Limits endpoint carries this error, a blocked
// request's too, so it names no refused credential.
func TestTheSpendLimitsScopeErrorIsNoRefusal(t *testing.T) {
	if got := freshness.FailureOf(ErrSpendLimitsScope); got != freshness.FailureError {
		t.Errorf("FailureOf = %q", got)
	}
}
