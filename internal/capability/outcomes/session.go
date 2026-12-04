package outcomes

import (
	"errors"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

const sessionWindowEvidenceKind = "transcript_session_window"
const sessionWindowSource = "local_transcript"

// WorkWindow bounds attribution to turns under one work ID. Start is
// inclusive and End is exclusive.
type WorkWindow struct {
	WorkID string
	Start  time.Time
	End    time.Time
}

// Includes reports whether a turn belongs to the window.
func (w WorkWindow) Includes(at time.Time) bool {
	return !at.Before(w.Start) && at.Before(w.End)
}

// SessionWindowReference links assessed work to its observed transcript
// interval. It contains only the session identity and interval.
func SessionWindowReference(w WorkWindow, at time.Time) (eventschema.EvidenceRef, error) {
	if strings.TrimSpace(w.WorkID) == "" || w.Start.IsZero() || !w.End.After(w.Start) || w.End.After(at) {
		return eventschema.EvidenceRef{}, errors.New("expected a session ID and an observed work window with start before end")
	}
	return eventschema.EvidenceRef{
		Kind: sessionWindowEvidenceKind, Source: sessionWindowSource, ObservedAt: at.UTC(),
		Scope: strings.Join([]string{w.Start.UTC().Format(time.RFC3339Nano), w.End.UTC().Format(time.RFC3339Nano), w.WorkID}, "/"),
	}, nil
}

// SessionWindows reads bounded transcript links from operator-confirmed or
// independently verified outcomes.
func SessionWindows(e *eventschema.Envelope) []WorkWindow {
	if e == nil {
		return nil
	}
	outcome, ok := e.Payload.(*eventschema.OutcomeEvent)
	if !ok || (outcome.Assessment != eventschema.OutcomeHuman && outcome.Assessment != eventschema.OutcomeVerification) {
		return nil
	}
	var windows []WorkWindow
	for _, ref := range outcome.Evidence {
		if ref.Kind != sessionWindowEvidenceKind || ref.Source != sessionWindowSource {
			continue
		}
		parts := strings.SplitN(ref.Scope, "/", 3)
		if len(parts) != 3 {
			continue
		}
		start, startErr := time.Parse(time.RFC3339Nano, parts[0])
		end, endErr := time.Parse(time.RFC3339Nano, parts[1])
		w := WorkWindow{WorkID: parts[2], Start: start, End: end}
		if _, err := SessionWindowReference(w, ref.ObservedAt); startErr == nil && endErr == nil && err == nil {
			windows = append(windows, w)
		}
	}
	return windows
}
