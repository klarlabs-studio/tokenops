package providers

import (
	"strings"
	"testing"
)

// The one action to connect a provider's plan, for the kinds of source the
// registry has: a bespoke source's own, an account reader's derived from
// its credential, a plan before an organisation's spend, nothing for a
// plan read by itself.
func TestConnectAction(t *testing.T) {
	tests := []struct {
		provider, source, command, needs string
		none                             bool
		// grant is an app-login grant a surface can ask for in place.
		grant bool
	}{
		{provider: "cursor", source: "cursor-app", command: "tokenops vendor-usage setup cursor --use-app-login", needs: "Cursor's own sign-in", grant: true},
		{provider: "anthropic", source: "claude-code-statusline", command: "tokenops statusline install", needs: "nothing secret"},
		{provider: "github", source: "github-copilot", command: "tokenops vendor-usage enable github-copilot", needs: "nothing to paste"},
		{provider: "fireworks", source: "fireworks-usage", command: "tokenops vendor-usage enable fireworks", needs: "Fireworks key"},
		{provider: "openrouter", source: "openrouter-account", command: "tokenops vendor-usage setup openrouter", needs: "an API key from OpenRouter"},
		{provider: "perplexity", source: "perplexity-account", command: "tokenops vendor-usage setup perplexity", needs: "browser session"},
		{provider: "stepfun", source: "stepfun-account", command: "tokenops vendor-usage setup stepfun", needs: "username and password"},
		{provider: "antigravity", source: "antigravity-local", command: "tokenops vendor-usage setup antigravity --use-app-login", needs: "your yes", grant: true},
		{provider: "zed", source: "zed-account", command: "tokenops vendor-usage setup zed", needs: "Keychain"},
		{provider: "bedrock", source: "bedrock-cost-explorer", command: "tokenops vendor-usage setup bedrock", needs: "credentials already on this machine"},
		{provider: "litellm", source: "litellm-account", command: "tokenops vendor-usage setup litellm", needs: "gateway's address"},
		// Amp's CLI reads by itself; the key is what the operator can add.
		// The Gemini app's limits are the plan Google AI Pro has.
		{provider: "gemini", source: "gemini-web", command: "tokenops vendor-usage setup gemini", needs: "gemini.google.com"},
		{provider: "amp", source: "amp-account", command: "tokenops vendor-usage setup amp", needs: "an API key from Amp"},
		// Codex's plan is read by the app server and the rollouts by
		// themselves; the API organisation's admin key is no plan.
		{provider: "openai", none: true},
		{provider: "coderabbit", none: true},
		{provider: "cerebras", none: true},
	}
	for _, tt := range tests {
		t.Run(tt.provider, func(t *testing.T) {
			d, ok := Lookup(tt.provider)
			if !ok {
				t.Fatalf("no provider %q", tt.provider)
			}
			a, ok := d.ConnectAction()
			if tt.none {
				if ok {
					t.Fatalf("ConnectAction = %+v, want none", a)
				}
				return
			}
			if !ok {
				t.Fatal("no action")
			}
			if a.Source != tt.source || a.Command != tt.command || !strings.Contains(a.Needs, tt.needs) || a.Grant != tt.grant {
				t.Errorf("ConnectAction = %+v, want source %s, command %q, needs ~%q", a, tt.source, tt.command, tt.needs)
			}
		})
	}
}

// A presence probe names one path, of a kind the probe can check without
// a prompt: never under ~/Library, where macOS guards app data.
func TestPresenceProbesAreCheap(t *testing.T) {
	for _, d := range All() {
		for _, p := range d.Presence {
			set := 0
			for _, v := range []string{p.App, p.Dir, p.Binary} {
				if v != "" {
					set++
				}
			}
			switch {
			case set != 1:
				t.Errorf("%s: presence %+v sets %d fields, want exactly one", d.ID, p, set)
			case p.App != "" && (!strings.HasSuffix(p.App, ".app") || strings.Contains(p.App, "/")):
				t.Errorf("%s: app %q is a bundle name like Cursor.app", d.ID, p.App)
			case p.Binary != "" && strings.Contains(p.Binary, "/"):
				t.Errorf("%s: binary %q is a name on PATH", d.ID, p.Binary)
			case p.Dir != "" && !strings.HasPrefix(p.Dir, "~/") && !strings.HasPrefix(p.Dir, "$XDG_CONFIG_HOME/") && !strings.HasPrefix(p.Dir, "$XDG_DATA_HOME/"):
				t.Errorf("%s: dir %q starts with ~/, $XDG_CONFIG_HOME/ or $XDG_DATA_HOME/", d.ID, p.Dir)
			case p.Label != "" && p.App == "":
				t.Errorf("%s: presence %+v has a label but is no app", d.ID, p)
			case strings.HasPrefix(p.Dir, "~/Library"):
				t.Errorf("%s: dir %q is under ~/Library, which macOS may guard behind a prompt", d.ID, p.Dir)
			}
		}
		if len(d.Presence) > 0 && d.CatalogOnly != "" {
			t.Errorf("%s: a catalog-only provider has nothing to connect; drop its presence probes", d.ID)
		}
	}
}

// A key only another application's sign-in holds is an API key read with
// that sign-in: the source lists the sign-in it comes from.
func TestKeyFromAppLoginNamesItsSignIn(t *testing.T) {
	for _, d := range All() {
		for _, s := range d.Sources {
			if s.KeyFromAppLogin && (s.Credential != APIKey || len(s.AppLogins) == 0) {
				t.Errorf("%s/%s: KeyFromAppLogin on a %v source with %d app logins, want an API key read with an app login",
					d.ID, s.Tag, s.Credential, len(s.AppLogins))
			}
		}
	}
}

// An app found under another product's name is shown by that name, with
// the account it signs in to (issue #1093): Grok Bot and Grok Build sign
// in with a cursor.com account.
func TestInstalledLabel(t *testing.T) {
	d, ok := Lookup("cursor")
	if !ok {
		t.Fatal("no cursor")
	}
	tests := []struct {
		name  string
		found []string
		want  string
	}{
		{name: "Grok Bot only", found: []string{"/Applications/Grok Bot.app"}, want: "Grok Bot (Cursor account)"},
		{name: "Grok Build under ~/Applications", found: []string{"~/Applications/Grok Build.app"}, want: "Grok Build (Cursor account)"},
		{name: "both", found: []string{"/Applications/Grok Build.app", "/Applications/Grok Bot.app"}, want: "Grok Build and Grok Bot (Cursor account)"},
		{name: "Cursor itself", found: []string{"/Applications/Cursor.app", "cursor-agent on PATH"}},
		// Cursor in use beside Grok Bot is Cursor: the label never renames
		// a Cursor user's plan.
		{name: "Cursor.app and Grok Bot", found: []string{"/Applications/Cursor.app", "/Applications/Grok Bot.app"}},
		{name: "Grok Bot and ~/.cursor", found: []string{"/Applications/Grok Bot.app", "~/.cursor"}},
		{name: "Grok Bot and cursor-agent", found: []string{"/Applications/Grok Bot.app", "cursor-agent on PATH"}},
		{name: "nothing"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := d.InstalledLabel(tt.found)
			if got != tt.want || ok != (tt.want != "") {
				t.Errorf("InstalledLabel(%v) = %q, %v; want %q", tt.found, got, ok, tt.want)
			}
		})
	}
}
