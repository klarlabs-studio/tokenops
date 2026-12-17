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
func renderPanel(t *testing.T, fixture string, env ...string) string {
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
	cmd.Env = append(append(os.Environ(), "TZ=UTC"), env...)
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

// renderPanelStyles is renderPanel with each bar's drawn width and tick.
func renderPanelStyles(t *testing.T, fixture string) string {
	t.Helper()
	return renderPanel(t, fixture, "RENDER_STYLES=1")
}

// notANumber finds a share the panel drew as NaN or Infinity, in its
// text or in a bar's width.
func notANumber(pane string) string {
	for _, bad := range []string{"NaN", "Infinity", "undefined"} {
		if strings.Contains(pane, bad) {
			return bad
		}
	}
	return ""
}

// A spend limit with nothing spent is all left: the daemon used to leave
// spend_pct out at 0, and the panel read "NaN% left" with the bar drawn
// at whatever width a "NaN%" leaves it (#1100). The bar fills to the share
// left, as every meter in the panel does.
func TestPanelDrawsNothingSpentAsAllLeft(t *testing.T) {
	got := renderPanelStyles(t, "payg_zero_used_glance")
	if bad := notANumber(got); bad != "" {
		t.Fatalf("pane shows %s:\n%s", bad, got)
	}
	for _, want := range []string{"100% left", "$0 of $100 used · resets 1 Jan", "[fill low width=100%]", "[mini-fill low width=100%]"} {
		if !strings.Contains(got, want) {
			t.Errorf("pane lacks %q:\n%s", want, got)
		}
	}
}

// Every share in the panel is a number, whatever the daemon left out: a
// zero limit, a missing one, a window or budget without its share, a pace
// without its figure.
func TestPanelNeverDrawsAShareThatIsNotANumber(t *testing.T) {
	fixtures, err := filepath.Glob(filepath.Join("testdata", "*_glance.json"))
	if err != nil {
		t.Fatal(err)
	}
	views, err := filepath.Glob(filepath.Join("testdata", "*_view.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range append(fixtures, views...) {
		fixture := strings.TrimSuffix(filepath.Base(path), ".json")
		t.Run(fixture, func(t *testing.T) {
			if got := renderPanelStyles(t, fixture); notANumber(got) != "" {
				t.Errorf("pane shows %s:\n%s", notANumber(got), got)
			}
		})
	}
}

// Shares the daemon did not send are drawn as nothing used, and the cases
// with no share to draw say why.
func TestPanelSaysWhatAMissingShareMeans(t *testing.T) {
	tests := []struct {
		fixture string
		want    []string
	}{
		// A limit of 0 is no limit: no bar, and it says so.
		{"payg_zero_limit_glance", []string{"$0 spent this month", "No limit set"}},
		// A limit that could not be read is not a limit of 0.
		{"payg_nothing_spent_glance", []string{"Limit not read"}},
		// A window, spend and budget without a share: nothing measured as used.
		{"window_unmeasured_glance", []string{"Session", "Weekly", "Extra usage", "$0 of $50 used this month", "Budget daily · daily"}},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			got := renderPanelStyles(t, tt.fixture)
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("pane lacks %q:\n%s", want, got)
				}
			}
			if strings.Contains(tt.fixture, "zero_limit") && strings.Contains(got, "% left") {
				t.Errorf("a zero limit drew a share:\n%s", got)
			}
		})
	}
}

// Usage whose model has no list price says so rather than "—": the tile
// reads "Not priced" and names the model on hover, and the note lists the
// models by their full IDs. Fireworks' tiles read "—" beside 7M tokens
// (#1100).
func TestPanelNamesTheModelWithoutAPrice(t *testing.T) {
	got := renderPanel(t, "payg_unpriced_view")
	for _, want := range []string{"Not priced", "(accounts/fireworks/models/qwen9-coder, accounts/fireworks/models/glm-6)", "Last 30 days tokens", "8M", "7M"} {
		if !strings.Contains(got, want) {
			t.Errorf("pane lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "—") {
		t.Errorf("a tile reads \"—\":\n%s", got)
	}
	for _, tile := range renderStructure(t, "payg_unpriced_view").Tiles {
		if tile.Value == "Not priced" && !strings.Contains(tile.Title, "No price for qwen9-coder and 1 more") {
			t.Errorf("%s: tooltip %q does not name the model", tile.Label, tile.Title)
		}
	}
	unnamed := renderPanel(t, "payg_unpriced_unnamed_view")
	if !strings.Contains(unnamed, "Not priced") || strings.Contains(unnamed, "—") {
		t.Errorf("unpriced usage from a daemon that names no model:\n%s", unnamed)
	}
	for _, tile := range renderStructure(t, "payg_unpriced_unnamed_view").Tiles {
		if tile.Value == "Not priced" && !strings.Contains(tile.Title, "No list price yet") {
			t.Errorf("%s: tooltip %q", tile.Label, tile.Title)
		}
	}
}

// The note names at most three unpriced models and counts the rest, so a
// long list does not swamp the pane.
func TestPanelCapsTheUnpricedModelNote(t *testing.T) {
	got := renderPanel(t, "payg_unpriced_many_view")
	want := "(accounts/fireworks/models/m1, accounts/fireworks/models/m2, accounts/fireworks/models/m3 and 2 more)"
	if !strings.Contains(got, want) {
		t.Errorf("pane lacks %q:\n%s", want, got)
	}
	if strings.Contains(got, "models/m4") {
		t.Errorf("the note lists a fourth model:\n%s", got)
	}
}
