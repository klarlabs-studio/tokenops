package releasecheck

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"runtime"
	"time"

	"go.klarlabs.de/tokenops/internal/infra/filelock"
)

const (
	cacheDir  = ".tokenops"
	cacheName = "release-check.json"
	lockName  = "release-check.lock"
)

type cache struct {
	Attempted time.Time `json:"attempted"`
	Version   string    `json:"version"`
	Latest    string    `json:"latest,omitempty"`
}

func openCache(home string) (*os.Root, error) {
	parent, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	defer func() { _ = parent.Close() }()
	if err := parent.Mkdir(cacheDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := parent.Lstat(cacheDir)
	if err != nil || !info.IsDir() || (runtime.GOOS != "windows" && info.Mode().Perm()&0o022 != 0) {
		return nil, fs.ErrPermission
	}
	root, err := parent.OpenRoot(cacheDir)
	if err != nil {
		return nil, err
	}
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		_ = root.Close()
		return nil, fs.ErrPermission
	}
	return root, nil
}

func lockCache(root *os.Root) (func(), error) {
	f, _, err := openCacheFile(root, lockName, os.O_RDWR)
	if errors.Is(err, fs.ErrNotExist) {
		f, err = root.OpenFile(lockName, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			f, _, err = openCacheFile(root, lockName, os.O_RDWR)
		}
	}
	if err != nil {
		return nil, err
	}
	unlock, err := filelock.Lock(f)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		unlock()
		_ = f.Close()
	}, nil
}

func openCacheFile(root *os.Root, name string, flags int) (*os.File, os.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		return nil, nil, fs.ErrPermission
	}
	f, err := openExisting(root, name, flags)
	if err != nil {
		return nil, nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		_ = f.Close()
		return nil, nil, fs.ErrPermission
	}
	return f, opened, nil
}

func readCache(root *os.Root, now time.Time) cache {
	f, info, err := openCacheFile(root, cacheName, os.O_RDONLY)
	if err != nil {
		return cache{}
	}
	defer func() { _ = f.Close() }()
	const limit = 1024
	if info.ModTime().After(now) {
		return cache{}
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	var c cache
	if err != nil || len(b) > limit || json.Unmarshal(b, &c) != nil ||
		c.Attempted.IsZero() || c.Attempted.After(now) || c.Version == "" || stableVersion(c.Version) != c.Version ||
		(c.Latest != "" && stableVersion(c.Latest) != c.Latest) {
		return cache{}
	}
	return c
}

// The lock covers both writes and the request. Reuse one temporary name so
// a process killed before the rename leaves at most one file to remove.
func writeCache(root *os.Root, c cache) bool {
	const tmp = cacheName + ".tmp"
	if err := root.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	defer func() { _ = root.Remove(tmp) }()
	writeErr := json.NewEncoder(f).Encode(c)
	closeErr := f.Close()
	return writeErr == nil && closeErr == nil && root.Rename(tmp, cacheName) == nil
}
