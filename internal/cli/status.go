package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/capability/connections"
	"go.klarlabs.de/tokenops/internal/capability/state"
	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/daemon"
	"go.klarlabs.de/tokenops/internal/events"
	"go.klarlabs.de/tokenops/internal/infra/daemonreach"
	"go.klarlabs.de/tokenops/internal/infra/versionskew"
	"go.klarlabs.de/tokenops/internal/mcp"
	"go.klarlabs.de/tokenops/internal/presentation"
	"go.klarlabs.de/tokenops/internal/version"
)

// httpDoer is the small subset of *http.Client status uses; tests inject a
// fake to avoid binding a real socket.
type httpDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// statusClient is overridable in tests via SetStatusClient. Production uses
// a tight 2s timeout to keep `tokenops status` responsive.
var statusClient httpDoer = &http.Client{Timeout: 2 * time.Second}

// SetStatusClient injects an httpDoer for tests. It is exported but resides
// in the cli package; production callers do not need it.
func SetStatusClient(c httpDoer) { statusClient = c }

func newStatusCmd(rf *rootFlags) *cobra.Command {
	var (
		addr     string
		jsonOut  bool
		insecure bool
	)
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Whether TokenOps is working: the daemon, its readers, what to fix",
		Long:  "status queries the daemon's /healthz, /readyz, and /version endpoints.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			target := addr
			cfg, cfgErr := loadConfig(rf)
			if target == "" {
				if cfgErr != nil {
					return cfgErr
				}
				target = cfg.Listen
			}
			scheme := "http"
			if insecure {
				scheme = "https"
			}
			base := scheme + "://" + target

			res, err := fetchStatus(cmd.Context(), base)
			if err != nil {
				// Daemon unreachable from here. Fall back to the same
				// self-report the MCP tokenops_status tool emits — config +
				// blockers + next_actions — with why the probe failed, so
				// a sandboxed client is not told to restart a healthy
				// daemon. The offline path can't open the store, so it
				// omits warnings.
				return writeOfflineStatus(cmd.OutOrStdout(), base, cfg, cfgErr, jsonOut, classifyProbe(res),
					append(brewStuckWarnings(cmd.Context(), listProcesses), brokenHookWarnings()...), localMenubarNotes(cmd.Context(), addr))
			}
			res.Reachability = &reachability{Reachable: true, Class: daemonreach.Reachable}
			// Runtime ingestion staleness mirrors the MCP tokenops_status
			// warning. Best-effort: reads the local event store directly
			// (like `vendor-usage status`); any failure degrades to "no
			// warnings" rather than failing the status command.
			if cfgErr == nil {
				res.Warnings, res.Notes = statusStaleWarnings(cmd.Context(), rf, cfg, base, statusSourcesFetch)
			}
			res.NotConnected = notConnected(base, statusConnectionsFetch)
			// Dropped rows come from the daemon itself rather than the
			// store — the store is precisely where they failed to land,
			// so it cannot be asked how many are missing.
			if w := dropWarningFrom(res.Health); w != "" {
				res.Warnings = append(res.Warnings, w)
			}
			res.Warnings = append(res.Warnings, brewStuckWarnings(cmd.Context(), listProcesses)...)
			res.Warnings = append(res.Warnings, brokenHookWarnings()...)
			res.Notes = append(res.Notes, localMenubarNotes(cmd.Context(), addr)...)
			// Only the configured daemon is ever reconciled: --addr can
			// name a daemon this machine does not supervise.
			if addr == "" && cfgErr == nil && cfg.Daemon.AutoReconcile {
				res = autoReconcile(cmd.Context(), rf, base, res)
			}
			res.VersionSkew = versionSkewOf(res.Version, daemonSupervised())
			// The local unit says nothing about a daemon elsewhere.
			if addr == "" && isLocalDaemon(base) {
				nameReinstall(res.VersionSkew)
			}
			if res.VersionSkew != nil && res.VersionSkew.Warning != "" {
				res.Warnings = append(res.Warnings, res.VersionSkew.line())
			}
			res.Insight = presentation.ForStatus(statusState(res))
			if jsonOut {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(res)
			}
			if err := writeStatusText(cmd.OutOrStdout(), base, res); err != nil {
				return err
			}
			if res.Reconcile != nil {
				writeReconcileText(cmd.OutOrStdout(), *res.Reconcile)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&addr, "addr", "", "daemon host:port (defaults to config.listen)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON instead of text")
	cmd.Flags().BoolVar(&insecure, "https", false, "use https scheme (for TLS-enabled daemons)")
	return cmd
}

// daemonProbe is `tokenops status --json`: what each of the daemon's
// probe endpoints answered, graded. It is not the MCP tool's payload,
// which describes the MCP server's own process.
type daemonProbe struct {
	Health   endpointResult             `json:"health"`
	Ready    endpointResult             `json:"ready"`
	Version  endpointResult             `json:"version"`
	Insight  presentation.StatusInsight `json:"insight"`
	Warnings []string                   `json:"warnings,omitempty"`
	// Notes are worth knowing and reduce nothing the operator relies on,
	// such as a backup plan source gone quiet while another still reads
	// the plan. They do not make the status degraded.
	Notes []string `json:"notes,omitempty"`
	// Reachability is whether this client got an answer, kept apart from
	// what the answer said about the daemon.
	Reachability *reachability `json:"reachability,omitempty"`
	// NotConnected are the tools in use or installed whose plan TokenOps
	// does not read, each with the one thing to do (the daemon's
	// connections in state not_connected).
	NotConnected []connections.Connection `json:"not_connected,omitempty"`
	// VersionSkew compares this tokenops with the daemon's version, when
	// the daemon said which it runs.
	VersionSkew *statusVersionSkew `json:"version_skew,omitempty"`
	// Reconcile is what the opt-in automatic reconciliation did, when it ran.
	Reconcile *versionskew.Result `json:"reconcile,omitempty"`
}

// statusSourcesFetch and statusConnectionsFetch ask the daemon for its
// readers' health and its connections; tests answer for it.
var (
	statusSourcesFetch     = mcp.FetchDaemonSources
	statusConnectionsFetch = mcp.FetchDaemonConnections
)

// notConnected is what the daemon says is in use and not read. A daemon
// that does not answer the route (an older one) has nothing to say here.
func notConnected(base string, fetch func(string) ([]connections.Connection, error)) []connections.Connection {
	if fetch == nil {
		return nil
	}
	cs, err := fetch(base)
	if err != nil {
		return nil
	}
	return connections.Detected(cs)
}

// reachability is whether this client could reach the daemon and, when it
// could not, why. It is evidence about the client's vantage, not about the
// daemon: a sandboxed agent denied the loopback dial sees a healthy daemon
// as unreachable.
type reachability struct {
	Reachable bool              `json:"reachable"`
	Class     daemonreach.Class `json:"class"`
	// Detail is the failing call and errno, without the request URL.
	Detail  string `json:"detail,omitempty"`
	Summary string `json:"summary,omitempty"`
	Remedy  string `json:"remedy,omitempty"`
}

// supervisorEvidence is what this machine's supervisor setup says, read
// without asking the supervisor anything: whether a unit file is installed.
type supervisorEvidence struct {
	Kind          daemon.UnitKind `json:"kind"`
	UnitInstalled bool            `json:"unit_installed"`
	// Evidence labels the source, so a reader does not mistake an
	// installed unit for a running job.
	Evidence string `json:"evidence"`
}

// statusState grades the daemon the way every surface does: its explicit
// /readyz status, degraded by local ingestion or drop warnings.
func statusState(r daemonProbe) string {
	readyz, _ := r.Ready.Body["status"].(string)
	return state.OfDaemon(readyz, len(r.Warnings) > 0)
}

type endpointResult struct {
	URL    string         `json:"url"`
	Status int            `json:"status"`
	Body   map[string]any `json:"body,omitempty"`
	Error  string         `json:"error,omitempty"`
	// err is the transport error behind Error, kept for classification.
	err error
}

func fetchStatus(ctx context.Context, base string) (daemonProbe, error) {
	res := daemonProbe{
		Health:  fetchEndpoint(ctx, base+"/healthz"),
		Ready:   fetchEndpoint(ctx, base+"/readyz"),
		Version: fetchEndpoint(ctx, base+"/version"),
	}
	if res.Health.Error != "" && res.Ready.Error != "" && res.Version.Error != "" {
		return res, fmt.Errorf("daemon unreachable at %s: %s", base, res.Health.Error)
	}
	return res, nil
}

func fetchEndpoint(ctx context.Context, url string) endpointResult {
	out := endpointResult{URL: url}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		out.Error = err.Error()
		out.err = err
		return out
	}
	resp, err := statusClient.Do(req)
	if err != nil {
		out.Error = err.Error()
		out.err = err
		return out
	}
	defer func() { _ = resp.Body.Close() }()
	out.Status = resp.StatusCode

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		out.Error = err.Error()
		return out
	}
	if len(body) == 0 {
		return out
	}
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		out.Body = map[string]any{"raw": strings.TrimSpace(string(body))}
		return out
	}
	out.Body = parsed
	return out
}

// classifyProbe says why none of the endpoints answered, from /healthz's
// failure: all three share one address, so they fail the same way.
func classifyProbe(res daemonProbe) reachability {
	err := res.Health.err
	if err == nil && res.Health.Error != "" {
		err = errors.New(res.Health.Error)
	}
	class := daemonreach.Classify(err)
	if class == daemonreach.Reachable {
		class = daemonreach.Unknown
	}
	return reachability{Class: class, Detail: daemonreach.Detail(err), Summary: class.Summary()}
}

// readSupervisorEvidence reports the unit file, or nil on a platform with
// no supervisor we know. The job's state is not queried: that would mean
// running launchctl or systemctl from a status read.
func readSupervisorEvidence(supervised bool) *supervisorEvidence {
	kind, err := daemon.DetectUnitKind()
	if err != nil {
		return nil
	}
	return &supervisorEvidence{
		Kind:          kind,
		UnitInstalled: supervised,
		Evidence:      "unit file on disk; the supervisor's job state was not queried",
	}
}

func (s *supervisorEvidence) String() string {
	if s == nil {
		return "no supervisor detected on this platform"
	}
	if s.UnitInstalled {
		return fmt.Sprintf("a %s unit is installed (unit file; job state not queried)", s.Kind)
	}
	return fmt.Sprintf("no %s unit is installed (unit file)", s.Kind)
}

// writeOfflineStatus renders the same shape the MCP tokenops_status tool
// emits when this client reaches no daemon, with why. Only a refused
// connection is reported as "not running"; every other failure leaves the
// daemon's state unknown from here, because the client's own access — a
// sandbox denying loopback, a wrong address — may be what failed.
func writeOfflineStatus(w io.Writer, base string, cfg config.Config, cfgErr error, jsonOut bool, reach reachability,
	warnings, notes []string) error {
	supervised := daemonSupervised()
	down := reach.Class.ImpliesDown()
	stateName, health := "unknown", "unknown"
	remedy := reach.Class.Remedy(restartCommand(supervised))
	hint := reach.Summary + "; " + remedy
	if down {
		stateName, health = "not_running", "likely_not_running"
		remedy = offlineRemedy(supervised)
		hint = "daemon not running; " + remedy
	}
	reach.Remedy = remedy
	insight := presentation.ForStatus(stateName)
	sup := readSupervisorEvidence(supervised)
	payload := map[string]any{
		"status":        "daemon_unreachable",
		"daemon":        base,
		"ready":         false,
		"state":         stateName,
		"insight":       insight,
		"hint":          hint + ". MCP-only deployments can ignore this and call `tokenops_status` via the MCP host instead.",
		"version":       version.String(),
		"reachability":  reach,
		"daemon_health": health,
	}
	if sup != nil {
		payload["supervisor"] = sup
	}
	if len(warnings) > 0 {
		payload["warnings"] = warnings
	}
	if len(notes) > 0 {
		payload["notes"] = notes
	}
	if cfgErr == nil {
		blockers := cfg.Blockers()
		payload["blockers"] = blockers
		payload["next_actions"] = config.NextActionsFor(blockers)
	} else {
		payload["config_error"] = cfgErr.Error()
	}
	if jsonOut {
		return json.NewEncoder(w).Encode(payload)
	}
	writeOfflineText(w, base, insight, reach, sup, cfg, cfgErr)
	for _, warn := range warnings {
		fmt.Fprintln(w, "  ! "+warn)
	}
	for _, note := range notes {
		fmt.Fprintln(w, "  · "+note)
	}
	return nil
}

func writeOfflineText(w io.Writer, base string, insight presentation.StatusInsight, reach reachability,
	sup *supervisorEvidence, cfg config.Config, cfgErr error) {
	down := reach.Class.ImpliesDown()
	if down {
		fmt.Fprintf(w, "daemon: %s (not running)\n", base)
	} else {
		fmt.Fprintf(w, "daemon: %s (not reachable from this client: %s)\n", base, reach.Class)
	}
	fmt.Fprintf(w, "status: %s — %s\n", insight.Level, insight.Summary)
	fmt.Fprintf(w, "  reachability: %s — %s", reach.Class, reach.Summary)
	if reach.Detail != "" {
		fmt.Fprintf(w, " (%s)", reach.Detail)
	}
	fmt.Fprintln(w)
	health := "unknown from this client"
	if down {
		health = "likely not running"
	}
	fmt.Fprintf(w, "  daemon health: %s; %s\n", health, sup)
	if cfgErr == nil {
		blockers := cfg.Blockers()
		if len(blockers) == 0 {
			fmt.Fprintln(w, "  blockers: none — "+reach.Remedy)
		} else {
			fmt.Fprintf(w, "  blockers: %s\n", strings.Join(blockers, ", "))
			for _, action := range config.NextActionsFor(blockers) {
				fmt.Fprintf(w, "  next: %s\n", action)
			}
		}
	} else {
		fmt.Fprintf(w, "  config error: %v\n", cfgErr)
	}
	fmt.Fprintf(w, "  version: %s\n", version.String())
	if down {
		fmt.Fprintln(w, "  hint: "+reach.Remedy+", or query `tokenops_status` via your MCP host for the serve-side view.")
		return
	}
	fmt.Fprintln(w, "  hint: "+reach.Remedy+". For the serve-side view, query `tokenops_status` via your MCP host.")
}

// statusStaleWarnings is the store's ingestion warnings, read directly
// like `vendor-usage status`. Best-effort by design: an unresolvable DB
// path or an unopenable store degrades to "no warnings" so the status
// command never fails on the health check.
func statusStaleWarnings(ctx context.Context, rf *rootFlags, cfg config.Config, base string, sources func(string) (mcp.DaemonSources, error)) (warnings, notes []string) {
	fromDaemon := false
	// The daemon's own assessment comes first: only it knows which
	// pollers succeeded with nothing new and which are refused, and a
	// count of zero reads the same for both. The MCP status tool asks it
	// the same way, so the two surfaces agree.
	if sources != nil {
		if ds, err := sources(base); err == nil && len(ds.Sources) > 0 {
			w := state.SourceWarnings(ds.Sources)
			warnings = append(append(append(warnings, w.Failing...), w.Unread...), w.Stale...)
			notes = w.Covered
			fromDaemon = true
		}
	}
	dbPath, err := resolveAuditDB(rf, "")
	if err != nil {
		return warnings, notes
	}
	var counter config.SourceCounter = nothingRecorded{}
	store, err := openStoreForRead(ctx, dbPath)
	switch {
	case err == nil:
		defer func() { _ = store.Close() }()
		counter = store
	case !errors.Is(err, fs.ErrNotExist):
		return warnings, notes
	}
	// No store is nothing recorded: a source that wrote sessions nothing
	// ingested is still stale.
	if fromDaemon {
		return append(warnings, state.RetentionWarnings(ctx, cfg, counter)...), notes
	}
	return state.LocalWarnings(ctx, cfg, counter, time.Now()), notes
}

// dropWarningFrom renders the telemetry-loss warning carried on /healthz,
// or "" when there is nothing to report.
//
// A daemon predating the field answers without it. That is an unknown, not a
// zero: reporting "0 dropped" for a daemon that never said so would be the
// same false reassurance this warning exists to remove, so a missing or
// non-numeric value stays silent.
func dropWarningFrom(health endpointResult) string {
	raw, ok := health.Body["dropped_events"]
	if !ok {
		return ""
	}
	n, ok := raw.(float64) // encoding/json decodes every number as float64
	if !ok {
		return ""
	}
	return events.DropWarning(int64(n))
}

func writeStatusText(w io.Writer, base string, r daemonProbe) error {
	insight := r.Insight
	if insight.Level == "" {
		insight = presentation.ForStatus(statusState(r))
	}
	lines := []string{
		fmt.Sprintf("daemon: %s", base),
		fmt.Sprintf("status: %s — %s", insight.Level, insight.Summary),
		runningLine(r.Health, r.Version),
	}
	lines = append(lines, readyLines(r.Ready)...)
	if len(r.Warnings) > 0 {
		lines = append(lines, "warnings:")
		for _, warn := range r.Warnings {
			lines = append(lines, "  ! "+warn)
		}
	}
	if len(r.Notes) > 0 {
		lines = append(lines, "notes:")
		for _, note := range r.Notes {
			lines = append(lines, "  · "+note)
		}
	}
	lines = append(lines, notConnectedLines(r.NotConnected)...)
	_, err := fmt.Fprintln(w, strings.Join(lines, "\n"))
	return err
}

// runningLine says whether the daemon answers, how long it has been up
// and which build it is, in words rather than the probes' JSON bodies
// (`--json` keeps those).
func runningLine(health, ver endpointResult) string {
	switch {
	case health.Error != "":
		return "  daemon   not answering: " + health.Error
	case health.Status != http.StatusOK:
		return fmt.Sprintf("  daemon   unhealthy: HTTP %d%s", health.Status, statusWord(health.Body))
	}
	line := "  daemon   running"
	if up, ok := health.Body["uptime_ns"].(float64); ok && up > 0 {
		line += ", up " + humanUptime(time.Duration(up))
	}
	if v, _ := ver.Body["version"].(string); v != "" {
		line += ", version " + v
		var build []string
		if c, _ := ver.Body["commit"].(string); c != "" && c != "unknown" {
			build = append(build, c[:min(len(c), 7)])
		}
		if d, _ := ver.Body["date"].(string); d != "" && d != "unknown" {
			build = append(build, d[:min(len(d), 10)])
		}
		if len(build) > 0 {
			line += " (" + strings.Join(build, ", ") + ")"
		}
	}
	return line
}

// readyLines says whether the daemon is ready, and what stands in the way
// and what to do when it is not.
func readyLines(r endpointResult) []string {
	if r.Error != "" {
		return []string{"  ready    unknown: " + r.Error}
	}
	if s, _ := r.Body["status"].(string); r.Status == http.StatusOK && (s == "" || s == "ready") {
		return []string{"  ready    yes"}
	}
	out := []string{fmt.Sprintf("  ready    no%s", statusWord(r.Body))}
	for _, key := range []string{"blockers", "next_actions"} {
		items, _ := r.Body[key].([]any)
		for _, it := range items {
			if s, ok := it.(string); ok && s != "" {
				mark := "    - "
				if key == "next_actions" {
					mark = "    → "
				}
				out = append(out, mark+s)
			}
		}
	}
	return out
}

// statusWord is a probe body's status, as " (status)", or nothing.
func statusWord(body map[string]any) string {
	if s, _ := body["status"].(string); s != "" {
		return " (" + strings.ReplaceAll(s, "_", " ") + ")"
	}
	return ""
}

// humanUptime is an uptime in days, hours or minutes.
func humanUptime(d time.Duration) string {
	switch {
	case d >= 24*time.Hour:
		return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
	case d >= time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dm", int(d.Minutes()))
}

// restartCommand is the bare command that restarts or starts the daemon on
// this machine, for remedies where a restart is the fallback rather than
// the first step.
func restartCommand(supervised bool) string {
	if supervised {
		return "run `tokenops daemon restart`"
	}
	return "run `tokenops daemon install` (or `tokenops start` in a terminal you keep open)"
}

// offlineRemedy says how to get a stopped daemon running on this machine.
// Where a unit is installed, `tokenops start` would start a second daemon
// beside the one launchd or systemd keeps trying to run, so the remedy is
// the supervisor's restart; without one, installing the unit beats a
// foreground process that dies with its terminal.
func offlineRemedy(supervised bool) string {
	if supervised {
		return "it is supervised but not answering — run `tokenops daemon restart`, and check `tokenops daemon status` if it does not come up"
	}
	return "run `tokenops daemon install` to start it and keep it running (or `tokenops start` in a terminal you keep open)"
}
