package versionskew

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeDaemon is a supervised daemon whose restarts land on a scripted
// version, or fail.
type fakeDaemon struct {
	running string
	// onRestart is the version each restart comes back on, in order; the
	// last one repeats.
	onRestart []string
	// restartErrs fail the restart of the same index; nil succeeds.
	restartErrs []error
	// notReady fails the readiness wait of the same index.
	notReady []bool
	restarts int
	pauses   []time.Duration
}

func (f *fakeDaemon) deps(g Guard, now time.Time) Deps {
	return Deps{
		Version: func(context.Context) (string, error) {
			if f.running == "" {
				return "", errors.New("connection refused")
			}
			return f.running, nil
		},
		Restart: func(context.Context) error {
			i := f.restarts
			f.restarts++
			if i < len(f.restartErrs) && f.restartErrs[i] != nil {
				return f.restartErrs[i]
			}
			if len(f.onRestart) > 0 {
				f.running = f.onRestart[min(i, len(f.onRestart)-1)]
			}
			return nil
		},
		WaitReady: func(context.Context) error {
			if i := f.restarts - 1; i < len(f.notReady) && f.notReady[i] {
				return errors.New("health check timed out")
			}
			return nil
		},
		Pause: func(_ context.Context, d time.Duration) error {
			f.pauses = append(f.pauses, d)
			return nil
		},
		Guard: g,
		Now:   func() time.Time { return now },
	}
}

var local = Request{Client: "0.129.0", Local: true, Supervised: true}

func TestReconcile(t *testing.T) {
	boom := errors.New("launchctl: exit status 113")
	tests := []struct {
		name         string
		req          Request
		daemon       fakeDaemon
		want         Outcome
		wantRestarts int
		wantAfter    string
		wantReason   string
	}{
		{
			name:   "equal versions are left alone",
			req:    local,
			daemon: fakeDaemon{running: "0.129.0"},
			want:   Unchanged, wantAfter: "0.129.0",
		},
		{
			name:   "a newer daemon is never replaced by an older client",
			req:    local,
			daemon: fakeDaemon{running: "0.130.0", onRestart: []string{"0.129.0"}},
			want:   Refused, wantReason: "older than the daemon",
		},
		{
			name:   "an older daemon is restarted and verified",
			req:    local,
			daemon: fakeDaemon{running: "0.128.2", onRestart: []string{"0.129.0"}},
			want:   Reconciled, wantRestarts: 1, wantAfter: "0.129.0",
		},
		{
			name:   "a failed restart is retried within the bound and then reported",
			req:    local,
			daemon: fakeDaemon{running: "0.128.2", restartErrs: []error{boom, boom, boom}},
			want:   Failed, wantRestarts: 2, wantReason: "gave up after 2 restart attempt(s)",
		},
		{
			name:   "a restart that fails once succeeds on the retry",
			req:    local,
			daemon: fakeDaemon{running: "0.128.2", restartErrs: []error{boom}, onRestart: []string{"", "0.129.0"}},
			want:   Reconciled, wantRestarts: 2, wantAfter: "0.129.0",
		},
		{
			name:   "a daemon that never gets ready fails after the bound",
			req:    local,
			daemon: fakeDaemon{running: "0.128.2", onRestart: []string{"0.129.0"}, notReady: []bool{true, true}},
			want:   Failed, wantRestarts: 2, wantReason: "not ready after restart",
		},
		{
			name:   "a unit that starts another binary is not restarted again",
			req:    local,
			daemon: fakeDaemon{running: "0.128.2", onRestart: []string{"0.128.2"}},
			want:   Failed, wantRestarts: 1, wantAfter: "0.128.2", wantReason: "starts another binary",
		},
		{
			name:   "a remote daemon is never restarted",
			req:    Request{Client: "0.129.0", Supervised: true},
			daemon: fakeDaemon{running: "0.128.2", onRestart: []string{"0.129.0"}},
			want:   Refused, wantReason: "not on this machine",
		},
		{
			name:   "an unsupervised daemon is not restarted",
			req:    Request{Client: "0.129.0", Local: true},
			daemon: fakeDaemon{running: "0.128.2", onRestart: []string{"0.129.0"}},
			want:   Refused, wantReason: "no launchd or systemd unit",
		},
		{
			name:   "an unknown version is not ordered",
			req:    Request{Client: "dev", Local: true, Supervised: true},
			daemon: fakeDaemon{running: "0.128.2", onRestart: []string{"0.129.0"}},
			want:   Refused, wantReason: "cannot order",
		},
		{
			name:   "an unreachable daemon is not restarted",
			req:    local,
			daemon: fakeDaemon{},
			want:   Refused, wantReason: "did not say which version",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := tt.daemon
			got := Reconcile(context.Background(), tt.req, DefaultPolicy, f.deps(nil, time.Now()))
			if got.Outcome != tt.want {
				t.Fatalf("outcome = %s, want %s (%+v)", got.Outcome, tt.want, got)
			}
			if f.restarts != tt.wantRestarts || got.Attempts != tt.wantRestarts {
				t.Errorf("restarts = %d (attempts %d), want %d", f.restarts, got.Attempts, tt.wantRestarts)
			}
			if tt.wantAfter != "" && got.After != tt.wantAfter {
				t.Errorf("after = %q, want %q", got.After, tt.wantAfter)
			}
			if !strings.Contains(got.Reason, tt.wantReason) {
				t.Errorf("reason = %q, want it to contain %q", got.Reason, tt.wantReason)
			}
			if (got.Outcome == Refused || got.Outcome == Failed) && got.NextAction == "" {
				t.Errorf("%s without a next action: %+v", got.Outcome, got)
			}
			if len(f.pauses) > max(f.restarts-1, 0) {
				t.Errorf("paused %d times for %d restarts", len(f.pauses), f.restarts)
			}
		})
	}
}

// The opt-in automatic run must not become a restart loop: one attempt per
// version pair within the cooldown, whether it worked or not, including a
// process that died mid-attempt.
func TestAutomaticReconcileRunsOncePerVersionPair(t *testing.T) {
	guard := FileGuard{Path: filepath.Join(t.TempDir(), "reconcile.json")}
	now := time.Date(2026, 12, 8, 8, 24, 0, 0, time.UTC)
	auto := local
	auto.Automatic = true

	failing := fakeDaemon{running: "0.128.2", onRestart: []string{"0.128.2"}}
	if got := Reconcile(context.Background(), auto, DefaultPolicy, failing.deps(guard, now)); got.Outcome != Failed {
		t.Fatalf("first automatic attempt = %+v, want failed", got)
	}

	again := fakeDaemon{running: "0.128.2", onRestart: []string{"0.129.0"}}
	got := Reconcile(context.Background(), auto, DefaultPolicy, again.deps(guard, now.Add(time.Minute)))
	if got.Outcome != Refused || again.restarts != 0 {
		t.Fatalf("second automatic attempt for the same pair = %+v after %d restarts, want refused untouched", got, again.restarts)
	}

	// The operator's own command is not held back by the guard.
	manual := Reconcile(context.Background(), local, DefaultPolicy, again.deps(guard, now.Add(time.Minute)))
	if manual.Outcome != Reconciled {
		t.Fatalf("manual reconcile = %+v, want reconciled", manual)
	}

	// After the cooldown, or for a new version pair, automatic runs again.
	later := fakeDaemon{running: "0.128.2", onRestart: []string{"0.129.0"}}
	if got := Reconcile(context.Background(), auto, DefaultPolicy, later.deps(guard, now.Add(25*time.Hour))); got.Outcome != Reconciled {
		t.Fatalf("automatic attempt after the cooldown = %+v", got)
	}
	next := fakeDaemon{running: "0.129.0", onRestart: []string{"0.130.0"}}
	auto.Client = "0.130.0"
	if got := Reconcile(context.Background(), auto, DefaultPolicy, next.deps(guard, now.Add(26*time.Hour))); got.Outcome != Reconciled {
		t.Fatalf("automatic attempt for a new pair = %+v", got)
	}
}

func TestAutomaticReconcileRecordsBeforeRestarting(t *testing.T) {
	guard := FileGuard{Path: filepath.Join(t.TempDir(), "reconcile.json")}
	now := time.Now()
	f := fakeDaemon{running: "0.128.2"}
	d := f.deps(guard, now)
	d.Restart = func(context.Context) error {
		last, ok, err := guard.Last()
		if err != nil || !ok || last.From != "0.128.2" || last.To != "0.129.0" {
			t.Fatalf("restart ran before the attempt was recorded: %+v %v %v", last, ok, err)
		}
		return errors.New("stop here")
	}
	auto := local
	auto.Automatic = true
	Reconcile(context.Background(), auto, Policy{MaxAttempts: 1}, d)
}

func TestAutomaticReconcileNeedsAGuard(t *testing.T) {
	f := fakeDaemon{running: "0.128.2", onRestart: []string{"0.129.0"}}
	auto := local
	auto.Automatic = true
	if got := Reconcile(context.Background(), auto, DefaultPolicy, f.deps(nil, time.Now())); got.Outcome != Refused || f.restarts != 0 {
		t.Fatalf("automatic reconcile without a guard = %+v after %d restarts", got, f.restarts)
	}
}

func TestReconcileStopsWhenContextEnds(t *testing.T) {
	f := fakeDaemon{running: "0.128.2", restartErrs: []error{errors.New("boom")}}
	d := f.deps(nil, time.Now())
	d.Pause = func(context.Context, time.Duration) error { return context.Canceled }
	got := Reconcile(context.Background(), local, Policy{MaxAttempts: 5}, d)
	if got.Outcome != Failed || f.restarts != 1 {
		t.Fatalf("cancelled reconcile = %+v after %d restarts, want failed after 1", got, f.restarts)
	}
}

func TestAssessAndAdvice(t *testing.T) {
	tests := []struct {
		client, daemon string
		want           Relation
		updating       bool
		wantWarning    string
		wantNext       string
	}{
		{"0.129.0", "0.129.0", Match, false, "", ""},
		{"0.129.0", "0.128.2", DaemonOlder, false, "older than this tokenops", ReconcileCommand},
		{"0.129.0", "0.128.2", DaemonOlder, true, "restarts itself", ReconcileCommand},
		{"0.128.2", "0.129.0", DaemonNewer, false, "left as it is", "upgrade this tokenops"},
		{"dev", "0.129.0", Unknown, false, "", ""},
		{"0.129.0", "", Unknown, false, "", ""},
	}
	for _, tt := range tests {
		s := Assess(tt.client, tt.daemon)
		if s.Relation != tt.want {
			t.Errorf("Assess(%q, %q) = %s, want %s", tt.client, tt.daemon, s.Relation, tt.want)
		}
		if w := s.Warning(tt.updating); (tt.wantWarning == "") != (w == "") || !strings.Contains(w, tt.wantWarning) {
			t.Errorf("Warning(%q, %q) = %q, want %q", tt.client, tt.daemon, w, tt.wantWarning)
		}
		if n := s.NextAction(true); (tt.wantNext == "") != (n == "") || !strings.Contains(n, tt.wantNext) {
			t.Errorf("NextAction(%q, %q) = %q, want %q", tt.client, tt.daemon, n, tt.wantNext)
		}
	}
}

func TestFileGuardRoundTrip(t *testing.T) {
	g := FileGuard{Path: filepath.Join(t.TempDir(), "nested", "reconcile.json")}
	if _, ok, err := g.Last(); ok || err != nil {
		t.Fatalf("empty guard = %v, %v", ok, err)
	}
	want := Attempt{From: "0.128.2", To: "0.129.0", At: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC), Outcome: Reconciled}
	if err := g.Record(want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := g.Last()
	if err != nil || !ok || got != want {
		t.Fatalf("Last = %+v, %v, %v; want %+v", got, ok, err, want)
	}
}

// A binary that goes before the first restart is a refusal: nothing ran.
func TestABinaryGoneBeforeTheFirstRestartIsRefused(t *testing.T) {
	asked := 0
	res := Reconcile(context.Background(), Request{Client: "0.129.0", Local: true, Supervised: true},
		Policy{MaxAttempts: 2}, Deps{
			Version: func(context.Context) (string, error) { return "0.128.2", nil },
			MissingBinary: func() string {
				asked++
				if asked == 1 {
					return ""
				}
				return "/gone/tokenops"
			},
			Restart: func(context.Context) error { t.Error("restarted"); return nil },
		})
	if res.Outcome != Refused || res.Attempts != 0 {
		t.Errorf("result = %+v", res)
	}
}

type memoryGuard struct{ last Attempt }

func (g *memoryGuard) Last() (Attempt, bool, error) { return g.last, g.last.From != "", nil }
func (g *memoryGuard) Record(a Attempt) error       { g.last = a; return nil }

// An automatic run that restarted nothing does not use up the pair's try.
func TestARefusalWithoutARestartKeepsTheAutomaticTry(t *testing.T) {
	guard, asked := &memoryGuard{}, 0
	Reconcile(context.Background(), Request{Client: "0.129.0", Local: true, Supervised: true, Automatic: true},
		Policy{MaxAttempts: 2, Cooldown: time.Hour}, Deps{
			Version: func(context.Context) (string, error) { return "0.128.2", nil },
			MissingBinary: func() string {
				asked++
				if asked == 1 {
					return ""
				}
				return "/gone/tokenops"
			},
			Restart: func(context.Context) error { t.Error("restarted"); return nil },
			Guard:   guard,
			Now:     time.Now,
		})
	if reason := blocked(Deps{Guard: guard, Now: time.Now}, "0.128.2", "0.129.0", time.Hour); reason != "" {
		t.Errorf("blocked: %s", reason)
	}
}

// Another run's record of a restart it made is not cleared.
func TestARunThatRestartedNothingLeavesAnothersRecord(t *testing.T) {
	guard, asked := &memoryGuard{}, 0
	other := Attempt{From: "0.128.2", To: "0.129.0", At: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), Outcome: Reconciled}
	Reconcile(context.Background(), Request{Client: "0.129.0", Local: true, Supervised: true, Automatic: true},
		Policy{MaxAttempts: 2, Cooldown: time.Hour}, Deps{
			Version: func(context.Context) (string, error) { return "0.128.2", nil },
			MissingBinary: func() string {
				asked++
				if asked == 1 {
					return ""
				}
				guard.last = other // written by a run beside this one
				return "/gone/tokenops"
			},
			Restart: func(context.Context) error { t.Error("restarted"); return nil },
			Guard:   guard,
			Now:     time.Now,
		})
	if guard.last != other {
		t.Errorf("record = %+v, want the other run's", guard.last)
	}
}

// The real guard keeps its record in a file, where a time read back is the
// same instant and not the same value.
func TestARunThatRestartedNothingClearsItsRecordOnDisk(t *testing.T) {
	guard, asked := FileGuard{Path: filepath.Join(t.TempDir(), "reconcile.json")}, 0
	Reconcile(context.Background(), Request{Client: "0.129.0", Local: true, Supervised: true, Automatic: true},
		Policy{MaxAttempts: 2, Cooldown: time.Hour}, Deps{
			Version: func(context.Context) (string, error) { return "0.128.2", nil },
			MissingBinary: func() string {
				asked++
				if asked == 1 {
					return ""
				}
				return "/gone/tokenops"
			},
			Restart: func(context.Context) error { t.Error("restarted"); return nil },
			Guard:   guard,
			Now:     time.Now,
		})
	if reason := blocked(Deps{Guard: guard, Now: time.Now}, "0.128.2", "0.129.0", time.Hour); reason != "" {
		t.Errorf("blocked: %s", reason)
	}
}
