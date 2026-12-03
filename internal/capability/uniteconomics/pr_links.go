package uniteconomics

import (
	"go.klarlabs.de/tokenops/internal/capability/outcomes"
	"go.klarlabs.de/tokenops/internal/contexts/observability/analytics"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

type prLink struct {
	sha      string
	conflict bool
}

func explicitPRLinks(events []*eventschema.Envelope) map[string]prLink {
	links := make(map[string]prLink)
	for _, e := range events {
		if e == nil || e.Association.Execution == "" {
			continue
		}
		outcome, ok := e.Payload.(*eventschema.OutcomeEvent)
		if !ok || outcome.Assessment != eventschema.OutcomeHuman {
			continue
		}
		for _, ref := range outcome.Evidence {
			if ref.Kind != outcomes.MergedPREvidenceKind || ref.Source != string(outcomes.ViaCLI) {
				continue
			}
			parsed, err := outcomes.MergedPRReference(ref.Scope, ref.ObservedAt)
			if err != nil {
				continue
			}
			id := e.Association.Execution
			prev := links[id]
			links[id] = prLink{sha: parsed.Scope, conflict: prev.conflict || (prev.sha != "" && prev.sha != parsed.Scope)}
		}
	}
	return links
}

func prLinkFor(links map[string]prLink, t analytics.SessionTurn) (prLink, bool) {
	for _, id := range []string{t.ExecutionID, t.WorkflowID, t.SessionID} {
		if link, ok := links[id]; ok {
			return link, true
		}
	}
	return prLink{}, false
}
