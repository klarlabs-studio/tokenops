package freshness

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"testing"
)

func TestFailureOf(t *testing.T) {
	sentinel := NewRefusal("key refused")
	tests := []struct {
		name string
		err  error
		want Failure
	}{
		{"none", nil, ""},
		{"a sentinel refusal, wrapped", fmt.Errorf("poll: %w", sentinel), FailureRefused},
		{"a marked error", Refusal(errors.New("status 401")), FailureRefused},
		{"a deadline", fmt.Errorf("no answer: %w", context.DeadlineExceeded), FailureTimeout},
		{"an HTTP client timeout", &url.Error{Op: "Get", URL: "https://example.invalid", Err: context.DeadlineExceeded}, FailureTimeout},
		{"a status nobody marked", errors.New("status 500"), FailureError},
	}
	for _, tt := range tests {
		if got := FailureOf(tt.err); got != tt.want {
			t.Errorf("%s: FailureOf = %q, want %q", tt.name, got, tt.want)
		}
	}
	if !errors.Is(fmt.Errorf("poll: %w", sentinel), sentinel) {
		t.Error("a refusal sentinel is no longer found by errors.Is")
	}
	if Refusal(nil) != nil {
		t.Error("Refusal(nil) is not nil")
	}
}
