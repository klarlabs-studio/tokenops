package cli

import (
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/infra/releasecheck"
	"go.klarlabs.de/tokenops/internal/version"
)

// buildInfo is `tokenops version --json`.
type buildInfo struct {
	Version string              `json:"version"`
	Commit  string              `json:"commit"`
	Date    string              `json:"date"`
	Update  releasecheck.Result `json:"update"`
}

func newVersionCmd(rf *rootFlags, terminal func(any) bool, transport http.RoundTripper) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print build metadata",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			update := versionUpdate(cmd, rf, terminal, transport)
			if jsonOut {
				return writeControlJSON(cmd, buildInfo{Version: version.Version, Commit: version.Commit, Date: version.Date, Update: update})
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), "tokenops", version.String())
			if err == nil && update.Status == releasecheck.Available {
				fmt.Fprintf(cmd.ErrOrStderr(), "%s is out, you have %s\n", update.Latest, strings.TrimPrefix(version.Version, "v"))
			}
			return err
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON")
	return cmd
}

func versionUpdate(cmd *cobra.Command, rf *rootFlags, terminal func(any) bool, transport http.RoundTripper) releasecheck.Result {
	unchecked := releasecheck.Result{Status: releasecheck.NotChecked}
	if os.Getenv("CI") != "" || os.Getenv("GITHUB_ACTIONS") != "" || !terminal(cmd.InOrStdin()) || !terminal(cmd.ErrOrStderr()) {
		return unchecked
	}
	cfg, err := loadConfig(rf)
	if err != nil || cfg.Updates.Disabled {
		return unchecked
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return unchecked
	}
	return releasecheck.Check(cmd.Context(), home, version.Version, transport)
}
