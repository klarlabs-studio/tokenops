// Command tokenops-menubar puts TokenOps in the menu bar: an icon whose
// ring fills to the busiest plan window, and a panel with every plan's
// windows, pace, cost and the coach's findings when you click it. It reads
// the local daemon's API (ADR 0010) and nothing else.
//
//	CGO_ENABLED=1 go run -tags vitra_native .
//
// The panel is an ordinary window to Vitra's security model: it may read
// the glance, change the coach preset, answer boundaries, act on and hide
// the coach's findings, and close itself. The API token
// stays in this process; the panel never sees it.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"runtime"
	"sync"
	"time"

	"go.klarlabs.de/vitra"
	"go.klarlabs.de/vitra/app"
	"go.klarlabs.de/vitra/audit"
	"go.klarlabs.de/vitra/domain"
	"go.klarlabs.de/vitra/platform"
	"go.klarlabs.de/vitra/platform/darwin"
	"go.klarlabs.de/vitra/platform/linux"
	"go.klarlabs.de/vitra/platform/windows"
)

const (
	appID = "de.klarlabs.tokenops.menubar"
	// panelWindow is the tray panel a click on the icon opens.
	panelWindow domain.WindowID = "panel"
	// viewEvent carries each new view to the panel.
	viewEvent domain.EventName = "glance.update"
	// refreshEvery is how often the tray is refreshed.
	refreshEvery = time.Minute
)

// Tray menu action IDs.
const (
	actionRefresh = "refresh"
	actionLogin   = "login"
	actionAlerts  = "alerts"
	actionQuit    = "quit"
)

//go:embed frontend
var frontendFS embed.FS

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "tokenops-menubar:", err)
		os.Exit(1)
	}
}

func run() error {
	m, err := newMenubar(newHost(), newDaemon(), &audit.MemorySink{})
	if err != nil {
		return err
	}
	return m.Run(context.Background())
}

// view is what the panel shows.
type view struct {
	Glance json.RawMessage `json:"glance,omitempty"`
	Coach  json.RawMessage `json:"coach,omitempty"`
	// Findings is GET /api/findings; absent from a daemon without it.
	Findings json.RawMessage `json:"findings,omitempty"`
	// Boundaries is GET /api/boundaries: the rules and what waits on the
	// operator. Absent from a daemon without it.
	Boundaries json.RawMessage `json:"boundaries,omitempty"`
	// Costs is each provider's usage today and over the last 30 days.
	Costs map[string]costs `json:"costs,omitempty"`
	// Connections are the tools in use whose plan is not read, shown
	// muted under the plans (connections.go).
	Connections []connectionRow `json:"connections,omitempty"`
	// Error says why there is nothing new to show, in the operator's terms.
	Error string `json:"error,omitempty"`
	// Waiting marks Error as a read that took too long: nothing is broken,
	// so the panel does not show it as a failure.
	Waiting bool `json:"waiting,omitempty"`
	// Note says what the last refresh or approval did; NoteWarn marks it
	// as a failure, such as a cancelled approval dialog.
	Note     string `json:"note,omitempty"`
	NoteWarn bool   `json:"note_warn,omitempty"`
	// LoadingSince is when the read in progress started; zero when none
	// is. The panel says how long it has been fetching.
	LoadingSince time.Time `json:"loading_since,omitzero"`
	// Refreshing is a refresh the operator asked for, still coming in.
	Refreshing bool `json:"refreshing,omitempty"`
	// Ring is the provider pinned to the menu bar icon; empty is Auto.
	Ring string `json:"ring,omitempty"`
	// VersionLine is the footer's quiet line: the running daemon's
	// version, or what it is updating to (version.go).
	VersionLine string    `json:"version_line,omitempty"`
	Updated     time.Time `json:"updated"`
	err         error
}

// costs is one provider's usage over two windows, its last 30 days day by
// day, and the model it used most.
type costs struct {
	Today  spend `json:"today"`
	Last30 spend `json:"last_30_days"`
	// Last30Unread is set when the 30 days could not be read; Last30 is
	// then empty, not zero usage.
	Last30Unread bool  `json:"last_30_days_unread,omitempty"`
	Daily        []day `json:"daily,omitempty"`
	// TopModel is the model with the most tokens over the 30 days.
	TopModel string `json:"top_model,omitempty"`
}

// answerInput is the boundary commands' argument: a waiting decision and
// whether the answer is for the rest of its session.
type answerInput struct {
	ID      string `json:"id"`
	Session bool   `json:"session"`
}

// presetInput is the coach.preset command's argument.
type presetInput struct {
	Preset string `json:"preset"`
}

// menubar is the app: the tray, its panel, and the daemon they read.
type menubar struct {
	app    *app.App
	rt     *vitra.Runtime
	daemon *daemon

	mu   sync.Mutex
	last view

	// notify shows a desktop notification; nil where the host has none.
	notify   func(title, body string) error
	alerts   alerter
	settings settings
	// prefs is where settings live; empty when there is no config dir.
	prefs string
	// notifyFailed logs why notifications fail once, not every minute.
	notifyFailed sync.Once
	// note says what the last refresh did, shown until noteUntil.
	note      string
	noteWarn  bool
	noteUntil time.Time
	// reads counts the reads in progress; loadingSince is when the first
	// of them started.
	reads        int
	loadingSince time.Time
	// refreshing is a refresh the operator asked for whose readings are
	// still coming in.
	refreshing bool
	// month is each provider's 30 days as last read; see monthEvery.
	month map[string]monthCosts
	// connects is, per grant row, the consent shown and what Allow did
	// (connect.go).
	connects map[string]connectState
}

// monthCosts is a provider's days before today as last read: earlier is
// the usage from 30 days before at up to cutoff, 24 hours before at.
// Each refresh adds the span from cutoff to the start of its own today,
// and today.
type monthCosts struct {
	at       time.Time
	cutoff   time.Time
	earlier  spend
	daily    []day
	topModel string
}

// monthEvery is how often a provider's 30 days are read again. Each read
// scans a month of usage three times in the daemon, and an hour of use
// barely moves a 30-day figure: read every minute with today's, they
// were a steady share of the daemon's CPU. A refresh the operator asks
// for reads them at once.
const monthEvery = 10 * time.Minute

// newMenubar wires the runtime, the panel's grant and commands, and the
// tray.
func newMenubar(host app.DesktopHost, d *daemon, sink audit.Sink) (*menubar, error) {
	rt, err := vitra.New(vitra.Config{AppID: appID})
	if err != nil {
		return nil, err
	}
	rt.SetAudit(sink)
	assets, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		return nil, err
	}
	a, err := app.New(app.Options{
		AppID: appID, Title: "TokenOps", Assets: assets, Host: host, Runtime: rt,
		Presentation: app.PresentationAccessory,
		Window:       app.WindowOptions{ID: panelWindow, Width: 360, Height: 760, Kind: app.WindowKindPanel},
	})
	if err != nil {
		return nil, err
	}
	m := &menubar{app: a, rt: rt, daemon: d}
	if n, ok := host.(platform.Notifier); ok {
		m.notify = n.ShowNotification
	}
	if path, err := settingsPath(); err == nil {
		m.prefs, m.settings = path, loadSettings(path)
	}
	if err := m.register(); err != nil {
		return nil, err
	}
	a.OnAction(m.onAction)
	return m, nil
}

// register grants the panel what it needs and registers its commands.
func (m *menubar) register() error {
	grant, err := domain.NewCapabilityGrant(
		"panel", "read the glance, ask the daemon to poll now, change the coach preset, answer boundaries, act on and hide findings, copy, read about or stop suggesting a tool to connect, show and grant a tool's own sign-in through the daemon, choose the plan the menu bar ring shows, close the panel",
		[]domain.WindowID{panelWindow},
		[]domain.Origin{domain.OriginPackagedLocal},
		[]domain.PermissionSpec{
			{Name: "glance.read"}, {Name: "glance.refresh"}, {Name: "coach.change"},
			{Name: "boundaries.deny"}, {Name: "boundaries.approve"}, {Name: "findings.answer"}, {Name: "connections.answer"}, {Name: "connections.grant"},
			{Name: "ring.choose"}, {Name: "panel.close"},
		},
	)
	if err != nil {
		return err
	}
	return errors.Join(
		m.rt.RegisterGrant(grant),
		vitra.Register(m.rt, vitra.Command[struct{}, view]{
			Name:        "glance.follow",
			Description: "Send view updates to the calling window; returns the current view",
			Permission:  "glance.read",
			Handler: func(ctx context.Context, inv domain.Invocation, _ struct{}) (view, error) {
				id := domain.SubscriptionID("glance-" + string(inv.Caller.Window))
				if _, err := m.rt.SubscribeEvent(id, viewEvent, inv.Caller.Window); err != nil {
					return view{}, err
				}
				return m.refresh(ctx), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[struct{}, view]{
			Name:        "sources.refresh",
			Description: "Ask the daemon's usage readers to poll now, then read again",
			Permission:  "glance.refresh",
			Handler: func(ctx context.Context, _ domain.Invocation, _ struct{}) (view, error) {
				return m.refreshNow(ctx), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[presetInput, view]{
			Name:        "coach.preset",
			Description: "Apply a coach preset through the daemon, which audits it",
			Permission:  "coach.change",
			Handler: func(ctx context.Context, _ domain.Invocation, in presetInput) (view, error) {
				if _, err := m.daemon.setPreset(ctx, in.Preset); err != nil {
					return view{}, err
				}
				return m.refresh(ctx), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[answerInput, view]{
			Name:        "boundary.deny",
			Description: "Refuse a decision a boundary is waiting on, through the daemon",
			Permission:  "boundaries.deny",
			Handler: func(ctx context.Context, _ domain.Invocation, in answerInput) (view, error) {
				if !validDecisionID(in.ID) {
					return view{}, errBadDecision
				}
				if err := m.daemon.denyBoundary(ctx, in.ID, in.Session); err != nil {
					return view{}, err
				}
				return m.refresh(ctx), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[answerInput, view]{
			Name:        "boundary.approve",
			Description: "Approve a waiting decision: in person with the presence key's dialog, or in a terminal that asks when no key is enrolled",
			Permission:  "boundaries.approve",
			Handler: func(ctx context.Context, _ domain.Invocation, in answerInput) (view, error) {
				if err := m.approve(ctx, in.ID, in.Session); err != nil {
					return view{}, err
				}
				return m.refresh(ctx), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[findingActInput, view]{
			Name:        "finding.act",
			Description: "Run an action a finding offers (promote its boundary, answer its tip) through the daemon, which audits it",
			Permission:  "findings.answer",
			Handler: func(ctx context.Context, _ domain.Invocation, in findingActInput) (view, error) {
				if err := m.actOnFinding(ctx, in); err != nil {
					return view{}, err
				}
				return m.refresh(ctx), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[findingDismissInput, view]{
			Name:        "finding.dismiss",
			Description: "Hide a finding for a day or a week, or show hidden findings again, through the daemon",
			Permission:  "findings.answer",
			Handler: func(ctx context.Context, _ domain.Invocation, in findingDismissInput) (view, error) {
				if err := m.dismissFinding(ctx, in); err != nil {
					return view{}, err
				}
				return m.refresh(ctx), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[connectionInput, view]{
			Name:        "connection.copy",
			Description: "Copy the command that connects a tool's plan, as the panel lists it",
			Permission:  "connections.answer",
			Handler: func(ctx context.Context, _ domain.Invocation, in connectionInput) (view, error) {
				if err := m.copyConnect(in); err != nil {
					return view{}, err
				}
				return m.refresh(ctx), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[connectionInput, vitra.Void]{
			Name:        "connection.docs",
			Description: "Open the page on connecting a tool's plan",
			Permission:  "connections.answer",
			Handler: func(_ context.Context, _ domain.Invocation, in connectionInput) (vitra.Void, error) {
				return vitra.Void{}, m.openConnectDocs(in)
			},
		}),
		vitra.Register(m.rt, vitra.Command[connectionInput, view]{
			Name:        "connection.dismiss",
			Description: "Stop suggesting to connect a tool's plan, through the daemon, which audits it",
			Permission:  "connections.answer",
			Handler: func(ctx context.Context, _ domain.Invocation, in connectionInput) (view, error) {
				if err := m.dismissConnection(ctx, in); err != nil {
					return view{}, err
				}
				return m.refresh(ctx), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[connectionInput, view]{
			Name:        "connection.consent",
			Description: "Show what granting a tool's own sign-in would read, from the daemon; nothing is read or granted",
			Permission:  "connections.grant",
			Handler: func(ctx context.Context, _ domain.Invocation, in connectionInput) (view, error) {
				if err := m.openConsent(ctx, in); err != nil {
					return view{}, err
				}
				return m.current(), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[connectionInput, view]{
			Name:        "connection.connect",
			Description: "Grant a tool's own sign-in as the consent showed it, through the daemon, which reads it once with the vendor, records the grant without the token and audits it",
			Permission:  "connections.grant",
			Handler: func(ctx context.Context, _ domain.Invocation, in connectionInput) (view, error) {
				if err := m.connect(ctx, in); err != nil {
					return view{}, err
				}
				return m.current(), nil
			},
		}),
		vitra.Register(m.rt, vitra.Command[ringInput, view]{
			Name:        "ring.pin",
			Description: "Pin the menu bar ring to a plan, or return it to the tightest plan with an empty provider",
			Permission:  "ring.choose",
			Handler: func(ctx context.Context, _ domain.Invocation, in ringInput) (view, error) {
				return m.pinRing(ctx, in)
			},
		}),
		vitra.Register(m.rt, vitra.Command[struct{}, vitra.Void]{
			Name:        "panel.close",
			Description: "Hide the tray panel",
			Permission:  "panel.close",
			Handler: func(context.Context, domain.Invocation, struct{}) (vitra.Void, error) {
				return vitra.Void{}, m.app.HideTrayPanel()
			},
		}),
	)
}

// Run shows the tray and blocks until the app quits. The icon appears at
// once, marked as reading; the first read can take as long as a busy
// daemon does, and an app that shows nothing until then looks broken.
func (m *menubar) Run(ctx context.Context) error {
	m.recordOpen(true)
	m.setTray(status{Title: "—", Tooltip: "TokenOps: reading the daemon…"})
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go m.poll(ctx)
	return m.app.Run(ctx)
}

// poll reads the daemon now and every refreshEvery after.
func (m *menubar) poll(ctx context.Context) {
	m.refresh(ctx)
	tick := time.NewTicker(refreshEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.refresh(ctx)
		}
	}
}

// refresh reads the daemon, updates the tray, and pushes the view to the
// panel. A daemon that is not running is shown, not returned as an error:
// the menu bar is where an operator would notice it.
func (m *menubar) refresh(ctx context.Context) view {
	m.startRead(ctx)
	v := m.read(ctx)
	m.mu.Lock()
	m.reads--
	if m.reads > 0 {
		v.LoadingSince = m.loadingSince
	}
	if v.err != nil {
		fmt.Fprintln(os.Stderr, "tokenops-menubar: read:", v.err)
		var shown time.Time
		if m.last.Glance != nil && !errors.Is(v.err, errNoDaemon) {
			shown = m.last.Updated
		}
		v.Error, v.Waiting = explain(v.err, shown), errors.Is(v.err, errSlow)
		if !shown.IsZero() {
			// A slow or failed read keeps the last good reading, marked.
			stale := m.last
			stale.Error, stale.Waiting, stale.LoadingSince = v.Error, v.Waiting, v.LoadingSince
			v = stale
		}
	} else {
		m.last = v
	}
	v.Connections = m.withConnects(v.Connections)
	v.Refreshing = m.refreshing
	var notes []note
	if v.Error == "" && v.Glance != nil {
		notes = m.alerts.observe(v.Glance)
	}
	on := m.settings.alertsOn()
	v.Ring = m.settings.Ring
	if time.Now().Before(m.noteUntil) {
		v.Note, v.NoteWarn = m.note, m.noteWarn
	}
	m.mu.Unlock()
	if on {
		m.show(notes)
	}
	st := status{Title: "—", Tooltip: "TokenOps: " + v.Error}
	if v.Glance != nil {
		st = statusOf(v.Glance, v.Ring)
	}
	m.setTray(st)
	_ = m.app.Emit(ctx, viewEvent, v)
	return v
}

// startRead marks a read as started and, for the first one in progress,
// tells the panel, which shows how long it has been fetching while it
// keeps the last reading on screen.
func (m *menubar) startRead(ctx context.Context) {
	m.mu.Lock()
	m.reads++
	if m.reads > 1 {
		m.mu.Unlock()
		return
	}
	m.loadingSince = time.Now()
	v := m.last
	v.Connections = m.withConnects(v.Connections)
	v.LoadingSince, v.Refreshing, v.Ring = m.loadingSince, m.refreshing, m.settings.Ring
	if time.Now().Before(m.noteUntil) {
		v.Note, v.NoteWarn = m.note, m.noteWarn
	}
	m.mu.Unlock()
	_ = m.app.Emit(ctx, viewEvent, v)
}

// refreshAgain is when the panel reads again after asking for a refresh:
// most readers answer within seconds, the slowest within half a minute.
var refreshAgain = []time.Duration{4 * time.Second, 15 * time.Second, 35 * time.Second}

// refreshNow asks the daemon's readers to poll, shows what it has at once
// with a note saying so, and reads again as the new readings arrive.
// Re-reading alone returned the same readings: the daemon polls each
// vendor on its own interval, up to 15 minutes.
func (m *menubar) refreshNow(ctx context.Context) view {
	// What the operator asks for is read fresh, the 30 days too.
	m.mu.Lock()
	m.month = nil
	m.mu.Unlock()
	r, err := m.daemon.refreshSources(ctx)
	if err == nil {
		// The note stays until the last follow-up read, so the panel says
		// what is happening while the readings come in.
		m.mu.Lock()
		m.note, m.noteWarn, m.noteUntil = r.note(time.Now()), false, time.Now().Add(refreshAgain[len(refreshAgain)-1]+time.Second)
		m.refreshing = r.Requested
		m.mu.Unlock()
	}
	v := m.refresh(ctx)
	if err == nil && r.Requested {
		// Not tied to ctx: a command's context ends when it returns, and
		// the readings arrive after that.
		bg := context.WithoutCancel(ctx)
		go func() {
			start := time.Now()
			for i, d := range refreshAgain {
				time.Sleep(time.Until(start.Add(d)))
				if i == len(refreshAgain)-1 {
					// The last read ends the refresh, and its note.
					m.mu.Lock()
					m.refreshing, m.noteUntil = false, time.Now()
					m.mu.Unlock()
				}
				m.refresh(bg)
			}
		}()
	}
	return v
}

// show delivers notes as desktop notifications. macOS shows them only
// for the packaged app; a failure is logged once.
func (m *menubar) show(notes []note) {
	if m.notify == nil {
		return
	}
	for _, n := range notes {
		if err := m.notify(n.Title, n.Body); err != nil {
			m.notifyFailed.Do(func() { fmt.Fprintln(os.Stderr, "tokenops-menubar: notifications:", err) })
			return
		}
	}
}

// setTray shows the icon alone: a fuel gauge, empty when the tightest plan
// window is used up and filling with the share left. A click opens the panel with
// every plan's details under the icon; a right click opens the menu.
func (m *menubar) setTray(st status) {
	if err := m.app.SetTray(app.TraySpec{
		Tooltip: st.Tooltip,
		Icon:    trayIcon(gaugeLevel(st)), Template: true,
		Panel: panelWindow,
		Items: m.menu(),
	}); err != nil {
		fmt.Fprintln(os.Stderr, "tokenops-menubar:", err)
	}
}

// read asks the daemon for the glance, then the coach, its findings and
// each plan's cost at once.
func (m *menubar) read(ctx context.Context) view {
	v := view{Updated: time.Now()}
	g, err := m.daemon.glance(ctx)
	if err != nil {
		v.err = err
		return v
	}
	v.Glance = g
	v.Connections = connectionRows(g)
	// The daemon answers from its last computation, which can be a minute
	// old, and after a start from the one it saved: show its age, not
	// when this asked.
	var at struct {
		ComputedAt time.Time `json:"computed_at"`
	}
	if json.Unmarshal(g, &at) == nil && !at.ComputedAt.IsZero() {
		v.Updated = at.ComputedAt
	}
	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		v.VersionLine = m.versionOf(ctx).line()
	}()
	go func() {
		defer wg.Done()
		if c, err := m.daemon.coach(ctx); err == nil {
			v.Coach = c
		}
	}()
	go func() {
		defer wg.Done()
		if f, err := m.daemon.findings(ctx); err == nil {
			v.Findings = f
		}
	}()
	go func() {
		defer wg.Done()
		if b, err := m.daemon.boundaries(ctx); err == nil {
			v.Boundaries = b
		}
	}()
	v.Costs = m.costs(ctx, g)
	wg.Wait()
	return v
}

// costs reads each plan's provider's usage today and over 30 days, all at
// once. A provider whose today cannot be read is left out; one whose 30
// days cannot be is kept with them marked unread.
func (m *menubar) costs(ctx context.Context, g json.RawMessage) map[string]costs {
	return m.costsAt(ctx, g, time.Now())
}

// costsAt is costs as of now. Today is the 24 hours to now. The 30 days
// are three reads that meet exactly: the days before today as last read
// (kept for monthEvery, the heavier read), the span from where those end
// to the start of today (at most monthEvery long, read on every refresh)
// and today. So the 30 days always hold today and every request since the
// days before were read; they start up to monthEvery more than 30 days
// back. When the span cannot be read the 30 days are marked unread rather
// than shown short of it.
func (m *menubar) costsAt(ctx context.Context, g json.RawMessage, now time.Time) map[string]costs {
	var gv glanceView
	if json.Unmarshal(g, &gv) != nil {
		return nil
	}
	dayStart := now.Add(-24 * time.Hour)
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		out = map[string]costs{}
	)
	for _, r := range gv.PlanHeadroom.Reports {
		wg.Add(1)
		go func(provider string) {
			defer wg.Done()
			today, err := m.daemon.spendIn(ctx, provider, dayStart, time.Time{})
			if err != nil {
				return
			}
			c := costs{Today: today}
			mc, ok := m.monthOf(provider, now)
			var span spend
			if ok && mc.cutoff.Before(dayStart) {
				if span, err = m.daemon.spendIn(ctx, provider, mc.cutoff, dayStart); err != nil {
					c.Last30Unread, ok = true, false
					c.Daily, c.TopModel = mc.daily, mc.topModel
				}
			} else if !ok {
				// The 30 days are the heavier read; when they fail, today
				// is still worth showing.
				earlier, err := m.daemon.spendIn(ctx, provider, now.Add(-30*24*time.Hour), dayStart)
				mc = monthCosts{at: now, cutoff: dayStart, earlier: earlier}
				// The chart and the top model are extras: a daemon without
				// the series still shows the figures.
				mc.daily, _ = m.daemon.daily(ctx, provider)
				mc.topModel, _ = m.daemon.topModel(ctx, provider)
				c.Daily, c.TopModel = mc.daily, mc.topModel
				if err != nil {
					c.Last30Unread = true
				} else {
					m.keepMonth(provider, mc)
					ok = true
				}
			}
			if ok {
				c.Last30, c.Daily, c.TopModel = mc.earlier.plus(span).plus(today), mc.daily, mc.topModel
			}
			mu.Lock()
			out[provider] = c
			mu.Unlock()
		}(r.Provider)
	}
	wg.Wait()
	return out
}

// monthOf is provider's 30 days when they were read under monthEvery
// before now.
func (m *menubar) monthOf(provider string, now time.Time) (monthCosts, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	mc, ok := m.month[provider]
	if !ok || now.Before(mc.at) || now.Sub(mc.at) >= monthEvery {
		return monthCosts{}, false
	}
	return mc, true
}

// keepMonth keeps provider's 30 days for the next monthEvery.
func (m *menubar) keepMonth(provider string, mc monthCosts) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.month == nil {
		m.month = map[string]monthCosts{}
	}
	m.month[provider] = mc
}

// explain says what a failed read means for the person reading the
// panel, and what happens next. shown is when the reading still on screen
// was taken; zero when there is none. The error itself goes to the log.
func explain(err error, shown time.Time) string {
	kept := ""
	if !shown.IsZero() {
		kept = " Showing your usage as of " + shown.Format("15:04") + "."
	}
	var se *statusError
	switch {
	case errors.Is(err, errNoDaemon):
		return "TokenOps isn't running, so there is nothing new to show. Start it with `tokenops daemon install`; it then starts at login."
	case errors.Is(err, errSlow):
		return "Fetching your usage is taking longer than usual." + kept + " TokenOps will try again in a minute."
	case errors.As(err, &se) && (se.code == http.StatusUnauthorized || se.code == http.StatusForbidden):
		return "TokenOps didn't accept the menu bar's key." + kept + " `tokenops daemon restart` issues a new one."
	}
	return "Your usage couldn't be fetched just now." + kept + " TokenOps will try again in a minute."
}

// menu is the tray menu.
func (m *menubar) menu() []platform.MenuItem {
	login, err := m.app.LoginItemEnabled()
	refresh := platform.MenuItem{ID: actionRefresh, Label: "Refresh"}
	m.mu.Lock()
	if m.refreshing {
		refresh.Label, refresh.Disabled = "Refreshing…", true
	}
	m.mu.Unlock()
	return []platform.MenuItem{
		refresh,
		{Separator: true},
		{ID: actionLogin, Label: "Launch at Login", Checked: login, Disabled: err != nil},
		{ID: actionAlerts, Label: "Alerts", Checked: m.alertsOn(), Disabled: m.notify == nil},
		m.ringItem(),
		{Separator: true},
		{ID: actionQuit, Label: "Quit"},
	}
}

// onAction handles the tray menu.
func (m *menubar) onAction(id string) {
	ctx := context.Background()
	switch id {
	case actionRefresh:
		m.refreshNow(ctx)
	case actionLogin:
		on, err := m.app.LoginItemEnabled()
		if err == nil {
			err = m.app.SetLoginItem(!on)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "tokenops-menubar: launch at login:", err)
		}
		m.recordLogin()
		m.refresh(ctx)
	case actionAlerts:
		m.toggleAlerts()
		m.refresh(ctx)
	case actionRingAuto:
		if m.ring() != "" {
			_ = m.setRing("")
		}
		m.refresh(ctx)
	case actionQuit:
		m.recordOpen(false)
		m.app.Quit()
	}
}

// recordOpen remembers whether the app is in the menu bar, with the
// Launch at Login item: true at start, false when the person quits it. An
// upgrade reopens the app the person keeps there; a kill, a crash or the
// upgrade's own quit leaves it true.
func (m *menubar) recordOpen(open bool) {
	login := m.loginItem()
	m.remember(func(s *settings) {
		s.Open = &open
		s.LaunchAtLogin = login
	})
}

// recordLogin remembers the Launch at Login item after a change.
func (m *menubar) recordLogin() {
	login := m.loginItem()
	m.remember(func(s *settings) { s.LaunchAtLogin = login })
}

// loginItem is whether Launch at Login is on; false where it cannot be
// read.
func (m *menubar) loginItem() bool {
	if m.app == nil {
		return false
	}
	on, err := m.app.LoginItemEnabled()
	return err == nil && on
}

// remember applies change to the settings under m.mu and saves them.
func (m *menubar) remember(change func(*settings)) {
	m.mu.Lock()
	change(&m.settings)
	s := m.settings
	m.mu.Unlock()
	if m.prefs == "" {
		return
	}
	if err := saveSettings(m.prefs, s); err != nil {
		fmt.Fprintln(os.Stderr, "tokenops-menubar: settings:", err)
	}
}

func (m *menubar) alertsOn() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.settings.alertsOn()
}

// toggleAlerts turns alerts on or off and remembers it across launches.
func (m *menubar) toggleAlerts() {
	m.mu.Lock()
	on := !m.settings.alertsOn()
	m.settings.Alerts = &on
	s := m.settings
	m.mu.Unlock()
	if m.prefs == "" {
		return
	}
	if err := saveSettings(m.prefs, s); err != nil {
		fmt.Fprintln(os.Stderr, "tokenops-menubar: alerts setting:", err)
	}
}

func newHost() app.DesktopHost {
	switch runtime.GOOS {
	case "darwin":
		h := darwin.New()
		h.SetProgramName("tokenops-menubar")
		return h
	case "windows":
		h := windows.New()
		h.SetProgramName("tokenops-menubar")
		return h
	default:
		h := linux.New()
		h.SetProgramName("tokenops-menubar")
		return h
	}
}

// setNote shows a note in the panel for the next half minute; warn
// shows it as a failure.
func (m *menubar) setNote(text string, warn bool) {
	m.mu.Lock()
	m.note, m.noteWarn, m.noteUntil = text, warn, time.Now().Add(30*time.Second)
	m.mu.Unlock()
}

// approve approves a waiting decision inline with the presence key when
// one is enrolled (presence.go), and otherwise opens the terminal that
// asks (approve.go). What happened is left in the panel's note, which
// outlasts a panel the dialog closed. The error is only a terminal that
// could not be opened.
func (m *menubar) approve(ctx context.Context, id string, session bool) error {
	a, err := m.daemon.approveInline(ctx, id, session)
	var fb errFallback
	if errors.As(err, &fb) {
		if oerr := openApproval(id, session); oerr != nil {
			return oerr
		}
	}
	if errors.Is(err, errBadDecision) {
		return err
	}
	m.setNote(approvalOutcome(id, a, err))
	return nil
}
