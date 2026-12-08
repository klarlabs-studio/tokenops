package proxy

import (
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"go.klarlabs.de/tokenops/internal/version"
)

var startedAt = time.Now()

// ready reports whether the daemon has finished initialisation. Future tasks
// (storage, providers, optimizer) flip this to true once their bootstrap is
// complete.
var ready atomic.Bool

// readyState carries the optional blockers + next_actions slices the
// daemon publishes alongside the boolean readiness signal. Protected by
// readyMu because slice values aren't safe under naked atomic store.
var (
	readyMu          sync.RWMutex
	readyBlockers    []string
	readyNextActions []string
)

// MarkReady signals to /readyz that the daemon's dependencies are healthy.
func MarkReady(b bool) { ready.Store(b) }

// SetReadyState records subsystem blockers and remediation hints so
// /readyz can surface them alongside the readiness flag. The slices are
// copied to insulate readers from later daemon mutation. Pass nil/empty
// slices once everything is healthy.
func SetReadyState(blockers, nextActions []string) {
	readyMu.Lock()
	readyBlockers = append([]string(nil), blockers...)
	readyNextActions = append([]string(nil), nextActions...)
	readyMu.Unlock()
}

func snapshotReadyState() (blockers, nextActions []string) {
	readyMu.RLock()
	defer readyMu.RUnlock()
	if readyBlockers == nil {
		blockers = []string{}
	} else {
		blockers = append([]string(nil), readyBlockers...)
	}
	if readyNextActions == nil {
		nextActions = []string{}
	} else {
		nextActions = append([]string(nil), readyNextActions...)
	}
	return blockers, nextActions
}

// IsReady returns the current readiness state. Used by the MCP
// tokenops_status tool to surface the same signal /readyz reports over
// HTTP, without requiring the daemon to call itself.
func IsReady() bool { return ready.Load() }

// WithEventDrops installs an accessor for the number of telemetry rows the
// event bus has failed to persist. When set, /healthz reports it.
//
// It goes on /healthz rather than on the analytics API because /healthz is
// the one endpoint both readers of this figure already call: `tokenops
// status` fetches it, and the MCP server probes it to decide whether an
// ingestion daemon is alive. Putting it behind the dashboard's auth would
// have kept it exactly as invisible as it was.
func WithEventDrops(fn func() int64) Option {
	return func(s *Server) { s.eventDrops = fn }
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.healthzHandler)
	mux.HandleFunc("GET /readyz", readyzHandler)
	mux.HandleFunc("GET /version", versionHandler)
}

// healthzHandler reports liveness, plus the telemetry the daemon failed to
// write.
//
// Dropped rows deliberately do not make the daemon unhealthy: it is serving,
// and a probe that flipped to 503 over a lost batch would restart a process
// whose problem is downstream of it. The figure rides along so the commands
// an operator actually reads can warn about it.
func (s *Server) healthzHandler(w http.ResponseWriter, _ *http.Request) {
	payload := map[string]any{
		"status":     "ok",
		"started_at": startedAt.UTC(),
		"uptime_ns":  time.Since(startedAt).Nanoseconds(),
	}
	if s.eventDrops != nil {
		payload["dropped_events"] = s.eventDrops()
	}
	writeJSON(w, http.StatusOK, payload)
}

func readyzHandler(w http.ResponseWriter, _ *http.Request) {
	blockers, nextActions := snapshotReadyState()
	status := "not_ready"
	code := http.StatusServiceUnavailable
	if ready.Load() {
		status = "ready"
		code = http.StatusOK
	} else if len(blockers) > 0 {
		status = "not_configured"
	}
	writeJSON(w, code, map[string]any{
		"status":       status,
		"blockers":     blockers,
		"next_actions": nextActions,
	})
}

func versionHandler(w http.ResponseWriter, _ *http.Request) {
	body := map[string]any{
		"version": version.Version,
		"commit":  version.Commit,
		"date":    version.Date,
	}
	if i := currentInstalled(); i.Updating {
		body["updating"], body["installed"], body["restarts_itself"] = true, i.Version, i.RestartsItself
	}
	writeJSON(w, http.StatusOK, body)
}

// Installed is what an install put in place of the binary the daemon runs,
// while the daemon has not switched to it yet.
type Installed struct {
	// Updating is true while the running binary is no longer the one
	// installed.
	Updating bool
	// Version is the installed version, when its path tells it; empty
	// otherwise.
	Version string
	// RestartsItself is a supervised daemon, which switches on its own.
	RestartsItself bool
}

// installed is the daemon's binary watch's latest view; nil until it ran.
var installed atomic.Pointer[Installed]

// MarkInstalled records what the daemon's binary watch saw, for /version:
// a surface says "updating to X" rather than show the running version as
// current.
func MarkInstalled(i Installed) { installed.Store(&i) }

// installedSource, when set, answers each /version request from a fresh
// check of the binary. The watch's tick runs every 30 seconds, and a
// status read in the first seconds after an upgrade otherwise showed the
// old version as current with nothing pending (#1082).
var installedSource atomic.Pointer[func() Installed]

// SetInstalledSource has /version check the install on every request; nil
// goes back to the watch's last view.
func SetInstalledSource(fn func() Installed) {
	if fn == nil {
		installedSource.Store(nil)
		return
	}
	installedSource.Store(&fn)
}

// currentInstalled is the live check when one is set, else the watch's
// last view.
func currentInstalled() Installed {
	if src := installedSource.Load(); src != nil {
		return (*src)()
	}
	if i := installed.Load(); i != nil {
		return *i
	}
	return Installed{}
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
