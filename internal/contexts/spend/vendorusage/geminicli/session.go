package geminicli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// maxSessionMetadata bounds reads of the project marker and recording header.
const maxSessionMetadata = 64 << 10

// SessionHead reads the recorded session ID and the checkout path from the
// owning project's .project_root marker. A project slug or hash cannot
// establish a path on its own.
func SessionHead(path string) (id, cwd string, ok bool) {
	dir := projectDir(path)
	if dir == "" {
		return "", "", false
	}
	cwd = recordedProjectRoot(dir)
	if cwd == "" {
		return "", "", false
	}
	if id = recordedSessionID(path); id == "" {
		return "", "", false
	}
	return id, cwd, true
}

func recordedProjectRoot(dir string) string {
	f, err := os.Open(filepath.Join(dir, ".project_root")) //nolint:gosec // Gemini CLI's local project registry marker
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	marker, err := io.ReadAll(io.LimitReader(f, maxSessionMetadata+1))
	if err != nil || len(marker) > maxSessionMetadata {
		return ""
	}
	cwd := strings.TrimRight(string(marker), "\r\n")
	if !filepath.IsAbs(cwd) {
		return ""
	}
	return cwd
}

func recordedSessionID(path string) string {
	f, err := os.Open(path) //nolint:gosec // a Gemini CLI recording under the local data directory
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(io.LimitReader(f, maxSessionMetadata))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return ""
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return ""
		}
		switch key {
		case "sessionId":
			var id string
			if err := d.Decode(&id); err == nil {
				return id
			}
			return ""
		case "messages":
			// In document recordings the message array follows the metadata.
			return ""
		default:
			var field json.RawMessage
			if d.Decode(&field) != nil {
				return ""
			}
		}
	}
	return ""
}
