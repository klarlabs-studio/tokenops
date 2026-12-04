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

func explicitPRLinks(events []*eventschema.Envelope) map[string][]outcomes.MergedPRAttribution {
	links := make(map[string][]outcomes.MergedPRAttribution)
	for _, e := range events {
		for _, link := range outcomes.MergedPRAttributions(e) {
			if link.WorkID != "" {
				links[link.WorkID] = append(links[link.WorkID], link)
			}
		}
	}
	return links
}

func prLinkFor(links map[string][]outcomes.MergedPRAttribution, t analytics.SessionTurn) (prLink, bool) {
	for _, id := range []string{t.ExecutionID, t.WorkflowID, t.SessionID} {
		var link prLink
		for _, candidate := range links[id] {
			if candidate.Includes(t.At) {
				link.conflict = link.conflict || (link.sha != "" && link.sha != candidate.SHA)
				link.sha = candidate.SHA
			}
		}
		if link.sha != "" {
			return link, true
		}
	}
	return prLink{}, false
}
