package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// panelStructure is what testdata/render_panel.cjs prints with
// RENDER_JSON=1: the stat tiles, the tabs and the pane, by structure.
type panelStructure struct {
	Tiles []struct {
		Label string `json:"label"`
		Value string `json:"value"`
		Title string `json:"title"`
	} `json:"tiles"`
	Tabs []struct {
		Name     string `json:"name"`
		Label    string `json:"label"`
		Controls string `json:"controls"`
		ID       string `json:"id"`
		Tabindex string `json:"tabindex"`
		Mini     struct {
			ClassName string `json:"className"`
			Width     string `json:"width"`
		} `json:"mini"`
	} `json:"tabs"`
	Pane struct {
		Role       string `json:"role"`
		LabelledBy string `json:"labelledby"`
	} `json:"pane"`
	Updated      string `json:"updated"`
	UpdatedClass string `json:"updatedClass"`
}

func renderStructure(t *testing.T, fixture string, env ...string) panelStructure {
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
	cmd.Env = append(append(os.Environ(), "TZ=UTC", "RENDER_JSON=1"), env...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("render: %v\n%s", err, stderr.String())
	}
	var s panelStructure
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatalf("render output: %v\n%s", err, out)
	}
	return s
}

// tileFigure is what a stat tile's value may be: an amount, a token count
// or a share, with "+" for a sum that leaves some usage out, and a share
// "left" where it is headroom.
var tileFigure = regexp.MustCompile(`^(\$[0-9][0-9,]*(\.[0-9]{2})?\+?|[0-9]+(\.[0-9]+)?[KMB]?|[<>]?[0-9]+% ?(left)?)$`)

// tileUnknowns are the explicit unknowns a tile may show instead, each
// with its reason in the tooltip.
var tileUnknowns = map[string]bool{"Not priced": true, "Not read": true}

// A stat tile shows a figure, or says plainly that it has none, with the
// reason on hover: never a sentence, and never a pointer to another part
// of the panel. "Today: on the bill above" sent the operator looking
// elsewhere for a number the tile was named for.
func TestStatTilesShowAFigureOrAnExplicitUnknown(t *testing.T) {
	for _, fixture := range []string{
		"subscription_view", "unpriced_billed_view", "unpriced_unbilled_view",
		"enterprise_glance", "max_extra_usage_glance",
	} {
		t.Run(fixture, func(t *testing.T) {
			s := renderStructure(t, fixture)
			if len(s.Tiles) == 0 {
				t.Fatal("no stat tiles rendered")
			}
			for _, tile := range s.Tiles {
				switch {
				case tileUnknowns[tile.Value]:
					if strings.TrimSpace(tile.Title) == "" {
						t.Errorf("%s: %q gives no reason on hover", tile.Label, tile.Value)
					}
				case !tileFigure.MatchString(tile.Value):
					t.Errorf("%s: %q is neither a figure nor an explicit unknown", tile.Label, tile.Value)
				}
			}
		})
	}
}

// The usage tiles read as a table: the left column is the last 24 hours
// (named so: the figure is a rolling 24h, which "Today" was not), the right
// the last 30 days, money above tokens. They zig-zagged: today, 30 days,
// 30 days, today.
func TestUsageTilesLineUpTodayAgainstThirtyDays(t *testing.T) {
	s := renderStructure(t, "subscription_view")
	labels := make([]string, 0, len(s.Tiles))
	for _, tile := range s.Tiles {
		labels = append(labels, tile.Label)
	}
	i := len(labels) - 4
	if i < 0 {
		t.Fatalf("tiles %q", labels)
	}
	usage := labels[i:]
	if !strings.Contains(usage[0], "24h") || !strings.Contains(usage[2], "24h") ||
		!strings.Contains(usage[1], "30 days") || !strings.Contains(usage[3], "30 days") {
		t.Errorf("usage tiles %q: want 24h on the left, 30 days on the right", usage)
	}
	// A plan covers this usage: the money is its value at API prices, not
	// a cost, and the tile says so where it is read.
	if !strings.Contains(usage[0], "API prices") {
		t.Errorf("covered usage tile %q does not say it is at API prices", usage[0])
	}
}

// Shares are what is left, fuel-gauge style, everywhere: a past window's
// peak was "64%" used beside bars that say what is left.
func TestPlanUseSharesAreLeft(t *testing.T) {
	s := renderStructure(t, "subscription_view")
	for _, tile := range s.Tiles {
		if strings.Contains(tile.Label, "weekly") && !strings.HasSuffix(tile.Value, "% left") {
			t.Errorf("%s: %q is not a share left", tile.Label, tile.Value)
		}
	}
}

// A tab's gauge with no reading behind it (no window, no limit, a stopped
// reader) is drawn as unknown, as the menu bar icon is, never as a full
// tank; with a reading it says its share left to VoiceOver.
func TestTabGaugeIsUnknownWithoutAReading(t *testing.T) {
	for _, fixture := range []string{"payg_stale_glance", "payg_unread_glance", "nothing_read_glance", "payg_nothing_spent_glance"} {
		t.Run(fixture, func(t *testing.T) {
			tab := renderStructure(t, fixture).Tabs[0]
			if !strings.Contains(tab.Mini.ClassName, "unknown") || tab.Mini.Width == "100%" {
				t.Errorf("gauge %+v, want unknown", tab.Mini)
			}
			if !strings.Contains(tab.Label, "no reading") {
				t.Errorf("tab label %q does not say there is no reading", tab.Label)
			}
		})
	}
	tab := renderStructure(t, "payg_limit_glance").Tabs[0]
	if strings.Contains(tab.Mini.ClassName, "unknown") || !strings.Contains(tab.Label, "88% left") {
		t.Errorf("tab %+v, want its share left", tab)
	}
}

// The plan switcher is a tab list VoiceOver can follow: each tab controls
// the pane, which is its tab panel, and only the selected tab is in the
// tab order (the arrow keys move between them).
func TestTabsControlTheirPane(t *testing.T) {
	s := renderStructure(t, "subscription_view")
	if s.Pane.Role != "tabpanel" || s.Pane.LabelledBy == "" {
		t.Errorf("pane %+v, want a tabpanel labelled by its tab", s.Pane)
	}
	for _, tab := range s.Tabs {
		if tab.Controls != "detail" || tab.ID == "" {
			t.Errorf("tab %+v does not control the pane", tab)
		}
		selected := tab.ID == s.Pane.LabelledBy
		if want := map[bool]string{true: "0", false: "-1"}[selected]; tab.Tabindex != want {
			t.Errorf("tab %s tabindex %q, want %q", tab.Name, tab.Tabindex, want)
		}
	}
}

// An old reading says its age in hours and days, not "135m", and stands
// out once it is older than the refresh would leave it.
func TestUpdatedAgeIsReadableAndFlaggedWhenOld(t *testing.T) {
	s := renderStructure(t, "subscription_view", "RENDER_AGE_MIN=135")
	if s.Updated != "Updated 2h 15m ago" || !strings.Contains(s.UpdatedClass, "warn") {
		t.Errorf("updated %q (%s), want \"Updated 2h 15m ago\" flagged", s.Updated, s.UpdatedClass)
	}
	s = renderStructure(t, "subscription_view", "RENDER_AGE_MIN=2")
	if s.Updated != "Updated 2m ago" || strings.Contains(s.UpdatedClass, "warn") {
		t.Errorf("updated %q (%s), want a quiet \"Updated 2m ago\"", s.Updated, s.UpdatedClass)
	}
}

// Amounts are written one way: whole dollars without cents ("$40 of
// $100", not "$40.00 of $100"), and a limit is "used" wherever it shows.
func TestMoneyIsWrittenOneWay(t *testing.T) {
	got := renderPanel(t, "max_extra_usage_glance")
	if !strings.Contains(got, "$40 of $100 used this month") {
		t.Errorf("extra usage not written as \"$40 of $100 used this month\":\n%s", got)
	}
	got = renderPanel(t, "subscription_view")
	if !strings.Contains(got, "$180 of $250 used") {
		t.Errorf("budget not written as \"$180 of $250 used\":\n%s", got)
	}
}

// Text in the warning tone meets WCAG 2.2 AA contrast: the meter's amber
// (2.2:1 on white) is a fill colour, never text; the pace tick is not the
// alarm red on every healthy bar; and every button is at least 24px tall
// (WCAG 2.2 target size).
func TestPanelStylesMeetContrastAndTargetSize(t *testing.T) {
	b, err := fs.ReadFile(frontendFS, "frontend/style.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	for _, rule := range regexp.MustCompile(`(?s)([^{}]+)\{([^}]*)\}`).FindAllStringSubmatch(css, -1) {
		sel, body := strings.TrimSpace(rule[1]), rule[2]
		if regexp.MustCompile(`(^|[^-])color:\s*var\(--medium\)`).MatchString(body) {
			t.Errorf("%s sets text in the meter amber", sel)
		}
		if sel == ".tick" && strings.Contains(body, "var(--high)") {
			t.Errorf(".tick is drawn in the alarm red")
		}
	}
	if !regexp.MustCompile(`(?s)\.fbtn\s*\{[^}]*min-height:\s*24px`).MatchString(css) {
		t.Errorf(".fbtn has no 24px minimum height")
	}
}

// The daemon leaves a zero spend out of its answer: nothing spent against
// a limit is 100% left, never "NaN% left" beside a full bar (#1100).
func TestNothingSpentAgainstALimitIsAllLeft(t *testing.T) {
	got := renderPanel(t, "payg_zero_spent_glance")
	if strings.Contains(got, "NaN") || !strings.Contains(got, "100% left") || !strings.Contains(got, "$0 of $100 used") {
		t.Errorf("pane:\n%s\nwant 100%% left and $0 of $100 used", got)
	}
	tab := renderStructure(t, "payg_zero_spent_glance").Tabs[0]
	if tab.Mini.Width != "100%" || !strings.Contains(tab.Label, "100% left") {
		t.Errorf("tab %+v, want 100%% left", tab)
	}
}
