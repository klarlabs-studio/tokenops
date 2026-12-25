package mcp

import (
	"context"
	"os"
	"time"

	coachcap "go.klarlabs.de/tokenops/internal/capability/coach"
	"go.klarlabs.de/tokenops/internal/capability/findings"
	"go.klarlabs.de/tokenops/internal/capability/friction"
	"go.klarlabs.de/tokenops/internal/capability/headroom"
	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/infra/followthrough"
)

type findingsInput struct{}

// RegisterFindingsTool registers the findings: what the coach and the
// session analysis observed, ranked, with what to do — the answer GET
// /api/findings gives, around the same glance. tokenops_glance serves it
// as its findings view.
func RegisterFindingsTool(s *Server, d PlanDeps) error {
	s.Tool("tokenops_findings").
		Description("What the coach and the session analysis observed, ranked, with what to do.").
		OutputSchema(findings.Report{}).
		Handler(func(ctx context.Context, _ findingsInput) (findings.Report, error) {
			return findingsData(ctx, d)
		})
	return s.Err()
}

// findingsData is the daemon's findings, or this process's own when it does
// not answer, as an agent may read them.
func findingsData(ctx context.Context, d PlanDeps) (findings.Report, error) {
	var fromDaemon findings.Report
	if d.fromDaemon(ctx, "/api/findings", &fromDaemon) {
		return forAgent(ctx, fromDaemon), nil
	}
	now := time.Now().UTC()
	deps := d.headroomDeps()
	g, err := headroom.ComputeGlance(ctx, deps, now)
	if err != nil {
		return findings.Report{}, err
	}
	return forAgent(ctx, findings.Compute(friction.With(findings.Gather(&g, coachReport(now), deps.Config, findings.DefaultDir()), findings.DefaultDir()))), nil
}

// forAgent leaves out of r the repositories that are not the caller's own:
// what this server answers goes to the agent's model provider. The client
// starts the server in the folder it works in.
func forAgent(ctx context.Context, r findings.Report) findings.Report {
	dir, err := os.Getwd()
	if err != nil {
		dir = ""
	}
	return friction.ForAgent(ctx, r, dir)
}

// coachReport is the coach's current report, nil when its config cannot be
// read; the findings then leave the coach's own out.
func coachReport(now time.Time) *coachcap.Report {
	path, err := config.DefaultPath()
	if err != nil {
		return nil
	}
	cfg, err := config.ReadMutable(path)
	if err != nil {
		return nil
	}
	var ledger coachcap.Ledger
	if l, err := followthrough.Default(); err == nil {
		ledger = l
	}
	r := coachcap.Status(cfg, ledger, contextLevers(), now)
	return &r
}
