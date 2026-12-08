package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"go.klarlabs.de/tokenops/internal/capability/connections"
	"go.klarlabs.de/tokenops/internal/capability/state"
	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/infra/daemonreach"
	"go.klarlabs.de/tokenops/internal/presentation"
	"go.klarlabs.de/tokenops/internal/version"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

// staleWarnings renders one operator-facing warning per stale vendor-
// usage source. Nil-safe: a nil StaleSources hook (no store wired) or an
// empty result yields no warnings, so status never panics or blocks on a
// missing store.
func staleWarnings(d ControlDeps) []string {
	if d.StaleSources == nil {
		return nil
	}
	return state.StaleWarnings(d.StaleSources())
}

// sourceWarnings words the sources that need attention, from the daemon's
// own assessment when a live daemon gives one, else from the event counts.
func sourceWarnings(d ControlDeps, r DaemonReport) state.Warnings {
	if d.SourceHealth != nil && r.Alive && r.URL != "" {
		if reports, err := d.SourceHealth(r.URL); err == nil && len(reports) > 0 {
			return state.SourceWarnings(reports)
		}
	}
	return state.Warnings{Stale: staleWarnings(d)}
}

// ControlDeps wires the in-process state the control tools surface. The
// daemon constructs this once at startup and passes it through alongside
// the analytics deps; CLI talks to the same data via the HTTP control
// endpoints (/healthz, /readyz, /version).
type ControlDeps struct {
	// ConfigJSON is the marshalled active configuration, used only when
	// no ConfigGetter is wired.
	ConfigJSON json.RawMessage
	// Config is the parsed configuration. When non-nil, statusInfo
	// derives blockers + next_actions from it so first-run callers can
	// see which subsystems gate populated data. ConfigGetter, when set,
	// takes precedence.
	Config *config.Config
	// ConfigGetter returns the live configuration at call time.
	//
	// serve outlives config writes: tokenops_configure (setting=plan) and
	// tokenops_configure (setting=usage_meter) rewrite config.yaml under a running
	// server, and with only the startup snapshot tokenops_status (view=config) and the
	// status blockers kept reporting the pre-write state until the MCP
	// client restarted.
	ConfigGetter func() *config.Config
	// ReadyCheck reports daemon readiness. Returns true once the proxy
	// has finished its boot sequence.
	ReadyCheck func() bool
	// EventCounts, when set, returns per-kind domain-event counters.
	// observ.EventCounter.Counts satisfies this signature.
	EventCounts func() map[string]int64
	// AuditDrops, when set, returns the number of audit-subscriber
	// events shed under backpressure.
	AuditDrops func() int64
	// StaleSources, when set, returns the enabled vendor-usage sources
	// that have ingested no events recently. Nil-safe: nil means the
	// check is unavailable (e.g. no store wired) and status omits
	// warnings entirely. Surfaced as soft `warnings`, never blockers.
	StaleSources func() []config.StaleSource
	// SourceHealth, when set, asks the daemon at the given URL for each
	// reader's health. It outranks StaleSources: only the daemon knows
	// which pollers succeeded with nothing new and which are refused, and
	// a count of zero reads the same for both. Asked only of a daemon the
	// probe found alive; an error falls back to StaleSources.
	SourceHealth func(url string) ([]state.SourceReport, error)
	// Connections, when set, asks the daemon the probe found alive for
	// its connections: the tools in use whose plan is not read, with the
	// one thing to do. Only the daemon computes them.
	Connections func(url string) ([]connections.Connection, error)
	// DaemonProbe, when set, asks the ingestion daemon how it is doing:
	// whether it is reachable, and how much telemetry it has failed to
	// persist. Nil means the check is unavailable and status stays
	// silent — an unknown is not evidence of absence.
	//
	// One probe carries both because they are one /healthz response, and
	// because the two answers belong together: a daemon that is running
	// and losing rows looks healthy from every other angle.
	DaemonProbe func() DaemonReport
	// DaemonVersion, when set, returns the version the daemon at the given
	// URL reports, or "" when unknown. Only asked of a daemon the probe
	// found alive.
	DaemonVersion func(url string) string
	// DaemonVersionInfo, when set, returns the daemon's whole /version
	// answer, including an install waiting for it. Preferred over
	// DaemonVersion when both are set.
	DaemonVersionInfo func(url string) (DaemonVersionInfo, error)
	// DaemonDomainEvents, when set, reads the domain-event counters from
	// the daemon at the given URL. The counters live in the daemon's
	// process, so without this the MCP server has no counts to report.
	DaemonDomainEvents func(url string) (DaemonDomainEvents, error)
	// BinaryDrift, when set, reports whether the binary this MCP server
	// runs has been replaced by a newer install. Nil means unchecked.
	BinaryDrift func() BinaryDrift
}

// activeConfig prefers the live getter and falls back to the static
// snapshot for callers that wire no watcher.
func (d ControlDeps) activeConfig() *config.Config {
	if d.ConfigGetter != nil {
		return d.ConfigGetter()
	}
	return d.Config
}

type emptyInput struct{}

// versionResult is the typed payload for tokenops_status (view=version). Advertised as
// the tool's outputSchema so clients receive typed structuredContent.
type versionResult struct {
	Version       string `json:"version" jsonschema:"description=version of this MCP server process"`
	Commit        string `json:"commit"`
	Date          string `json:"date"`
	Display       string `json:"display"`
	SchemaVersion string `json:"schema_version"`
	// DaemonVersion is the ingestion daemon's version, when one answers.
	// The two are separate processes and upgrade separately.
	DaemonVersion   string   `json:"daemon_version,omitempty" jsonschema:"description=version of the ingestion daemon when one is reachable"`
	ServerOutOfDate bool     `json:"server_out_of_date,omitempty" jsonschema:"description=true when a newer tokenops has been installed since this MCP server started"`
	Warnings        []string `json:"warnings,omitempty"`
	NextActions     []string `json:"next_actions,omitempty"`
	// VersionSkew compares this server, the installed tokenops and the daemon.
	VersionSkew *versionSkew `json:"version_skew,omitempty" jsonschema:"description=this MCP server's, the installed tokenops' and the daemon's versions compared, with what to do about a mismatch"`
}

// statusResult is the typed payload for tokenops_status.
type statusResult struct {
	Status        string                     `json:"status"`
	Ready         bool                       `json:"ready"`
	State         string                     `json:"state"`
	Insight       presentation.StatusInsight `json:"insight"`
	Version       string                     `json:"version" jsonschema:"description=version of this MCP server process"`
	SchemaVersion string                     `json:"schema_version"`
	Blockers      []string                   `json:"blockers"`
	NextActions   []string                   `json:"next_actions"`
	Warnings      []string                   `json:"warnings,omitempty"`
	// Notes are worth knowing and reduce nothing the operator relies on,
	// such as a backup plan source gone quiet while another still reads
	// the plan. They never degrade state.
	Notes []string `json:"notes,omitempty" jsonschema:"description=conditions worth knowing that do not degrade state, e.g. a redundant plan source gone quiet while another still reads the plan"`
	// DaemonVersion and ServerOutOfDate mirror tokenops_status (view=version), so the one
	// call an agent makes first says whether it is talking to old code.
	DaemonVersion   string `json:"daemon_version,omitempty" jsonschema:"description=version of the ingestion daemon when one is reachable"`
	ServerOutOfDate bool   `json:"server_out_of_date,omitempty" jsonschema:"description=true when a newer tokenops has been installed since this MCP server started"`
	// VersionSkew compares this server, the installed tokenops and the
	// daemon as it answers now.
	VersionSkew *versionSkew `json:"version_skew,omitempty" jsonschema:"description=this MCP server's, the installed tokenops' and the daemon's versions compared, with what to do about a mismatch"`
	// DaemonReachability is whether this server reached the ingestion
	// daemon, kept apart from the warnings so a client can branch on it.
	DaemonReachability *daemonReachability `json:"daemon_reachability,omitempty" jsonschema:"description=whether this MCP server reached the ingestion daemon and, if not, why"`
	// NotConnected are the tools the operator uses, or has installed,
	// whose plan TokenOps does not read, each with the one command that
	// connects it. Tell the operator; never run the command yourself: it
	// needs their credential or their yes.
	NotConnected []connections.Connection `json:"not_connected,omitempty" jsonschema:"description=tools in use whose plan TokenOps does not read; each action is for the operator to run, never the agent"`
}

// domainEventsResult is the typed payload for tokenops_records (view=events).
//
// Counts and Total are omitted rather than zero when the counts cannot be
// read: the payload then carries error + hint and no numbers, so
// "unavailable" can never be mistaken for "nothing happened".
type domainEventsResult struct {
	Counts       map[string]int64 `json:"counts,omitempty"`
	Total        *int64           `json:"total,omitempty"`
	AuditDropped *int64           `json:"audit_dropped,omitempty"`
	// Spans says when each kind's counted events happened. The daemon
	// replays its persisted log at boot, so counts are lifetime totals:
	// read last_at before treating a count as current.
	Spans  map[string]EventSpan `json:"spans,omitempty"`
	Source string               `json:"source,omitempty" jsonschema:"description=where the counts came from: daemon or in_process"`
	Error  string               `json:"error,omitempty"`
	Hint   string               `json:"hint,omitempty"`
}

// RegisterControlTools adds version / status / config / domain_events
// tools that mirror the equivalent CLI commands and HTTP control
// endpoints.
func RegisterControlTools(s *Server, d ControlDeps) error {
	if s == nil {
		return errors.New("mcp: server must not be nil")
	}
	s.Tool("tokenops_version").
		Description("Return this MCP server's build metadata, the ingestion daemon's version when one is reachable, and whether a newer tokenops has been installed since this server started. The MCP server is a child of the client and keeps running old code after an upgrade until the client restarts it; server_out_of_date says so. Mirrors `tokenops version` and the daemon's /version endpoint.").
		OutputSchema(versionResult{}).
		Handler(func(_ context.Context, _ emptyInput) (versionResult, error) {
			return versionInfo(d), nil
		})

	s.Tool("tokenops_status").
		Description("Return readiness, this MCP server's version and the ingestion daemon's, config blockers, and warnings — including when this MCP server is out of date against the installed tokenops. Mirrors `tokenops status` (which queries /healthz, /readyz, /version over HTTP).").
		OutputSchema(statusResult{}).
		Handler(func(_ context.Context, _ emptyInput) (statusResult, error) {
			return statusInfo(d), nil
		})

	s.Tool("tokenops_config").
		Description("Return the active configuration (redacted), read at call time so changes written by other tools are reflected. Mirrors `tokenops config show`.").
		Handler(func(_ context.Context, _ emptyInput) (string, error) {
			return configInfo(d), nil
		})

	s.Tool("tokenops_domain_events").
		Description("Return per-kind domain-event counts (workflow.started, optimization.applied, rule_corpus.reloaded, budget.exceeded, ...) as counted by the ingestion daemon since it started, including events it replayed from its domain-event log at boot. Read from the daemon's /api/domain-events; when no daemon is reachable returns error=unavailable_in_mcp_server with a hint instead of counts. Mirrors `tokenops events`; safe to poll. Counts include events replayed from the daemon's persisted log, so they are lifetime totals: spans gives each kind's first_at and last_at; check last_at before treating a count as current.").
		OutputSchema(domainEventsResult{}).
		Handler(func(_ context.Context, _ emptyInput) (domainEventsResult, error) {
			return domainEventsInfo(d), nil
		})
	return nil
}

func versionInfo(d ControlDeps) versionResult {
	res := versionResult{
		Version:       version.Version,
		Commit:        version.Commit,
		Date:          version.Date,
		Display:       version.String(),
		SchemaVersion: eventschema.SchemaVersion,
	}
	var info DaemonVersionInfo
	if d.DaemonProbe != nil {
		info = daemonVersionInfo(d, d.DaemonProbe())
		res.DaemonVersion = info.Version
	}
	drift := binaryDrift(d)
	res.ServerOutOfDate = drift.OutOfDate
	res.VersionSkew = assessVersionSkew(version.Version, drift, info)
	res.Warnings = res.VersionSkew.Warnings
	res.NextActions = res.VersionSkew.NextActions
	return res
}

func statusInfo(d ControlDeps) statusResult {
	in := state.StatusInputs{Config: d.activeConfig()}
	if d.ReadyCheck != nil {
		in.Ready = d.ReadyCheck()
	}
	// One probe answers whether the daemon is there and whether it is
	// losing writes.
	var report DaemonReport
	probed := d.DaemonProbe != nil
	if probed {
		report = d.DaemonProbe()
	}
	in.Dropped = report.Dropped
	in.ApplySourceWarnings(sourceWarnings(d, report))
	// serve is the MCP server and does not ingest; a refused daemon means
	// nothing is writing to the store. Any other failure to reach it is
	// reported as this server's view, with its class.
	if w := daemonPresenceWarning(report, probed); w != "" {
		in.DaemonMissing = &state.Problem{Warning: w, NextAction: daemonPresenceNextAction(report)}
	}
	drift := binaryDrift(d)
	if drift.OutOfDate {
		in.Drift = &state.Problem{Warning: driftWarning(drift), NextAction: StaleServerNextAction}
	}
	info := daemonVersionInfo(d, report)
	skew := assessVersionSkew(version.Version, drift, info)
	in.DaemonSkew = skew.daemonSkewProblem()
	st := state.ComputeStatus(in)
	return statusResult{
		Status:        "ok",
		Ready:         st.Ready,
		State:         st.State,
		Insight:       st.Insight,
		Version:       version.String(),
		SchemaVersion: eventschema.SchemaVersion,
		Blockers:      st.Blockers,
		NextActions:   st.NextActions,
		Warnings:      st.Warnings,
		Notes:         st.Notes,

		DaemonVersion:      info.Version,
		ServerOutOfDate:    drift.OutOfDate,
		VersionSkew:        skew,
		DaemonReachability: reachabilityOf(report, probed),
		NotConnected:       notConnectedOf(d, report),
	}
}

// notConnectedOf asks a live daemon what is in use and not read. A daemon
// not reached, or too old to answer, says nothing here.
func notConnectedOf(d ControlDeps, r DaemonReport) []connections.Connection {
	if d.Connections == nil || !r.Alive || r.URL == "" {
		return nil
	}
	cs, err := d.Connections(r.URL)
	if err != nil {
		return nil
	}
	return connections.Detected(cs)
}

// daemonReachability is whether this MCP server reached the ingestion
// daemon and, when it did not, why. It describes this process's view: a
// failure other than "refused" leaves the daemon's own state unknown.
type daemonReachability struct {
	Reachable  bool              `json:"reachable"`
	Class      daemonreach.Class `json:"class" jsonschema:"description=reachable, http_status, permission_denied, refused, timeout, discovery or unknown; only refused is evidence the daemon is down"`
	Detail     string            `json:"detail,omitempty"`
	HTTPStatus int               `json:"http_status,omitempty"`
}

// reachabilityOf is nil when no probe was wired: nothing was observed.
func reachabilityOf(r DaemonReport, probed bool) *daemonReachability {
	if !probed {
		return nil
	}
	if r.Alive {
		return &daemonReachability{Reachable: true, Class: daemonreach.Reachable}
	}
	return &daemonReachability{Class: reportClass(r), Detail: r.Detail, HTTPStatus: r.HTTPStatus}
}

// configInfo marshals the live config through Snapshot, which redacts every
// secret (session key, admin key, cookies, tokens). The raw Config must never
// reach this output.
func configInfo(d ControlDeps) string {
	if d.ConfigGetter != nil {
		if cfg := d.ConfigGetter(); cfg != nil {
			if data, err := cfg.Snapshot(); err == nil {
				return string(data)
			}
		}
		return jsonString(map[string]any{"error": "config snapshot not available"})
	}
	if len(d.ConfigJSON) == 0 {
		return jsonString(map[string]any{"error": "config snapshot not available"})
	}
	return string(d.ConfigJSON)
}

// domainEventsUnavailable is the error code for counts this process cannot
// see. Domain events are published and counted inside the ingestion daemon;
// `tokenops serve` is a different process with no bus of its own.
const domainEventsUnavailable = "unavailable_in_mcp_server"

// domainEventsInfo reports domain-event counts from wherever they are
// actually counted: in-process when this process runs the bus, otherwise the
// daemon over HTTP.
//
// serve used to answer {"counts":{},"total":0} because it never had the
// counters wired — an empty map rendered as "nothing happened" for a fact
// it could not see. When no source is reachable it now says so.
func domainEventsInfo(d ControlDeps) domainEventsResult {
	if d.EventCounts != nil {
		counts := d.EventCounts()
		var total int64
		for _, v := range counts {
			total += v
		}
		res := domainEventsResult{Counts: counts, Total: &total, Source: "in_process"}
		if d.AuditDrops != nil {
			dropped := d.AuditDrops()
			res.AuditDropped = &dropped
		}
		return res
	}
	if d.DaemonProbe == nil || d.DaemonDomainEvents == nil {
		return domainEventsResult{
			Error: domainEventsUnavailable,
			Hint:  "domain events are counted inside the ingestion daemon ('tokenops start'), not this MCP server; run 'tokenops events' to read them",
		}
	}
	report := d.DaemonProbe()
	if !report.Alive {
		if class := reportClass(report); class != daemonreach.Refused {
			return domainEventsResult{
				Error: domainEventsUnavailable,
				Hint: "domain events are counted inside the ingestion daemon, which this MCP server could not reach (" + string(class) + "): " +
					class.Remedy(config.DaemonRunRemedy) + " ('tokenops events' can tally the persisted domain-event log meanwhile)",
			}
		}
		return domainEventsResult{
			Error: domainEventsUnavailable,
			Hint:  "domain events are counted inside the ingestion daemon and none is reachable; get it running — " + config.DaemonRunRemedy + " ('tokenops events' can tally the persisted domain-event log meanwhile)",
		}
	}
	ev, err := d.DaemonDomainEvents(report.URL)
	if err != nil {
		return domainEventsResult{
			Error: domainEventsUnavailable,
			Hint:  fmt.Sprintf("the ingestion daemon at %s did not return its domain-event counts (%v); run 'tokenops events' to read them", report.URL, err),
		}
	}
	total := ev.Total
	return domainEventsResult{
		Counts:       ev.Counts,
		Total:        &total,
		AuditDropped: ev.AuditDropped,
		Spans:        ev.Spans,
		Source:       "daemon",
	}
}
