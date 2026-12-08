package versionskew

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"go.klarlabs.de/tokenops/internal/tempfile"
)

// FileGuard keeps the last automatic attempt in a small JSON file.
type FileGuard struct {
	Path string
}

// DefaultGuard is the guard under the operator's ~/.tokenops.
func DefaultGuard() (FileGuard, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return FileGuard{}, fmt.Errorf("home directory: %w", err)
	}
	return FileGuard{Path: filepath.Join(home, ".tokenops", "reconcile.json")}, nil
}

// Last returns the recorded attempt; ok is false when there is none.
func (g FileGuard) Last() (Attempt, bool, error) {
	b, err := os.ReadFile(g.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return Attempt{}, false, nil
	}
	if err != nil {
		return Attempt{}, false, err
	}
	var a Attempt
	if err := json.Unmarshal(b, &a); err != nil {
		return Attempt{}, false, fmt.Errorf("read %s: %w", g.Path, err)
	}
	return a, true, nil
}

// Record replaces the recorded attempt, atomically.
func (g FileGuard) Record(a Attempt) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(g.Path), 0o700); err != nil {
		return err
	}
	tmp, err := tempfile.Create(filepath.Dir(g.Path), ".reconcile-*.json")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), g.Path)
}
