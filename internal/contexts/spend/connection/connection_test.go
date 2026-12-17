package connection

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)

// Evidence of use and the state of each plan source decide what is said
// about a provider: whether its plan is read, whether the operator has
// something to do, and what.
func TestClassify(t *testing.T) {
	recent := Use{Turns: 41, LastAt: now.Add(-2 * time.Hour)}
	tests := []struct {
		name string
		in   Inputs
		// want is the provider's state; "" means it is not listed.
		want    State
		source  string
		command string
		problem string
		kinds   []EvidenceKind
	}{
		{
			name:    "used recently, nothing on: not connected, with the action",
			in:      Inputs{Use: map[string]Use{"cursor": recent}},
			want:    NotConnected,
			source:  "cursor-web",
			command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			kinds:   []EvidenceKind{Turns},
		},
		{
			name:    "used recently, Cursor's app sign-in on this machine: the app login is offered first",
			in:      Inputs{Use: map[string]Use{"cursor": recent}, SignIns: map[string]bool{"cursor": true}},
			want:    NotConnected,
			source:  "cursor-app",
			command: "tokenops vendor-usage setup cursor --use-app-login",
			kinds:   []EvidenceKind{Turns},
		},
		{
			name:    "app sign-in on this machine but nothing to connect for it: the cookie route stays",
			in:      Inputs{Use: map[string]Use{"cursor": recent}, SignIns: map[string]bool{"kiro": true}},
			want:    NotConnected,
			source:  "cursor-web",
			command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			kinds:   []EvidenceKind{Turns},
		},
		{
			name:    "installed only: not connected, said as installed",
			in:      Inputs{Installed: map[string][]string{"cursor": {"/Applications/Cursor.app"}}},
			want:    NotConnected,
			source:  "cursor-web",
			command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			kinds:   []EvidenceKind{Installed},
		},
		{
			name: "used and installed: both pieces of evidence, turns first",
			in: Inputs{Use: map[string]Use{"cursor": recent},
				Installed: map[string][]string{"cursor": {"/Applications/Cursor.app", "~/.cursor"}}},
			want:    NotConnected,
			source:  "cursor-web",
			command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			kinds:   []EvidenceKind{Turns, Installed, Installed},
		},
		{
			name: "turns older than the window are no evidence",
			in:   Inputs{Use: map[string]Use{"cursor": {Turns: 3, LastAt: now.Add(-8 * 24 * time.Hour)}}},
		},
		{
			name: "nothing seen: not listed",
			in:   Inputs{},
		},
		{
			name: "enabled and reading: reading",
			in: Inputs{Use: map[string]Use{"cursor": recent}, Sources: []Source{
				{Tag: "cursor-web", Switched: true, Health: "healthy", LastEventAt: now.Add(-3 * time.Minute)}}},
			want:   Reading,
			source: "cursor-web",
			kinds:  []EvidenceKind{Turns},
		},
		{
			name:  "a plan report reads it: reading",
			in:    Inputs{Use: map[string]Use{"cursor": recent}, Reported: map[string]bool{"cursor": true}},
			want:  Reading,
			kinds: []EvidenceKind{Turns},
		},
		{
			// A plan bound by hand is reported whether or not its reader
			// reads: a refused reader is still said, not "plan read".
			name: "a plan report over a refused reader: failing",
			in: Inputs{Use: map[string]Use{"cursor": recent}, Reported: map[string]bool{"cursor": true}, Sources: []Source{
				{Tag: "cursor-web", Switched: true, Health: "failing", LastError: "401 Unauthorized", LastEventAt: now.Add(-30 * time.Hour)}}},
			want:    Failing,
			source:  "cursor-web",
			command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			problem: "401 Unauthorized",
			kinds:   []EvidenceKind{Turns},
		},
		{
			name: "enabled, refused: failing, with the reconnect",
			in: Inputs{Use: map[string]Use{"cursor": recent}, Sources: []Source{
				{Tag: "cursor-web", Switched: true, Health: "failing", LastError: "401 Unauthorized", LastEventAt: now.Add(-30 * time.Hour)}}},
			want:    Failing,
			source:  "cursor-web",
			command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			problem: "401 Unauthorized",
			kinds:   []EvidenceKind{Turns},
		},
		{
			name: "enabled, gone quiet: failing",
			in: Inputs{Installed: map[string][]string{"cursor": {"~/.cursor"}}, Sources: []Source{
				{Tag: "cursor-web", Switched: true, Health: "stale", LastEventAt: now.Add(-9 * 24 * time.Hour)}}},
			want:    Failing,
			source:  "cursor-web",
			command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			problem: "no reading for 9d",
			kinds:   []EvidenceKind{Installed},
		},
		{
			name: "enabled, no reading yet: connected",
			in: Inputs{Use: map[string]Use{"cursor": recent}, Sources: []Source{
				{Tag: "cursor-web", Switched: true, Health: "idle"}}},
			want:   Connected,
			source: "cursor-web",
			kinds:  []EvidenceKind{Turns},
		},
		{
			name: "on with nothing seen: not listed",
			in:   Inputs{Sources: []Source{{Tag: "cursor-web", Switched: true, Health: "idle"}}},
		},
		{
			name:    "dismissed: kept, never suggested",
			in:      Inputs{Use: map[string]Use{"cursor": recent}, Dismissed: map[string]bool{"cursor": true}},
			want:    Dismissed,
			source:  "cursor-web",
			command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			kinds:   []EvidenceKind{Turns},
		},
		{
			name: "dismissed but connected anyway: reading wins",
			in: Inputs{Use: map[string]Use{"cursor": recent}, Dismissed: map[string]bool{"cursor": true},
				Sources: []Source{{Tag: "cursor-web", Switched: true, Health: "healthy", LastEventAt: now.Add(-time.Minute)}}},
			want:   Reading,
			source: "cursor-web",
			kinds:  []EvidenceKind{Turns},
		},
		{
			name: "an always-on source that never read is not a connection",
			in: Inputs{Use: map[string]Use{"cursor": recent}, Sources: []Source{
				{Tag: "cursor-hook", Health: "healthy", LastEventAt: now.Add(-time.Minute)}}},
			want:    NotConnected,
			source:  "cursor-web",
			command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			kinds:   []EvidenceKind{Turns},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = now
			got, ok := find(Classify(tt.in), "cursor")
			if tt.want == "" {
				if ok {
					t.Fatalf("listed as %+v, want not listed", got)
				}
				return
			}
			if !ok {
				t.Fatalf("not listed, want %s", tt.want)
			}
			if got.State != tt.want {
				t.Errorf("state = %s, want %s", got.State, tt.want)
			}
			if tt.source != "" && got.Source != tt.source {
				t.Errorf("source = %q, want %q", got.Source, tt.source)
			}
			switch {
			case tt.command == "" && got.Action != nil:
				t.Errorf("action = %+v, want none", got.Action)
			case tt.command != "" && (got.Action == nil || got.Action.Command != tt.command):
				t.Errorf("action = %+v, want command %q", got.Action, tt.command)
			}
			if got.Problem != tt.problem {
				t.Errorf("problem = %q, want %q", got.Problem, tt.problem)
			}
			var kinds []EvidenceKind
			for _, e := range got.Evidence {
				kinds = append(kinds, e.Kind)
			}
			if !reflect.DeepEqual(kinds, tt.kinds) {
				t.Errorf("evidence kinds = %v, want %v", kinds, tt.kinds)
			}
		})
	}
}

// The action carries everything a surface needs to say it: the command,
// the credential in plain words, where to find it, the docs, and how to
// stop being told.
func TestNotConnectedCarriesTheWholeAction(t *testing.T) {
	got, ok := find(Classify(Inputs{Now: now, Use: map[string]Use{"cursor": {Turns: 41, LastAt: now.Add(-2 * time.Hour)}}}), "cursor")
	if !ok || got.Action == nil {
		t.Fatalf("got %+v", got)
	}
	want := Connection{
		Provider: "cursor", Display: "Cursor", State: NotConnected,
		Summary:  "Cursor — in use, plan not read",
		Evidence: []Evidence{{Kind: Turns, Detail: "41 turns in the last 7 days", Turns: 41, At: now.Add(-2 * time.Hour)}},
		Source:   "cursor-web",
		Action: &Action{
			Source:  "cursor-web",
			Command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor",
			Needs:   "your cursor.com browser session (the WorkosCursorSessionToken cookie)",
			Where:   "signed in at cursor.com: developer tools → Application → Cookies → WorkosCursorSessionToken",
			Docs:    "https://github.com/klarlabs-studio/tokenops/blob/main/docs/reference/cli.md#connect-a-tool-tokenops-found",
			Dismiss: "tokenops vendor-usage dismiss cursor",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v\naction %+v", got, want, *got.Action)
	}
}

// Every provider in the registry is classified, not just Cursor: one with
// an account reader, one read with the vendor's CLI by itself, one with
// no plan reader at all.
func TestClassifyCoversTheRegistry(t *testing.T) {
	used := Use{Turns: 5, LastAt: now.Add(-time.Hour)}
	got := Classify(Inputs{Now: now, Use: map[string]Use{
		"openrouter": used, // account reader with a key: setup
		"coderabbit": used, // its CLI reads by itself: nothing to do
		"cerebras":   used, // in the catalog only: nothing to connect
		"anthropic":  used, // the status line
	}})
	states := map[string]State{}
	for _, c := range got {
		states[c.Provider] = c.State
	}
	want := map[string]State{"openrouter": NotConnected, "anthropic": NotConnected}
	if !reflect.DeepEqual(states, want) {
		t.Errorf("states = %v, want %v", states, want)
	}
	if c, _ := find(got, "openrouter"); c.Action == nil || c.Action.Command != "tokenops vendor-usage setup openrouter" {
		t.Errorf("openrouter action = %+v", c.Action)
	}
}

// Ranked so a surface showing only the first few shows what matters: what
// fails, then what is in use and not read, busiest first.
func TestClassifyOrder(t *testing.T) {
	got := Classify(Inputs{Now: now,
		Use: map[string]Use{
			"openrouter": {Turns: 5, LastAt: now.Add(-time.Hour)},
			"cursor":     {Turns: 90, LastAt: now.Add(-time.Hour)},
			"github":     {Turns: 7, LastAt: now.Add(-time.Hour)},
		},
		Installed: map[string][]string{"factory": {"droid on PATH"}},
		Sources:   []Source{{Tag: "github-copilot", Switched: true, Health: "failing", LastError: "refused"}},
	})
	order := make([]string, 0, len(got))
	for _, c := range got {
		order = append(order, c.Provider+":"+string(c.State))
	}
	want := []string{"github:failing", "cursor:not_connected", "openrouter:not_connected", "factory:not_connected"}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("order = %v, want %v", order, want)
	}
	if d := Detected(got); len(d) != 3 || d[0].Provider != "cursor" {
		t.Errorf("Detected = %v", d)
	}
}

func find(cs []Connection, provider string) (Connection, bool) {
	for _, c := range cs {
		if c.Provider == provider {
			return c, true
		}
	}
	return Connection{}, false
}

// The Grok app on a Mac is Grok in use (issue #1093). Its own sign-in is
// not readable, and the Grok CLI's token is not something its operator
// has, so the hint is the grok.com browser session; once the CLI's
// sign-in is on the machine, the CLI's token is offered first again.
func TestGrokDesktopAppIsSuggested(t *testing.T) {
	app := map[string][]string{"grok": {"/Applications/Grok.app"}}
	tests := []struct {
		name                 string
		in                   Inputs
		listed               bool
		source, needs, where string
	}{
		{
			name: "app installed, no CLI sign-in: the grok.com session", listed: true,
			in:     Inputs{Installed: app},
			source: "grok-web", needs: "your browser session on grok.com", where: "sign in there in your browser first",
		},
		{
			// The CLI's directory without its sign-in file is no sign-in.
			name: "~/.grok without auth.json: the grok.com session", listed: true,
			in:     Inputs{Installed: map[string][]string{"grok": {"~/.grok"}}},
			source: "grok-web", needs: "your browser session on grok.com", where: "sign in there in your browser first",
		},
		{
			// A token held in GROK_OAUTH_TOKEN, with no auth.json, is still
			// a way in, said beside the browser session.
			name: "app installed, no CLI sign-in: the token variable is still offered", listed: true,
			in:     Inputs{Installed: app},
			source: "grok-web", needs: "your browser session on grok.com", where: "or set GROK_OAUTH_TOKEN where your harness runs",
		},
		{
			name: "app installed and the CLI signed in: the CLI's token", listed: true,
			in:     Inputs{Installed: app, SignIns: map[string]bool{"grok": true}},
			source: "grok-account", needs: "the Grok CLI's sign-in token",
		},
		{name: "no app, no use: not listed", in: Inputs{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = now
			got, ok := find(Classify(tt.in), "grok")
			if !tt.listed {
				if ok {
					t.Fatalf("listed as %+v, want not listed", got)
				}
				return
			}
			if !ok || got.State != NotConnected || got.Action == nil {
				t.Fatalf("got %+v (listed %v), want not connected with an action", got, ok)
			}
			a := got.Action
			if a.Source != tt.source || a.Command != "tokenops vendor-usage setup grok" ||
				!strings.Contains(a.Needs, tt.needs) || !strings.Contains(a.Where, tt.where) || a.Grant {
				t.Errorf("action = %+v, want source %s, setup grok, needs ~%q, where ~%q", a, tt.source, tt.needs, tt.where)
			}
			if got.Summary != "Grok — installed, plan not read" {
				t.Errorf("summary = %q", got.Summary)
			}
			if d := Detected([]Connection{got}); len(d) != 1 {
				t.Errorf("Detected = %v, want Grok under Also in use", d)
			}
		})
	}
}

// Grok Bot on a Mac is the operator's Cursor account in use (#1093): it is
// said as Grok Bot, with the account its usage is read from and the
// command that connects that account.
func TestGrokBotIsSuggestedAsItsCursorAccount(t *testing.T) {
	bot := map[string][]string{"cursor": {"/Applications/Grok Bot.app"}}
	tests := []struct {
		name            string
		in              Inputs
		source, command string
	}{
		{name: "Grok Bot only: the cursor.com session", in: Inputs{Installed: bot},
			source: "cursor-web", command: "TOKENOPS_CURSOR_COOKIE=… tokenops vendor-usage enable cursor"},
		{name: "Cursor's sign-in on the machine too: the app login",
			in:     Inputs{Installed: bot, SignIns: map[string]bool{"cursor": true}},
			source: "cursor-app", command: "tokenops vendor-usage setup cursor --use-app-login"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = now
			got, ok := find(Classify(tt.in), "cursor")
			if !ok || got.State != NotConnected || got.Action == nil {
				t.Fatalf("got %+v (listed %v), want not connected with an action", got, ok)
			}
			if got.Display != "Grok Bot (Cursor account)" || got.Summary != "Grok Bot (Cursor account) — installed, plan not read" {
				t.Errorf("display %q, summary %q", got.Display, got.Summary)
			}
			if got.Action.Source != tt.source || got.Action.Command != tt.command {
				t.Errorf("action = %+v, want %s: %q", got.Action, tt.source, tt.command)
			}
		})
	}
}

// A Cursor user who also has Grok Bot keeps their plan's name: the label
// is for a machine where Grok Bot or Grok Build is all that was found.
func TestGrokBotBesideCursorIsCursor(t *testing.T) {
	in := Inputs{Now: now,
		Installed: map[string][]string{"cursor": {"/Applications/Cursor.app", "/Applications/Grok Bot.app", "~/.cursor"}},
		Sources:   []Source{{Tag: "cursor-web", Switched: true, Health: "healthy", LastEventAt: now.Add(-time.Minute)}}}
	got, ok := find(Classify(in), "cursor")
	if !ok || got.State != Reading {
		t.Fatalf("got %+v (listed %v), want reading", got, ok)
	}
	if got.Display != "Cursor" || got.Summary != "Cursor — plan read" {
		t.Errorf("display %q, summary %q; want Cursor", got.Display, got.Summary)
	}
	// Grok Bot alone, read: said as Grok Bot in every state.
	in.Installed = map[string][]string{"cursor": {"/Applications/Grok Bot.app"}}
	if got, _ := find(Classify(in), "cursor"); got.Summary != "Grok Bot (Cursor account) — plan read" {
		t.Errorf("summary %q, want Grok Bot (Cursor account) — plan read", got.Summary)
	}
}
