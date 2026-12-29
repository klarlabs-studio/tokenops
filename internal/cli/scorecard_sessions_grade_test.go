package cli

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// `dx` reads the transcripts when the daemon has not analysed them, and so
// grades them; `scorecard` must give the same grade, not "not graded".
func TestScorecardGradesSessionsAsDXDoesWithoutTheDaemon(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("TOKENOPS_STORAGE_PATH", "")
	// The sessions fixture, moved into the last seven days.
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	recent := map[string][]string{}
	for file, lines := range sessionsFixture {
		for _, line := range lines {
			line = strings.NewReplacer("2026-01-05", yesterday, "2026-01-06", yesterday).Replace(line)
			recent[file] = append(recent[file], line)
		}
	}
	old := sessionsFixture
	sessionsFixture = recent
	t.Cleanup(func() { sessionsFixture = old })
	writeSessionsFixture(t, filepath.Join(home, ".claude", "projects"))

	dx, err := executeRoot(t, "dx")
	if err != nil {
		t.Fatal(err)
	}
	grade := regexp.MustCompile(`Session quality: ([A-F])`).FindStringSubmatch(dx)
	if grade == nil {
		t.Fatalf("dx gave no grade:\n%s", dx)
	}
	card, err := executeRoot(t, "--listen", "127.0.0.1:1", "scorecard", "--local",
		"--db", filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(card, "["+grade[1]+"] over 3 of your instructions") {
		t.Errorf("scorecard does not give dx's %s:\n%s", grade[1], card)
	}
}
