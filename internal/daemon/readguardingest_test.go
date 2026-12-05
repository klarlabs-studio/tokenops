package daemon

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"go.klarlabs.de/tokenops/internal/infra/readguard"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// recordingBus counts which publish path each envelope took.
type recordingBus struct {
	mu       sync.Mutex
	dropping int // Publish: silently discards on a full queue
	waiting  int // PublishWait: blocks for room
	events   []*eventschema.Envelope
}

func (b *recordingBus) Publish(*eventschema.Envelope) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dropping++
}

func (b *recordingBus) PublishWait(_ context.Context, env *eventschema.Envelope) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.waiting++
	b.events = append(b.events, env)
	return nil
}
func (b *recordingBus) PublishedCount() int64 { return 0 }
func (b *recordingBus) DroppedCount() int64   { return 0 }
func (b *recordingBus) Close(time.Duration) error {
	return nil
}

func seedLedger(t *testing.T, n int) string {
	t.Helper()
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for i := range n {
		line := fmt.Sprintf(
			`{"ts":"2026-09-18T10:%02d:00Z","mode":"active","session":"s","path":"/a%d.go","action":"blocked","est_tokens":%d}`,
			i%60, i, 100+i)
		if _, err := fmt.Fprintln(f, line); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// Every vendor-usage poller publishes through PublishWait. This ingest did
// not, and it is the burst most likely to overflow: it replays the WHOLE
// ledger at boot and again every two minutes.
//
// On one machine that dropped 222 events in the 13 seconds after start —
// the entire read-guard history — which only became visible when the drop
// counter was finally surfaced. Re-scanning makes the loss recoverable, but
// a counter that is non-zero on every boot is one an operator learns to
// ignore, which is the failure the counter exists to prevent.
func TestReadGuardIngestWaitsRatherThanDrops(t *testing.T) {
	dir := seedLedger(t, 40)
	bus := &recordingBus{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // one scan, then return

	runReadGuardIngest(ctx, bus, slog.New(slog.DiscardHandler), time.Minute, dir)

	if bus.dropping != 0 {
		t.Errorf("%d envelopes took the dropping path; ingestion must not use Publish", bus.dropping)
	}
	if bus.waiting != 40 {
		t.Errorf("PublishWait calls = %d, want 40", bus.waiting)
	}
}

// A cancelled context must stop the scan rather than spin through the rest
// of the ledger against a bus that can no longer accept anything.
func TestReadGuardIngestStopsWhenCancelled(t *testing.T) {
	dir := seedLedger(t, 5)
	bus := &recordingBus{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runReadGuardIngest(ctx, bus, slog.New(slog.DiscardHandler), time.Minute, dir)
	if bus.dropping != 0 {
		t.Errorf("used the dropping path %d times", bus.dropping)
	}
}

// Each reclamation is published once per process. Re-publishing the whole
// ledger every tick was harmless to the store, which deduplicates, but the
// bus also feeds the OTLP exporter, so an operator's collector received
// every reclamation again every two minutes, forever.
func TestReadGuardIngestPublishesEachReclamationOnce(t *testing.T) {
	dir := seedLedger(t, 3)
	bus := &recordingBus{}
	ing := &readGuardIngester{bus: bus, dir: dir}
	ctx := context.Background()
	ing.scan(ctx)
	ing.scan(ctx)
	if bus.waiting != 3 {
		t.Fatalf("published %d after two scans of 3 reclamations, want 3", bus.waiting)
	}
	f, err := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fmt.Fprintf(f, `{"ts":%q,"session":"s","path":"/x/new.go","action":"blocked","est_tokens":42}`+"\n",
		time.Date(2026, 5, 18, 0, 0, 0, 0, time.UTC).Format(time.RFC3339Nano))
	_ = f.Close()
	ing.scan(ctx)
	if bus.waiting != 4 {
		t.Errorf("published %d after a new reclamation, want 4", bus.waiting)
	}
}

func TestReclamationEnvelopeAssociatesSessionActor(t *testing.T) {
	reclamation := readguard.Reclamation{At: time.Now(), SessionID: "s1", Tokens: 10}
	env := reclamationEnvelope(reclamation)
	if env.Association.Actor != "session:s1" || env.Attributes["session_id"] != "s1" {
		t.Errorf("reclamation actor = %q, session attribute = %q", env.Association.Actor, env.Attributes["session_id"])
	}
	reclamation.SessionID = ""
	if actor := reclamationEnvelope(reclamation).Association.Actor; actor != "" {
		t.Errorf("reclamation without a session has actor %q", actor)
	}
}

func TestReadGuardIngestRecordsUnestimatedBlockAsAppliedDecision(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "events.jsonl")
	ledger := `{"ts":"2026-11-17T17:56:00Z","mode":"active","session":"s","agent":"a","path":"/private/example.go","action":"blocked"}
{"ts":"2026-11-17T17:56:01Z","mode":"observe","session":"s","path":"/private/other.go","action":"would_block","est_tokens":42}
`
	if err := os.WriteFile(path, []byte(ledger), 0o600); err != nil {
		t.Fatal(err)
	}
	bus := &recordingBus{}
	ing := &readGuardIngester{bus: bus, dir: dir}
	ing.scan(context.Background())
	ing.scan(context.Background())
	if len(bus.events) != 1 {
		t.Fatalf("published %d events, want one applied block", len(bus.events))
	}
	env := bus.events[0]
	decision, ok := env.Payload.(*eventschema.DecisionEvent)
	if !ok || env.Type != eventschema.EventTypeDecision || decision.Stage != eventschema.DecisionStageApplied ||
		decision.Kind != string(eventschema.OptimizationTypeReadDedup) {
		t.Fatalf("block was not recorded as applied decision evidence: %+v", env)
	}
	if env.Association.Actor != "session:s" || decision.Actor.AgentID != "a" ||
		env.Correlation.Decision == "" || env.Correlation.Intervention == "" {
		t.Fatalf("block is missing session or decision attribution: %+v", env)
	}
	if len(env.Attributes) != 0 || len(decision.Evidence) != 1 || decision.Evidence[0].Caveat == "" {
		t.Fatalf("block leaked attributes or is missing an estimate caveat: %+v", env)
	}
	reclamations, err := readguard.Reclamations(dir)
	if err != nil || len(reclamations) != 0 {
		t.Fatalf("unestimated block entered the savings report: %v, %v", reclamations, err)
	}
}
