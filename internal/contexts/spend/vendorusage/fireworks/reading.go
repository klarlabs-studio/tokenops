// Package fireworks reads a Fireworks account's own figures: spend this
// month and the limit it is spent against (ADR 0009 §7). Nexus CLI (formerly
// FireConnect) points
// Claude Code, Codex and opencode at Fireworks, and the open models it
// routes to bill there, so Fireworks is a biller with limits of its own.
//
// Only Fireworks' documented REST API is used
// (https://docs.fireworks.ai/api-reference, /nexus/usage-limits):
//
//   - GET /verifyApiKey names the key's account (x-fireworks-account-id).
//   - GET /v1/accounts/{a}/users/{u}/usageLimits is a member's own spend
//     and effective cap, on company (Nexus) accounts.
//   - GET /v1/accounts/{a}/billing/summary and the monthly-spend-usd quota
//     are an account's month spend and limit, for an account of one's own.
//
// The package holds the reading, the poller and the mapping to envelopes;
// the HTTP client and the key discovery live in
// internal/infra/vendorusage/fireworks and reach the poller through the
// Reader port. The key is fetched for each call and never kept or logged.
package fireworks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/observability/freshness"
)

// Reader reads the best reading for this operator: their own cap on a
// company account, else the account's month. The HTTP client in
// internal/infra/vendorusage/fireworks satisfies it.
type Reader interface {
	Read(ctx context.Context, account, user string, now time.Time) (Reading, error)
}

// ErrNoKey reports that no Fireworks key is on the machine: Fireworks is
// not in use here, and the reader stays idle.
var ErrNoKey = errors.New("fireworks: no API key on this machine")

var (
	// ErrAuth reports a key Fireworks refused.
	ErrAuth = freshness.NewRefusal("fireworks: the API key was refused")
	// ErrNotFound reports a resource the account does not have.
	ErrNotFound = errors.New("fireworks: not found")
	// ErrNoUserMatch reports that no single member of the account has the
	// email looked up (none, or several).
	ErrNoUserMatch = errors.New("fireworks: no single user has that email")
)

// UserFinder finds the member an email belongs to. The HTTP client in
// internal/infra/vendorusage/fireworks satisfies it.
type UserFinder interface {
	// KeyStamp names the key in use without revealing it, so a found user
	// is looked up again when the key changes.
	KeyStamp(ctx context.Context) (string, error)
	// FindUser returns the account (resolved from the key when account is
	// empty) and the id of the one member with email, or ErrNoUserMatch.
	FindUser(ctx context.Context, account, email string) (resolvedAccount, user string, err error)
}

// StatusError is an answer from Fireworks other than 200. Err, when set,
// is the sentinel it also is (ErrAuth, ErrNotFound).
type StatusError struct {
	Status int
	Path   string
	Err    error
}

func (e *StatusError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%v (%d on %s)", e.Err, e.Status, e.Path)
	}
	return fmt.Sprintf("fireworks: GET %s: status %d", e.Path, e.Status)
}

// Unwrap is the sentinel, so errors.Is(err, ErrAuth) holds.
func (e *StatusError) Unwrap() error { return e.Err }

// StatusOf is the HTTP status err carries, 0 when it carries none.
func StatusOf(err error) int {
	var se *StatusError
	if errors.As(err, &se) {
		return se.Status
	}
	return 0
}

// Why a reading is the whole account's rather than the operator's own.
// Each is one line; the ones the operator can fix name the fix.
const (
	setUserHint = " — set it with `tokenops vendor-usage enable fireworks --user-id <id>`"
	// FallbackNoUser is no file naming the user and no sign-in email.
	FallbackNoUser = "your user wasn't found" + setUserHint
	// FallbackNoMatch is the sign-in email matching no single member.
	FallbackNoMatch = "no user on the account has your email" + setUserHint
	// FallbackNoCap is the member having no spend cap of their own.
	FallbackNoCap = "your user has no spend cap of their own"
)

// FallbackLookupFailed is the user lookup failing.
func FallbackLookupFailed(err error) string {
	return "the user lookup failed" + statusSuffix(err) + setUserHint
}

// FallbackUserReadFailed is the member's own limit failing to read.
func FallbackUserReadFailed(err error) string {
	return "your own limit wasn't read" + statusSuffix(err)
}

func statusSuffix(err error) string {
	if s := StatusOf(err); s != 0 {
		return fmt.Sprintf(" (status %d)", s)
	}
	return ""
}

// Scope says whose figures a Reading holds.
type Scope string

const (
	// ScopeUser is a member's own spend against their cap.
	ScopeUser Scope = "user"
	// ScopeAccount is the whole account's spend against its limit.
	ScopeAccount Scope = "account"
)

// Reading is the month's spend and limit, as Fireworks reports them.
type Reading struct {
	Scope     Scope
	AccountID string
	// UsedUSD is spend this billing period.
	UsedUSD float64
	// LimitUSD is the cap it is spent against, 0 when there is none.
	LimitUSD float64
	// LimitUnknown is the cap not having been read: LimitUSD is then 0
	// without saying there is none.
	LimitUnknown bool
	// LimitReached is Fireworks saying requests are blocked by the cap.
	LimitReached bool
	// BlockedUntil is when a member blocked by their cap may send again
	// (exceededUntil, enforcement BLOCK); zero when not blocked.
	BlockedUntil time.Time
	// Fallback says why an account-wide reading is not the operator's
	// own, one line; empty for the operator's own figures.
	Fallback string
}

// identityDirs are where Fireworks' CLI keeps its files, newest name
// first: Nexus CLI (0.10.0 on) uses ~/.nexus and leaves ~/.fireconnect as
// a link for upgraded installs; a fresh install has only ~/.nexus.
var identityDirs = []string{".nexus", ".fireconnect"}

// Identity is the account and user Nexus CLI (formerly FireConnect)
// signed in as, read from the ids-only files it keeps: minted-key.json
// names the user ("accounts/<a>/users/<u>"), config.json the SSO account.
// Either may be empty. config.json can also hold keys, so only
// ssoAccountId is decoded.
func Identity(home string) (account, user string) {
	for _, d := range identityDirs {
		a, u := identityIn(filepath.Join(home, d))
		if account == "" {
			account = a
		}
		if u != "" {
			return a, u
		}
	}
	return account, ""
}

func identityIn(dir string) (account, user string) {
	if b, err := os.ReadFile(filepath.Join(dir, "minted-key.json")); err == nil { //nolint:gosec // fixed Nexus CLI path
		var m struct {
			UserName string `json:"userName"`
		}
		if json.Unmarshal(b, &m) == nil {
			parts := strings.Split(m.UserName, "/")
			if len(parts) == 4 && parts[0] == "accounts" && parts[2] == "users" {
				return parts[1], parts[3]
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil { //nolint:gosec // fixed Nexus CLI path
		var c struct {
			SSOAccountID string `json:"ssoAccountId"`
		}
		if json.Unmarshal(b, &c) == nil {
			account = c.SSOAccountID
		}
	}
	return account, ""
}
