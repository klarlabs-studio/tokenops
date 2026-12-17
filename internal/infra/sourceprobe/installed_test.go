package sourceprobe

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The probes find a tool by its app bundle, its directory under the home
// or XDG roots, or its CLI on PATH; nothing outside the temp machine is
// looked at, and nothing found is a file's contents.
func TestInstalledTools(t *testing.T) {
	home := isolateHome(t)
	apps := t.TempDir()
	xdgData := t.TempDir()
	t.Setenv("XDG_DATA_HOME", xdgData)
	mkdir := func(p string) {
		t.Helper()
		if err := os.MkdirAll(p, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	mkdir(filepath.Join(apps, "Cursor.app", "Contents"))
	mkdir(filepath.Join(home, ".cursor"))
	mkdir(filepath.Join(home, ".config", "github-copilot"))
	mkdir(filepath.Join(xdgData, "kilo"))
	// A file where a directory is looked for is not the tool.
	if err := os.WriteFile(filepath.Join(home, ".factory"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	onPath := map[string]bool{"cursor-agent": true, "amp": true}
	m := Machine{Home: home, Getenv: os.Getenv, AppDirs: []string{apps},
		LookPath: func(name string) (string, error) {
			if onPath[name] {
				return "/opt/bin/" + name, nil
			}
			return "", errors.New("not found")
		}}
	got := InstalledTools(m)
	want := map[string][]string{
		"cursor": {filepath.Join(apps, "Cursor.app"), "~/.cursor", "cursor-agent on PATH"},
		"github": {"~/.config/github-copilot"},
		"amp":    {"amp on PATH"},
		"kilo":   {filepath.Join(xdgData, "kilo")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("InstalledTools = %v\nwant %v", got, want)
	}
}

// With no home known, only binaries are looked for, and nothing is
// resolved against the process's working directory.
func TestInstalledToolsWithoutHome(t *testing.T) {
	isolateHome(t)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_DATA_HOME", "")
	got := InstalledTools(Machine{LookPath: func(string) (string, error) { return "", errors.New("no") }})
	if len(got) != 0 {
		t.Errorf("InstalledTools = %v, want nothing", got)
	}
}

// The Grok app on a Mac (an App Store install of xAI's app, bundle
// ai.x.GrokApp, lands in /Applications as Grok.app) is Grok on this
// machine, as the Grok CLI's ~/.grok is; with neither, Grok is not found
// (issue #1093).
func TestInstalledGrokDesktopApp(t *testing.T) {
	tests := []struct {
		name string
		app  bool
		want []string
	}{
		{name: "app present", app: true, want: []string{"Grok.app"}},
		{name: "app absent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := isolateHome(t)
			apps := t.TempDir()
			if tt.app {
				if err := os.MkdirAll(filepath.Join(apps, "Grok.app", "Contents"), 0o750); err != nil {
					t.Fatal(err)
				}
			}
			m := Machine{Home: home, Getenv: os.Getenv, AppDirs: []string{apps},
				LookPath: func(string) (string, error) { return "", errors.New("not found") }}
			var want []string
			for _, w := range tt.want {
				want = append(want, filepath.Join(apps, w))
			}
			if got := InstalledTools(m)["grok"]; !reflect.DeepEqual(got, want) {
				t.Errorf("InstalledTools[grok] = %v, want %v", got, want)
			}
		})
	}
}

// Grok Build.app (Cursor renamed) and Grok Bot.app are Cursor's: both
// sign in with the cursor.com account Cursor's readers read (#1093).
func TestInstalledGrokBotAndGrokBuild(t *testing.T) {
	tests := []struct {
		name string
		apps []string
	}{
		{name: "Grok Bot", apps: []string{"Grok Bot.app"}},
		{name: "Grok Build and Grok Bot", apps: []string{"Grok Build.app", "Grok Bot.app"}},
		{name: "neither"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := isolateHome(t)
			dir := t.TempDir()
			var want []string
			for _, a := range tt.apps {
				if err := os.MkdirAll(filepath.Join(dir, a, "Contents"), 0o750); err != nil {
					t.Fatal(err)
				}
				want = append(want, filepath.Join(dir, a))
			}
			m := Machine{Home: home, Getenv: os.Getenv, AppDirs: []string{dir},
				LookPath: func(string) (string, error) { return "", errors.New("not found") }}
			got := InstalledTools(m)
			if !reflect.DeepEqual(got["cursor"], want) {
				t.Errorf("InstalledTools[cursor] = %v, want %v", got["cursor"], want)
			}
			if len(got["grok"]) != 0 {
				t.Errorf("InstalledTools[grok] = %v, want nothing: Grok Bot is not a grok.com account", got["grok"])
			}
		})
	}
}

// The Grok CLI's directory is Grok on the machine, but its sign-in is
// only auth.json: ~/.grok alone is no sign-in, so the hint is grok.com.
func TestGrokDirWithoutAuthIsNoSignIn(t *testing.T) {
	for _, withAuth := range []bool{false, true} {
		home := isolateHome(t)
		t.Setenv("GROK_HOME", "")
		if err := os.MkdirAll(filepath.Join(home, ".grok"), 0o700); err != nil {
			t.Fatal(err)
		}
		if withAuth {
			if err := os.WriteFile(filepath.Join(home, ".grok", "auth.json"), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		m := Machine{Home: home, Getenv: os.Getenv}
		if got := InstalledTools(m)["grok"]; !reflect.DeepEqual(got, []string{"~/.grok"}) {
			t.Errorf("auth.json %v: InstalledTools[grok] = %v, want ~/.grok", withAuth, got)
		}
		if got := SignIns(m)["grok"]; got != withAuth {
			t.Errorf("auth.json %v: SignIns[grok] = %v", withAuth, got)
		}
	}
}
