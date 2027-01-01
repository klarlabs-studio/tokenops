package releasecheck

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func clearProxies(t *testing.T) {
	t.Helper()
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "no_proxy", "all_proxy"} {
		t.Setenv(key, "")
	}
}

func reply(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}
}

func TestCheckCachesByVersionWithOneDailyRequest(t *testing.T) {
	clearProxies(t)
	home := t.TempDir()
	var calls int
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != http.MethodGet || req.URL.String() != "https://api.github.com/repos/klarlabs-studio/tokenops/releases/latest" || req.Body != nil {
			t.Errorf("unexpected request: %s %s", req.Method, req.URL)
		}
		if req.Header.Get("User-Agent") != "tokenops" || len(req.Header) != 2 {
			t.Errorf("unexpected request headers: %v", req.Header)
		}
		return reply(http.StatusOK, `{"tag_name":"v1.10.0","body":"security fix"}`), nil
	})
	for _, tc := range []struct {
		current string
		want    Result
	}{
		{"v1.9.9", Result{Status: Available, Latest: "1.10.0"}},
		{"1.9.9", Result{Status: Available, Latest: "1.10.0"}},
		{"1.10.0", Result{Status: NotChecked}},
	} {
		if got := Check(t.Context(), home, tc.current, transport); got != tc.want {
			t.Errorf("version %s: got %+v, want %+v", tc.current, got, tc.want)
		}
	}
	if calls != 1 {
		t.Fatalf("requests = %d, want 1", calls)
	}
	seedCache(t, home, cache{Attempted: time.Now().Add(-interval), Version: "1.9.9", Latest: "1.10.0"})
	if got := Check(t.Context(), home, "1.10.0", transport); got.Status != UpToDate || calls != 2 {
		t.Fatalf("after a day: got %+v and %d requests", got, calls)
	}
}

func TestCheckSkipsDevelopmentAndPrereleaseBuilds(t *testing.T) {
	clearProxies(t)
	home := t.TempDir()
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("made a request for a non-release build")
		return nil, errors.New("unexpected request")
	})
	for _, current := range []string{"dev", "(devel)", "1.2.3+dirty", "v1.2.3-0.20261201000000-0123456789ab", "1.2.3-4-g0123456", "1.2.3-next", "1.2.3-rc.2"} {
		if got := Check(t.Context(), home, current, transport); got.Status != NotChecked {
			t.Errorf("version %s: %+v", current, got)
		}
	}
	if _, err := os.Stat(filepath.Join(home, cacheDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("non-release check created cache directory: %v", err)
	}
}

func TestCheckFailuresAreQuietAndCountTowardDailyLimit(t *testing.T) {
	clearProxies(t)
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"offline", 0, ""},
		{"unavailable", http.StatusServiceUnavailable, `{"tag_name":"v2.0.0"}`},
		{"malformed", http.StatusOK, `{"tag_name":"v2.0.0"} extra`},
		{"oversized", http.StatusOK, `{"tag_name":"v2.0.0"}` + strings.Repeat(" ", maxReply)},
		{"terminal escape", http.StatusOK, `{"tag_name":"v2.0.0\u001b[0m"}`},
		{"newline", http.StatusOK, `{"tag_name":"v2.0.0\n"}`},
		{"noncanonical", http.StatusOK, `{"tag_name":"v02.0.0"}`},
		{"draft", http.StatusOK, `{"tag_name":"v2.0.0","draft":true}`},
		{"prerelease", http.StatusOK, `{"tag_name":"v2.0.0-rc.2"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			seedCache(t, home, cache{Attempted: time.Now().Add(-interval), Version: "1.0.0", Latest: "2.0.0"})
			calls := 0
			transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
				calls++
				if tc.status == 0 {
					return nil, errors.New("offline")
				}
				return reply(tc.status, tc.body), nil
			})
			for range 2 {
				if got := Check(t.Context(), home, "1.0.0", transport); got != (Result{Status: NotChecked}) {
					t.Fatalf("failed check returned %+v", got)
				}
			}
			if calls != 1 {
				t.Errorf("requests = %d, want 1", calls)
			}
		})
	}
}

func TestFetchLimitsSlowReplies(t *testing.T) {
	clearProxies(t)
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		case <-time.After(3 * time.Second):
			t.Error("request had no short deadline")
			return nil, errors.New("too slow")
		}
	})
	if got := fetch(t.Context(), transport); got != "" {
		t.Fatalf("slow release = %q", got)
	}
}

func TestFetchRedirectsStayAtPublicReleaseSource(t *testing.T) {
	clearProxies(t)
	for _, tc := range []struct {
		location string
		want     string
	}{
		{"https://api.github.com/repositories/123/releases/latest", "2.0.0"},
		{"http://api.github.com/repositories/123/releases/latest", ""},
		{"https://example.invalid/repositories/123/releases/latest", ""},
		{"https://api.github.com/repos/example/example/releases/latest", ""},
		{"https://api.github.com/repos/klarlabs-studio/tokenops/releases/assets/123", ""},
		{"https://user@api.github.com/repositories/123/releases/latest", ""},
	} {
		t.Run(tc.location, func(t *testing.T) {
			calls := 0
			transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					resp := reply(http.StatusMovedPermanently, "")
					resp.Header.Set("Location", tc.location)
					return resp, nil
				}
				if tc.want == "" || req.URL.String() != tc.location || req.Header.Get("Referer") != "" {
					t.Errorf("unexpected redirect: %s, headers %v", req.URL, req.Header)
				}
				return reply(http.StatusOK, `{"tag_name":"v2.0.0"}`), nil
			})
			if got := fetch(t.Context(), transport); got != tc.want {
				t.Errorf("release = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCacheRejectsDamagedAndFutureEntries(t *testing.T) {
	clearProxies(t)
	for _, tc := range []struct {
		name string
		body string
	}{
		{"damaged", `{"version":"1.0.0"`},
		{"future", `{"attempted":"2999-01-01T00:00:00Z","version":"1.0.0","latest":"2.0.0"}`},
		{"unsafe version", `{"attempted":"` + time.Now().Format(time.RFC3339) + `","version":"1.0.0","latest":"2.0.0\r"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			writeFixture(t, home, []byte(tc.body))
			calls := 0
			transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
				calls++
				return nil, errors.New("offline")
			})
			if got := Check(t.Context(), home, "1.0.0", transport); got.Status != NotChecked || calls != 1 {
				t.Fatalf("invalid cache returned %+v after %d requests", got, calls)
			}
		})
	}
}

func TestCacheDoesNotFollowLinks(t *testing.T) {
	clearProxies(t)
	for _, name := range []string{cacheDir, lockName, cacheName} {
		t.Run(name, func(t *testing.T) {
			home, target := t.TempDir(), t.TempDir()
			seedCache(t, target, cache{Attempted: time.Now(), Version: "1.0.0", Latest: "2.0.0"})
			dataPath := filepath.Join(target, cacheDir, cacheName)
			before, err := os.ReadFile(dataPath)
			if err != nil {
				t.Fatal(err)
			}
			link, dest := filepath.Join(home, cacheDir), filepath.Join(target, cacheDir)
			if name != cacheDir {
				if err := os.Mkdir(link, 0o700); err != nil {
					t.Fatal(err)
				}
				link = filepath.Join(link, name)
				dest = dataPath
			}
			if err := os.Symlink(dest, link); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
			transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
				if name != cacheName {
					t.Errorf("request made through linked %s", name)
				}
				return nil, errors.New("offline")
			})
			if got := Check(t.Context(), home, "1.0.0", transport); got.Status != NotChecked {
				t.Fatalf("used linked cache: %+v", got)
			}
			if after, err := os.ReadFile(dataPath); err != nil || string(after) != string(before) {
				t.Fatalf("link target changed: %q, %v", after, err)
			}
		})
	}
}

func TestConcurrentChecksMakeOneRequest(t *testing.T) {
	clearProxies(t)
	home := t.TempDir()
	var calls atomic.Int32
	transport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls.Add(1)
		return reply(http.StatusOK, `{"tag_name":"v2.0.0"}`), nil
	})
	var workers sync.WaitGroup
	for range 8 {
		workers.Go(func() {
			if got := Check(t.Context(), home, "1.0.0", transport); got.Status != Available {
				t.Errorf("concurrent check: %+v", got)
			}
		})
	}
	workers.Wait()
	if got := calls.Load(); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
	for _, name := range []string{cacheName, lockName} {
		info, err := os.Stat(filepath.Join(home, cacheDir, name))
		if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
			t.Errorf("%s is not private: %v, %v", name, info, err)
		}
	}
}

func seedCache(t *testing.T, home string, c cache) {
	t.Helper()
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, home, b)
}

func writeFixture(t *testing.T, home string, data []byte) {
	t.Helper()
	dir := filepath.Join(home, cacheDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, cacheName), data, 0o600); err != nil {
		t.Fatal(err)
	}
}
