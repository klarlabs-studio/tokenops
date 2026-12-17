package browsercookie

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writePlist writes an Info.plist holding CFBundleShortVersionString, as
// an application or framework bundle carries it.
func writePlist(t *testing.T, path, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>test.bundle</string>
	<key>CFBundleShortVersionString</key>
	<string>` + version + `</string>
	<key>CFBundleVersion</key>
	<string>1</string>
</dict>
</plist>
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// framework lays out a Chromium framework the way the browsers ship it:
// Versions/<version>/Resources/Info.plist, with Versions/Current linking to
// it, or only Versions/A as Arc's ArcCore has it.
func framework(t *testing.T, app, name, dir, version string) {
	t.Helper()
	versions := filepath.Join(app, "Contents", "Frameworks", name, "Versions")
	writePlist(t, filepath.Join(versions, dir, "Resources", "Info.plist"), version)
	if dir != "A" {
		if err := os.Symlink(dir, filepath.Join(versions, "Current")); err != nil {
			t.Fatal(err)
		}
	}
}

// installed returns the named known browser with its application bundle
// under a temporary directory instead of /Applications.
func installed(t *testing.T, name string) Browser {
	t.Helper()
	for _, b := range known {
		if b.Name == name {
			b.app = filepath.Join(t.TempDir(), filepath.Base(b.app))
			return b
		}
	}
	t.Fatalf("no known browser %q", name)
	return Browser{}
}

const (
	macChrome = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) "
)

// Cloudflare binds cf_clearance to the User-Agent it was issued to, so the
// agent sent with it has to be the one that browser sends: its Chromium
// engine's major version, not the app's own version scheme (#1099).
func TestUserAgentMatchesTheBrowser(t *testing.T) {
	for _, tc := range []struct {
		name    string
		appVer  string
		layout  func(t *testing.T, app string)
		want    string
		notWant string
	}{
		{
			name: "Chrome", appVer: "159.0.8154.108",
			layout: func(t *testing.T, app string) {
				framework(t, app, "Google Chrome Framework.framework", "159.0.8154.108", "159.0.8154.108")
			},
			want: macChrome + "Chrome/159.0.0.0 Safari/537.36",
		},
		{
			// Arc's own version is 1.x; its engine is ArcCore, whose
			// version is the Chromium one. Chrome/1.0.0.0 is what Arc
			// was sent as before.
			name: "Arc", appVer: "1.177.0",
			layout: func(t *testing.T, app string) {
				framework(t, app, "ArcCore.framework", "A", "159.0.8154.59")
			},
			want: macChrome + "Chrome/159.0.0.0 Safari/537.36", notWant: "Chrome/1.",
		},
		{
			// Brave's versions lead with the Chromium major.
			name: "Brave", appVer: "1.96.60",
			layout: func(t *testing.T, app string) {
				framework(t, app, "Brave Browser Framework.framework", "154.1.96.60", "154.1.96.60")
			},
			want: macChrome + "Chrome/154.0.0.0 Safari/537.36",
		},
		{
			// Edge adds its own token, which Cloudflare sees as part of
			// the agent the clearance is bound to.
			name: "Edge", appVer: "143.0.3650.66",
			layout: func(t *testing.T, app string) {
				framework(t, app, "Microsoft Edge Framework.framework", "143.0.3650.66", "143.0.3650.66")
			},
			want: macChrome + "Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0",
		},
		{
			name: "Chromium", appVer: "150.0.7000.1",
			layout: func(t *testing.T, app string) {
				framework(t, app, "Chromium Framework.framework", "150.0.7000.1", "150.0.7000.1")
			},
			want: macChrome + "Chrome/150.0.0.0 Safari/537.36",
		},
		{
			// Firefox sent no agent at all, so the client fell back to a
			// Chrome one beside a Firefox clearance.
			name: "Firefox", appVer: "161.0.1",
			layout: func(*testing.T, string) {},
			want:   "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:161.0) Gecko/20100101 Firefox/161.0",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := installed(t, tc.name)
			writePlist(t, filepath.Join(b.app, "Contents", "Info.plist"), tc.appVer)
			tc.layout(t, b.app)
			got, err := b.UserAgent()
			if err != nil {
				t.Fatalf("UserAgent: %v", err)
			}
			if got != tc.want {
				t.Errorf("UserAgent =\n  %q\nwant\n  %q", got, tc.want)
			}
			if tc.notWant != "" && strings.Contains(got, tc.notWant) {
				t.Errorf("UserAgent %q carries the app's own version %q", got, tc.notWant)
			}
		})
	}
}

// A browser whose agent cannot be told says so, naming the browser,
// rather than returning an agent that Cloudflare would refuse the
// clearance under.
func TestUserAgentRefusesToGuess(t *testing.T) {
	for _, tc := range []struct {
		name   string
		layout func(t *testing.T, b Browser)
	}{
		{name: "Arc", layout: func(t *testing.T, b Browser) {
			// The app is there, its engine is not: the app's version
			// alone is no Chromium version.
			writePlist(t, filepath.Join(b.app, "Contents", "Info.plist"), "1.177.0")
		}},
		{name: "Chrome", layout: func(*testing.T, Browser) {}},
		{name: "Firefox", layout: func(*testing.T, Browser) {}},
		{name: "Edge", layout: func(t *testing.T, b Browser) {
			framework(t, b.app, "Microsoft Edge Framework.framework", "x", "not-a-version")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := installed(t, tc.name)
			tc.layout(t, b)
			got, err := b.UserAgent()
			if !errors.Is(err, ErrUnknownUserAgent) {
				t.Fatalf("UserAgent = %q, %v; want ErrUnknownUserAgent", got, err)
			}
			if got != "" {
				t.Errorf("UserAgent returned %q beside its error", got)
			}
			if !strings.Contains(err.Error(), tc.name) {
				t.Errorf("error %q does not name %s", err, tc.name)
			}
		})
	}
}
