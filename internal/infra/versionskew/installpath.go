package versionskew

import (
	"path/filepath"
	"regexp"
	"strings"
)

// brewVersion is a Homebrew version directory: 0.128.0, 0.128.1_1.
var brewVersion = regexp.MustCompile(`^v?\d+(\.\d+)*([-_+][0-9A-Za-z.]+)?$`)

// InstallPathVersion is the version in a Homebrew install path
// (…/Caskroom/<cask>/<version>/… or …/Cellar/<formula>/<version>/…); empty
// for any other path. It reads the path only: running the installed binary
// to ask would exec a file a package manager may be mid-way through
// installing.
func InstallPathVersion(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i, p := range parts {
		if (p == "Caskroom" || p == "Cellar") && i+2 < len(parts) && brewVersion.MatchString(parts[i+2]) {
			return strings.TrimPrefix(parts[i+2], "v")
		}
	}
	return ""
}
