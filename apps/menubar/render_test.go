package main

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var updateRender = flag.Bool("update-render", false, "rewrite testdata/*_panel.golden")

// renderPanel draws the panel's selected plan as text (testdata/
// render_panel.cjs) for the glance in testdata/<fixture>.json.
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
	cmd := exec.Command(node, filepath.Join("testdata", "render_panel.cjs"))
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
	for _, want := range []string{"Extra usage", "$40 of $100 used this month", "Covered by plan, 7 days", "90%"} {
		if !bytes.Contains([]byte(got), []byte(want)) {
			t.Errorf("panel lacks %q:\n%s", want, got)
		}
	}
	if bytes.Contains([]byte(got), []byte("Monthly spend limit")) {
		t.Errorf("a window plan's extra usage is titled as the plan's limit:\n%s", got)
	}
}

// A plan's pane always says something true: its spend
// against the limit, the spend without one, or why nothing was read and
// what reads it. Fireworks' pane in 0.129 showed only its header: a report
// with no windows, no limit and no spend had no view, and its note was
// never drawn.
func TestPanelNeverLeavesAPlanBlank(t *testing.T) {
	tests := []struct {
		fixture string
		want    []string
		// golden pins the whole pane; empty for one that shows an age.
		golden string
	}{
		{"payg_unread_glance", []string{"No spend read yet", "tokenops vendor-usage enable fireworks", "plan_limits.fireworks.spend_limit_usd"}, "payg_unread_panel.golden"},
		{"payg_failing_glance", []string{"Fireworks can't be read: 401 Unauthorized", "tokenops vendor-usage enable fireworks"}, "payg_failing_panel.golden"},
		{"payg_nothing_spent_glance", []string{"$0 spent this month", "Limit not read", "could not be read"}, "payg_nothing_spent_panel.golden"},
		{"payg_limit_glance", []string{"Monthly spend limit", "$12.50 of $100 used · resets 1 Jan"}, "payg_limit_panel.golden"},
		{"payg_blocked_glance", []string{"Monthly spend limit", "Blocked until 1 Jan", "reached"}, "payg_blocked_panel.golden"},
		{"payg_stale_glance", []string{"$12.50 spent this month", "Read ", "reader has stopped"}, ""},
		// Any plan with nothing to show says so, with what shows its reader.
		{"nothing_read_glance", []string{"Nothing read yet", "tokenops vendor-usage status"}, "nothing_read_panel.golden"},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			got := renderPanel(t, tt.fixture)
			if strings.TrimSpace(got) == "" {
				t.Fatal("the pane is blank")
			}
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("pane lacks %q:\n%s", want, got)
				}
			}
			if tt.golden == "" {
				return
			}
			golden := filepath.Join("testdata", tt.golden)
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
				t.Errorf("pane:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
