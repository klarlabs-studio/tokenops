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
		for _, sha := range outcomes.MergedPRScopes(e) {
			id := e.Association.Execution
			prev := links[id]
			links[id] = prLink{sha: sha, conflict: prev.conflict || (prev.sha != "" && prev.sha != sha)}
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
