package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// Linux resolves os.Executable through every link, so the path of a
// Homebrew install names one version, which the next upgrade deletes. What
// is written into a unit or a hook is the link Homebrew keeps current.
func TestSettledPathPrefersHomebrewsLink(t *testing.T) {
	mk := func(t *testing.T, path string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	link := func(t *testing.T, target, at string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, at); err != nil {
			t.Fatal(err)
		}
	}
	prefix, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cask := mk(t, filepath.Join(prefix, "Caskroom", "tokenops", "1.0.0", "tokenops"))
	stable := filepath.Join(prefix, "bin", "tokenops")
	link(t, cask, stable)
	cellar := mk(t, filepath.Join(prefix, "Cellar", "tokenops", "1.0.0", "bin", "tokenopsd"))
	stableD := filepath.Join(prefix, "bin", "tokenopsd")
	link(t, cellar, stableD)
	old := mk(t, filepath.Join(prefix, "Caskroom", "tokenops", "0.9.0", "tokenops"))
	other := mk(t, filepath.Join(prefix, "go", "bin", "tokenops"))

	for _, tt := range []struct{ name, in, want string }{
		{"a cask install", cask, stable},
		{"a formula install", cellar, stableD},
		{"the link itself", stable, stable},
		{"a version the link does not point at", old, old},
		{"no Homebrew layout", other, other},
		{"a path that is not there", filepath.Join(prefix, "gone"), filepath.Join(prefix, "gone")},
	} {
		if got := settledPath(tt.in); got != tt.want {
			t.Errorf("%s: settledPath(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}
