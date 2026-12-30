package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.klarlabs.de/tokenops/internal/daemon"
	"go.klarlabs.de/tokenops/internal/infra/versionskew"
)

// writeUnitStarting writes a unit of this machine's kind at path that
// starts bin, as an install before 0.130.3 could on a resolved path.
func writeUnitStarting(t *testing.T, path, bin string) {
	t.Helper()
	kind, err := daemon.ParseUnitKind("auto")
	if err != nil {
		t.Skip(err)
	}
	body := "[Service]\nExecStart=\"" + bin + "\" start\n"
	if kind == daemon.UnitLaunchd {
		body = `<?xml version="1.0"?><plist version="1.0"><dict><key>ProgramArguments</key><array><string>` +
			bin + `</string><string>start</string></array></dict></plist>`
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A unit whose binary an upgrade deleted cannot start again: restarting it
// would take the running daemon down and bring nothing up.
func TestAUnitWhoseBinaryIsGoneIsNotRestarted(t *testing.T) {
	for _, args := range [][]string{{"daemon", "reconcile"}, {"daemon", "restart"}} {
		t.Run(args[1], func(t *testing.T) {
			f := newReconcileFixture(t, "0.129.0", "0.128.2")
			gone := filepath.Join(t.TempDir(), "Caskroom", "tokenops", "0.128.2", "tokenops")
			writeUnitStarting(t, f.unit, gone)
			out, err := executeRoot(t, append(args, "--path", f.unit)...)
			if err == nil || f.restarts != 0 {
				t.Fatalf("err %v after %d restarts\n%s", err, f.restarts, out)
			}
			said := out + err.Error()
			for _, want := range []string{gone, "tokenops daemon install"} {
				if !strings.Contains(said, want) {
					t.Errorf("does not name %q:\n%s", want, said)
				}
			}
		})
	}
}

// status sends the operator to the reinstall, not to a restart that fails.
func TestStatusNamesTheReinstallForAGoneUnitBinary(t *testing.T) {
	f := newReconcileFixture(t, "0.129.0", "0.128.2")
	kind, err := daemon.ParseUnitKind("auto")
	if err != nil {
		t.Skip(err)
	}
	home, _ := os.UserHomeDir()
	writeUnitStarting(t, daemon.DefaultUnitPath(kind, home), filepath.Join(t.TempDir(), "gone", "tokenops"))

	out, err := executeRoot(t, "status", "--json")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	var got struct {
		VersionSkew struct {
			NextAction string `json:"next_action"`
		} `json:"version_skew"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not json: %v\n%s", err, out)
	}
	next := got.VersionSkew.NextAction
	if !strings.Contains(next, "tokenops daemon install") || strings.Contains(next, versionskew.ReconcileCommand) {
		t.Errorf("next action = %q", next)
	}
	if f.restarts != 0 {
		t.Errorf("status restarted %d times", f.restarts)
	}
}

// The local unit says nothing about a daemon on another machine.
func TestStatusOfARemoteDaemonKeepsItsOwnNextAction(t *testing.T) {
	newReconcileFixture(t, "0.129.0", "0.128.2")
	kind, err := daemon.ParseUnitKind("auto")
	if err != nil {
		t.Skip(err)
	}
	home, _ := os.UserHomeDir()
	writeUnitStarting(t, daemon.DefaultUnitPath(kind, home), filepath.Join(t.TempDir(), "gone", "tokenops"))

	out, err := executeRoot(t, "status", "--json", "--addr", "192.0.2.10:7878")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	if strings.Contains(out, "no longer there") {
		t.Errorf("a remote daemon was told about the local unit:\n%s", out)
	}
}

// An older tokenops must not point a newer daemon's unit at itself.
func TestStatusOfANewerDaemonDoesNotAskForAReinstall(t *testing.T) {
	newReconcileFixture(t, "0.128.2", "0.129.0")
	kind, err := daemon.ParseUnitKind("auto")
	if err != nil {
		t.Skip(err)
	}
	home, _ := os.UserHomeDir()
	writeUnitStarting(t, daemon.DefaultUnitPath(kind, home), filepath.Join(t.TempDir(), "gone", "tokenops"))

	out, err := executeRoot(t, "status", "--json")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	if strings.Contains(out, "tokenops daemon install") {
		t.Errorf("a newer daemon's unit would be re-pointed at the older tokenops:\n%s", out)
	}
}

// A daemon that says it restarts itself cannot, when the unit's binary is
// gone: the warning does not promise it beside the reinstall.
func TestStatusDoesNotPromiseARestartItCannotMake(t *testing.T) {
	f := newReconcileFixture(t, "0.129.0", "0.128.2")
	f.daemon.extra = `,"updating":true,"restarts_itself":true`
	kind, err := daemon.ParseUnitKind("auto")
	if err != nil {
		t.Skip(err)
	}
	home, _ := os.UserHomeDir()
	writeUnitStarting(t, daemon.DefaultUnitPath(kind, home), filepath.Join(t.TempDir(), "gone", "tokenops"))

	out, err := executeRoot(t, "status", "--json")
	if err != nil {
		t.Fatalf("status: %v\n%s", err, out)
	}
	if strings.Contains(out, "restarts itself") || !strings.Contains(out, "tokenops daemon install") {
		t.Errorf("status = %s", out)
	}
}
