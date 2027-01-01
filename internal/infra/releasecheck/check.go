// Package releasecheck checks the public TokenOps release page for updates.
package releasecheck

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.klarlabs.de/tokenops/internal/version"
)

const (
	releaseHost = "api.github.com"
	releasePath = "/repos/klarlabs-studio/tokenops/releases/latest"
	releaseURL  = "https://" + releaseHost + releasePath
	interval    = 24 * time.Hour
	timeout     = time.Second
	maxReply    = 1 << 20
)

// States reported by the version command.
const (
	NotChecked = "not_checked"
	Available  = "update_available"
	UpToDate   = "up_to_date"
)

// Result describes the newest known release for this build.
type Result struct {
	Status string `json:"status"`
	Latest string `json:"latest,omitempty"`
}

// Check reports a newer stable release, if known. A nil transport uses the
// standard proxy settings. Only an interactive command should call Check.
func Check(ctx context.Context, home, current string, transport http.RoundTripper) Result {
	unchecked := Result{Status: NotChecked}
	current = stableVersion(current)
	if current == "" || ctx.Err() != nil {
		return unchecked
	}
	root, err := openCache(home)
	if err != nil {
		return unchecked
	}
	defer func() { _ = root.Close() }()
	unlock, err := lockCache(root)
	if err != nil {
		return unchecked
	}
	defer unlock()

	now := time.Now()
	c := readCache(root, now)
	if now.Sub(c.Attempted) >= interval {
		// Record the attempt first, so even failures or interrupted requests
		// count toward the daily limit.
		c = cache{Attempted: now, Version: current}
		if !writeCache(root, c) {
			return unchecked
		}
		c.Latest = fetch(ctx, transport)
		if c.Latest != "" {
			writeCache(root, c)
		}
	}
	if c.Version != current || c.Latest == "" {
		return unchecked
	}
	cmp, ok := version.Compare(c.Latest, current)
	if !ok {
		return unchecked
	}
	if cmp > 0 {
		return Result{Status: Available, Latest: c.Latest}
	}
	return Result{Status: UpToDate, Latest: c.Latest}
}

var stableTag = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func stableVersion(tag string) string {
	if len(tag) > 64 || !stableTag.MatchString(tag) {
		return ""
	}
	if _, ok := version.Compare(tag, tag); !ok {
		return ""
	}
	return strings.TrimPrefix(tag, "v")
}

func fetch(ctx context.Context, transport http.RoundTripper) string {
	if transport == nil {
		t := &http.Transport{
			Proxy:                  http.ProxyFromEnvironment,
			DisableKeepAlives:      true,
			MaxResponseHeaderBytes: 64 << 10,
		}
		transport = t
	}
	client := &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: checkRedirect}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "tokenops")
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReply+1))
	if err != nil || len(data) > maxReply {
		return ""
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if json.Unmarshal(data, &release) != nil || release.Draft || release.Prerelease {
		return ""
	}
	return stableVersion(release.Tag)
}

// GitHub can redirect a repository path to its repository ID.
var releaseByID = regexp.MustCompile(`^/repositories/[0-9]+/releases/latest$`)

func checkRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) >= 3 || u.Scheme != "https" || u.Host != releaseHost || u.User != nil || u.RawQuery != "" ||
		(u.Path != releasePath && !releaseByID.MatchString(u.Path)) {
		return http.ErrUseLastResponse
	}
	req.Header.Del("Referer")
	return nil
}
