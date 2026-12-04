package outcomes

import (
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// MergedPREvidenceKind tags an operator's explicit attribution to a merge commit.
const MergedPREvidenceKind = "merged_pr_commit"

const mergedPRWindowEvidenceKind = "merged_pr_commit_window"

// MergedPRAttribution identifies a merge and, optionally, a window of work in
// a larger execution, workflow or session.
type MergedPRAttribution struct {
	SHA    string
	WorkID string
	Start  time.Time
	End    time.Time
}

// Includes reports whether a turn belongs to the attribution's work window.
func (a MergedPRAttribution) Includes(at time.Time) bool {
	return a.Start.IsZero() || (!at.Before(a.Start) && at.Before(a.End))
}

// MergedPRReference creates a local reference to a full Git object ID. Unit
// economics confirms that the object is a PR in fetched default-branch history.
func MergedPRReference(sha string, at time.Time) (eventschema.EvidenceRef, error) {
	sha = strings.ToLower(strings.TrimSpace(sha))
	if len(sha) != 40 && len(sha) != 64 {
		return eventschema.EvidenceRef{}, errors.New("expected a full Git commit SHA")
	}
	if _, err := hex.DecodeString(sha); err != nil {
		return eventschema.EvidenceRef{}, errors.New("expected a hexadecimal Git commit SHA")
	}
	return eventschema.EvidenceRef{
		Kind: MergedPREvidenceKind, Source: string(ViaCLI), Scope: sha, ObservedAt: at.UTC(),
	}, nil
}

// MergedPRWindowReference attaches a bounded subset of a larger work ID to a
// separately recorded assessment. The start is inclusive and the end exclusive.
func MergedPRWindowReference(sha, workID string, start, end, at time.Time) (eventschema.EvidenceRef, error) {
	ref, err := MergedPRReference(sha, at)
	if err != nil {
		return eventschema.EvidenceRef{}, err
	}
	if strings.TrimSpace(workID) == "" || start.IsZero() || !end.After(start) || end.After(at) {
		return eventschema.EvidenceRef{}, errors.New("expected a work ID and a completed window with start before end")
	}
	ref.Kind = mergedPRWindowEvidenceKind
	ref.Scope = strings.Join([]string{ref.Scope, start.UTC().Format(time.RFC3339Nano), end.UTC().Format(time.RFC3339Nano), workID}, "/")
	return ref, nil
}

// MergedPRAttributions reads merge references attached to a human CLI assessment.
func MergedPRAttributions(e *eventschema.Envelope) []MergedPRAttribution {
	if e == nil {
		return nil
	}
	outcome, ok := e.Payload.(*eventschema.OutcomeEvent)
	if !ok || outcome.Assessment != eventschema.OutcomeHuman {
		return nil
	}
	var links []MergedPRAttribution
	for _, ref := range outcome.Evidence {
		if ref.Source != string(ViaCLI) {
			continue
		}
		switch ref.Kind {
		case MergedPREvidenceKind:
			if parsed, err := MergedPRReference(ref.Scope, ref.ObservedAt); err == nil {
				links = append(links, MergedPRAttribution{SHA: parsed.Scope, WorkID: e.Association.Execution})
			}
		case mergedPRWindowEvidenceKind:
			parts := strings.SplitN(ref.Scope, "/", 4)
			if len(parts) != 4 {
				continue
			}
			start, startErr := time.Parse(time.RFC3339Nano, parts[1])
			end, endErr := time.Parse(time.RFC3339Nano, parts[2])
			if startErr != nil || endErr != nil {
				continue
			}
			if parsed, err := MergedPRWindowReference(parts[0], parts[3], start, end, ref.ObservedAt); err == nil {
				sha, _, _ := strings.Cut(parsed.Scope, "/")
				links = append(links, MergedPRAttribution{SHA: sha, WorkID: parts[3], Start: start, End: end})
			}
		}
	}
	return links
}

// MergedPRScopes reads merges linked to the entire assessed execution.
func MergedPRScopes(e *eventschema.Envelope) []string {
	var scopes []string
	for _, link := range MergedPRAttributions(e) {
		if link.Start.IsZero() {
			scopes = append(scopes, link.SHA)
		}
	}
	return scopes
}
