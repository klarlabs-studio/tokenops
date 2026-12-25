package archlint

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// The friction counts name the operator's repositories and stay on this
// machine (ADR 0023). Only the packages listed here may import the package
// that holds them; the team upload, the OpenTelemetry export and what they
// send are not among them, directly or through another package.
var frictionReaders = []string{
	"go.klarlabs.de/tokenops/internal/daemon", // counts them
	"go.klarlabs.de/tokenops/internal/cli",    // these show them
	"go.klarlabs.de/tokenops/internal/mcp",
	"go.klarlabs.de/tokenops/internal/proxy",
}

const frictionCounts = "go.klarlabs.de/tokenops/internal/capability/friction"

func TestFrictionCountsStayLocal(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}} {{join .Imports \" \"}}", "go.klarlabs.de/tokenops/...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	seen := false
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pkg, imports, _ := strings.Cut(line, " ")
		seen = seen || pkg == frictionCounts
		if slices.Contains(strings.Fields(imports), frictionCounts) && !slices.Contains(frictionReaders, pkg) {
			t.Errorf("%s imports %s: the counts name repositories and must not leave the machine. "+
				"A local surface may be added to frictionReaders; anything the team upload or the OpenTelemetry export uses may not", pkg, frictionCounts)
		}
	}
	if !seen {
		t.Fatalf("%s not found", frictionCounts)
	}
	for _, sender := range []string{
		"go.klarlabs.de/tokenops/internal/capability/teamshare",
		"go.klarlabs.de/tokenops/internal/capability/telemetry",
		"go.klarlabs.de/tokenops/internal/infra/teamclient",
		"go.klarlabs.de/tokenops/internal/otlp",
	} {
		if _, ok := transitiveDeps(t, sender)[frictionCounts]; ok {
			t.Errorf("%s reaches %s", sender, frictionCounts)
		}
	}
}
