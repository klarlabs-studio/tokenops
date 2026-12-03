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

// MergedPRScopes reads the full merge IDs attached to a human CLI assessment.
func MergedPRScopes(e *eventschema.Envelope) []string {
	if e == nil {
		return nil
	}
	outcome, ok := e.Payload.(*eventschema.OutcomeEvent)
	if !ok || outcome.Assessment != eventschema.OutcomeHuman {
		return nil
	}
	var scopes []string
	for _, ref := range outcome.Evidence {
		if ref.Kind == MergedPREvidenceKind && ref.Source == string(ViaCLI) {
			if parsed, err := MergedPRReference(ref.Scope, ref.ObservedAt); err == nil {
				scopes = append(scopes, parsed.Scope)
			}
		}
	}
	return scopes
}
