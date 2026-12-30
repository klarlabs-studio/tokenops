package freshness

import (
	"context"
	"errors"
)

// Failure is what kind of thing went wrong on a reader's last attempt,
// read from the error itself, so a surface names the remedy that fits.
type Failure string

const (
	// FailureRefused is the vendor or its client turning the sign-in or
	// key away. Only an error that says so is one (see NewRefusal).
	FailureRefused Failure = "refused"
	// FailureTimeout is an attempt that got no answer in time. It shows
	// nothing about the sign-in.
	FailureTimeout Failure = "timeout"
	// FailureError is every other failure.
	FailureError Failure = "error"
)

// refusal marks an error as a refused sign-in or key.
type refusal struct{ err error }

func (r refusal) Error() string { return r.err.Error() }
func (r refusal) Unwrap() error { return r.err }
func (r refusal) Refused() bool { return true }

// NewRefusal is a sentinel for a refused sign-in or key: errors.New that
// FailureOf reads as FailureRefused, wrapped or not.
func NewRefusal(text string) error { return refusal{errors.New(text)} }

// Refusal marks err as a refused sign-in or key; nil stays nil.
func Refusal(err error) error {
	if err == nil {
		return nil
	}
	return refusal{err}
}

// FailureOf is the kind of err; empty for nil.
func FailureOf(err error) Failure {
	if err == nil {
		return ""
	}
	var refused interface{ Refused() bool }
	if errors.As(err, &refused) && refused.Refused() {
		return FailureRefused
	}
	var timeout interface{ Timeout() bool }
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &timeout) && timeout.Timeout()) {
		return FailureTimeout
	}
	return FailureError
}
