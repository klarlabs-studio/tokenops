package browsercookie

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrUnknownUserAgent means TokenOps cannot tell the User-Agent a browser
// sends. Cloudflare refuses a clearance cookie under any agent but the one
// it was issued to, so a caller must not send that browser's clearance
// with a guessed one.
var ErrUnknownUserAgent = errors.New("browsercookie: cannot tell the User-Agent this browser sends")

// agentKind is the shape of the User-Agent a browser sends.
type agentKind int

const (
	// agentChrome is Chrome's reduced agent; Arc, Brave and Chromium send
	// it unchanged.
	agentChrome agentKind = iota
	// agentEdge is Chrome's agent with Edge's own Edg/ token.
	agentEdge
	// agentFirefox is Gecko's agent.
	agentFirefox
)

// macChromePrefix is what every Chromium browser on macOS sends before its
// version: the OS and engine tokens are frozen by User-Agent reduction.
const macChromePrefix = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) "

// UserAgent is the User-Agent this browser sends, so a request carrying
// its clearance cookie can carry the agent Cloudflare bound it to.
//
// A Chromium browser's agent names its Chromium engine, whose version is
// the bundled framework's, not the app's: Arc's app is 1.x while its
// ArcCore engine is Chromium 159. Firefox's names its own version. When
// the version cannot be read, the error wraps ErrUnknownUserAgent and
// names the browser and where it looked.
func (b Browser) UserAgent() (string, error) {
	if b.app == "" {
		return "", fmt.Errorf("%w: %s (no application bundle known)", ErrUnknownUserAgent, b.Name)
	}
	version, where, err := b.engineVersion()
	if err != nil {
		return "", fmt.Errorf("%w: %s: %v", ErrUnknownUserAgent, b.Name, err)
	}
	major, ok := leadingMajor(version)
	if !ok {
		return "", fmt.Errorf("%w: %s: %s gives version %q, not one an agent can be built from", ErrUnknownUserAgent, b.Name, where, version)
	}
	m := strconv.Itoa(major)
	switch b.agent {
	case agentFirefox:
		return "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:" + m + ".0) Gecko/20100101 Firefox/" + m + ".0", nil
	case agentEdge:
		return macChromePrefix + "Chrome/" + m + ".0.0.0 Safari/537.36 Edg/" + m + ".0.0.0", nil
	case agentChrome:
		return macChromePrefix + "Chrome/" + m + ".0.0.0 Safari/537.36", nil
	}
	return "", fmt.Errorf("%w: %s (no agent shape known)", ErrUnknownUserAgent, b.Name)
}

// engineVersion reads the version the browser's agent is built from: the
// Chromium framework's for a Chromium browser, the app's for Firefox. It
// returns the Info.plist it was read from.
func (b Browser) engineVersion() (version, where string, err error) {
	if b.framework == "" {
		where = filepath.Join(b.app, "Contents", "Info.plist")
		version, err = bundleVersion(where)
		return version, where, err
	}
	fw := filepath.Join(b.app, "Contents", "Frameworks", b.framework)
	// Versions/Current is the version the browser runs; Arc's ArcCore has
	// only Versions/A.
	var firstErr error
	for _, dir := range []string{"Current", "A"} {
		where = filepath.Join(fw, "Versions", dir, "Resources", "Info.plist")
		version, err = bundleVersion(where)
		if err == nil {
			return version, where, nil
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	return "", "", firstErr
}

// leadingMajor is the first dotted component of version as a number:
// Chromium's major in "159.0.8154.108" and Brave's "154.1.96.60", and
// Firefox's in "161.0.1".
func leadingMajor(version string) (int, bool) {
	head, _, _ := strings.Cut(strings.TrimSpace(version), ".")
	n, err := strconv.Atoi(head)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// maxPlistBytes bounds an Info.plist read; real ones are a few KiB.
const maxPlistBytes = 1 << 20

// bundleVersion returns CFBundleShortVersionString from a bundle's
// Info.plist. XML plists are read directly; a binary one is converted
// with macOS's plutil, which only exists where such bundles do.
func bundleVersion(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // a browser bundle path from the table in browsercookie.go
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxPlistBytes))
	_ = f.Close()
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	if bytes.HasPrefix(data, []byte("bplist")) {
		data, err = exec.Command("plutil", "-convert", "xml1", "-o", "-", path).Output() //nolint:gosec // fixed argv, bundle path from the table
		if err != nil {
			return "", fmt.Errorf("convert %s: %w", path, err)
		}
	}
	v, err := plistString(data, "CFBundleShortVersionString")
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return v, nil
}

// plistString returns the string value of key in an XML plist's top-level
// dict. Nested dicts are skipped whole, so a key of the same name inside
// one is not mistaken for it.
func plistString(data []byte, key string) (string, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	depth := 0 // dict nesting; the top-level dict is 1
	wantValue := false
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return "", fmt.Errorf("no %s", key)
		}
		if err != nil {
			return "", fmt.Errorf("not a plist: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dict", "array":
				depth++
				wantValue = false
			case "key":
				var k string
				if err := dec.DecodeElement(&k, &t); err != nil {
					return "", fmt.Errorf("not a plist: %w", err)
				}
				wantValue = depth == 1 && k == key
			case "string":
				var v string
				if err := dec.DecodeElement(&v, &t); err != nil {
					return "", fmt.Errorf("not a plist: %w", err)
				}
				if wantValue {
					return strings.TrimSpace(v), nil
				}
			default:
				if wantValue {
					return "", fmt.Errorf("%s is not a string", key)
				}
			}
		case xml.EndElement:
			if t.Name.Local == "dict" || t.Name.Local == "array" {
				depth--
			}
		}
	}
}
