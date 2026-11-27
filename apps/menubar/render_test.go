package main

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var updateRender = flag.Bool("update-render", false, "rewrite testdata/*_panel.golden")

// renderPanel draws the panel's selected plan as text (testdata/
// render_panel.js) for the glance in testdata/<fixture>.json.
func renderPanel(t *testing.T, fixture string) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("node is needed to render the panel")
		}
		t.Skip("node not installed")
	}
	in, err := os.ReadFile(filepath.Join("testdata", fixture+".json"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, filepath.Join("testdata", "render_panel.js"))
	cmd.Stdin = bytes.NewReader(in)
	// Dates are local; a fixed zone keeps the reset date the same.
	cmd.Env = append(os.Environ(), "TZ=UTC")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("render: %v\n%s", err, stderr.String())
	}
	return string(out)
}

// A usage-based Enterprise seat's spend limit is its plan: titled as the
// plan's limit, with its reset and pace, and coverage of the money within
// it. It read "Extra usage" and "Covered by plan, 7 days: 0% of tokens".
func TestPanelRendersAnEnterpriseSpendLimitAsThePlan(t *testing.T) {
	got := renderPanel(t, "enterprise_glance")
	golden := filepath.Join("testdata", "enterprise_panel.golden")
	if *updateRender {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden (run with -update-render): %v", err)
	}
	if got != string(want) {
		t.Errorf("panel:\n%s\nwant:\n%s", got, want)
	}
}

// Extra usage bought on top of a plan's windows stays extra usage, and its
// coverage stays the share of tokens the subscription carried.
func TestPanelKeepsExtraUsageOnAWindowPlan(t *testing.T) {
	got := renderPanel(t, "max_extra_usage_glance")
	for _, want := range []string{"Extra usage", "$40.00 of $100 this month", "90% of tokens"} {
		if !bytes.Contains([]byte(got), []byte(want)) {
			t.Errorf("panel lacks %q:\n%s", want, got)
		}
	}
	if bytes.Contains([]byte(got), []byte("Monthly spend limit")) {
		t.Errorf("a window plan's extra usage is titled as the plan's limit:\n%s", got)
	}
}
