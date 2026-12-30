package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/capability/headroom"
	"go.klarlabs.de/tokenops/internal/capability/planswitch"
	"go.klarlabs.de/tokenops/internal/config"
	"go.klarlabs.de/tokenops/internal/infra/planhistory"
	"go.klarlabs.de/tokenops/internal/mcp"
	"go.klarlabs.de/tokenops/internal/storage/sqlite"
	"go.klarlabs.de/tokenops/pkg/eventschema"
)

func newPlanCmd(rf *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Your subscription plans: bind one, list them, see their headroom",
		Long: `plan inspects the flat-rate subscription configuration (Claude Max,
ChatGPT Plus, GitHub Copilot, Cursor, etc.) and reports remaining
quota / overage risk based on plan_included events in the local
store. Subcommands:

  tokenops plan list       — show the configured plans
  tokenops plan headroom   — compute current consumption + risk
  tokenops plan advise     — which tier would have fit the last 30 days
  tokenops plan catalog    — list every plan TokenOps knows about
  tokenops plan history    — list recorded plan switches
  tokenops plan observed   — limits your own windows show, beside the catalog's`,
	}
	cmd.AddCommand(
		newPlanListCmd(rf),
		newPlanHeadroomCmd(rf),
		newPlanAdviseCmd(rf),
		newPlanCatalogCmd(),
		newPlanSetCmd(),
		newPlanUnsetCmd(),
		newPlanHistoryCmd(),
		newPlanObservedCmd(rf),
	)
	return cmd
}

func newPlanSetCmd() *cobra.Command {
	var (
		noRestartFlag bool
		spendLimit    float64
		limitWindow   string
		rateFactor    float64
		sinceFlag     string
		dbFlag        string
		priceFlag     float64
		currencyFlag  string
	)
	cmd := &cobra.Command{
		Use:   "set <provider> <plan>",
		Short: "Bind a provider to a subscription plan in config.yaml",
		Long: `set writes plans.<provider> = <plan> to the active config file so the
daemon and MCP server pick up the binding on next start. Replaces the
previous workflow of editing the MCP host's JSON env block.

Every switch is recorded with the date it took effect, so reports over a
past period use the plan in force then. --since backdates a switch and
re-marks the provider's usage recorded as billed per token since that
date as covered by the plan. Usage the plan does not cover stays billed:
turns that went through another endpoint, what a spend report recorded,
and turns whose recorder stated their cost.

When Claude Code or Codex reports a plan (its account tier, its
plan_type), TokenOps binds that plan on its own and tells you. A plan you
set after the client started reporting its plan is kept until the client
reports a different one, so this command is also how you correct it.

Example:
  tokenops plan set anthropic claude-ultra
  tokenops plan set openai gpt-pro-5x --since 2026-09-01
  tokenops plan set anthropic claude-ultra --price 214.60 --currency EUR

--price records what you pay per month as it appears on your bill
(regional price, tax included); without it, reports use the catalog's
US list price.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			provider, planName := args[0], args[1]
			now := time.Now().UTC()
			from, err := parsePlanStart(sinceFlag, now)
			if err != nil {
				return err
			}
			path, err := resolveMutableConfigPath(configFlag(cmd))
			if err != nil {
				return err
			}
			cfg, err := readMutableConfig(path)
			if err != nil {
				return err
			}
			b, err := cfg.BindPlan(provider, planName, config.PlanLimit{
				SpendLimitUSD: spendLimit, Window: limitWindow, RateFactor: rateFactor,
			})
			if err != nil {
				return err
			}
			if b.RenamedFrom != "" {
				fmt.Fprintf(cmd.OutOrStdout(),
					"renamed %s -> %s (catalog migrated in v0.6.0; using the modern name)\n",
					b.RenamedFrom, b.Plan,
				)
			}
			if err := writeMutableConfig(path, cfg); err != nil {
				return err
			}
			if b.Previous != "" && b.Previous != b.Plan {
				fmt.Fprintf(cmd.OutOrStdout(), "updated plans.%s: %s -> %s\n", provider, b.Previous, b.Plan)
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "set plans.%s = %s\n", provider, b.Plan)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", path)
			if b.Previous != b.Plan || sinceFlag != "" || priceFlag > 0 || spendLimit > 0 {
				currency := currencyFlag
				if currency == "" {
					currency = cfg.Money.Currency
				}
				if currency == "" {
					currency = "USD"
				}
				if priceFlag <= 0 {
					currency = ""
				}
				if err := recordPlanChange(cmd.Context(), cmd.OutOrStdout(), planhistory.Switch{
					Provider: provider, Previous: b.Previous, Plan: b.Plan, From: from, Now: now,
					Price: priceFlag, Currency: currency, SpendLimitUSD: spendLimit,
				}, dbFlag); err != nil {
					fmt.Fprintf(cmd.ErrOrStderr(), "warning: plan history not updated: %v\n", err)
				}
			}
			applyRestart(cmd.OutOrStdout(), path, !noRestartFlag, true)
			return nil
		},
	}
	cmd.Flags().StringVar(&sinceFlag, "since", "",
		"date the plan took effect (2026-09-01); re-marks usage recorded as billed since then")
	cmd.Flags().StringVar(&dbFlag, "db", "", "path to events.db (defaults to ~/.tokenops/events.db)")
	cmd.Flags().Float64Var(&priceFlag, "price", 0, "what you pay per month, as on your bill (tax included)")
	cmd.Flags().StringVar(&currencyFlag, "currency", "", "ISO 4217 code of --price (default: money.currency, else USD)")
	cmd.Flags().Float64Var(&spendLimit, "spend-limit", 0,
		"org spend limit in USD, for plans billed at API rates rather than rate-limited (Enterprise)")
	cmd.Flags().StringVar(&limitWindow, "limit-window", "",
		"period the spend limit covers: monthly (default), weekly or daily")
	cmd.Flags().Float64Var(&rateFactor, "rate-factor", 0,
		"scale measured spend to a negotiated rate (0.8 = 20% off list); default is list price")
	addNoRestartFlag(cmd, &noRestartFlag)
	return cmd
}

func newPlanUnsetCmd() *cobra.Command {
	var (
		noRestartFlag bool
	)
	cmd := &cobra.Command{
		Use:   "unset <provider>",
		Short: "Remove a provider's plan binding from config.yaml",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			provider := args[0]
			path, err := resolveMutableConfigPath(configFlag(cmd))
			if err != nil {
				return err
			}
			cfg, err := readMutableConfig(path)
			if err != nil {
				return err
			}
			if _, ok := cfg.Plans[provider]; !ok {
				fmt.Fprintf(cmd.OutOrStdout(), "plans.%s not set; nothing to do\n", provider)
				return nil
			}
			previous := cfg.Plans[provider]
			delete(cfg.Plans, provider)
			if err := writeMutableConfig(path, cfg); err != nil {
				return err
			}
			now := time.Now().UTC()
			if err := recordPlanChange(cmd.Context(), cmd.OutOrStdout(), planhistory.Switch{
				Provider: provider, Previous: previous, From: now, Now: now,
			}, ""); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: plan history not updated: %v\n", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(),
				"removed plans.%s\nwrote %s\n",
				provider, path,
			)
			applyRestart(cmd.OutOrStdout(), path, !noRestartFlag, true)
			return nil
		},
	}
	addNoRestartFlag(cmd, &noRestartFlag)
	return cmd
}

func resolveMutableConfigPath(override string) (string, error) {
	if override != "" {
		return override, nil
	}
	return defaultConfigPath()
}

func newPlanListCmd(rf *rootFlags) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List configured plans (provider → plan name)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(rf)
			if err != nil {
				return err
			}
			if jsonOut {
				type boundPlan struct {
					Provider string `json:"provider"`
					Plan     string `json:"plan"`
					Display  string `json:"display,omitempty"`
					Known    bool   `json:"known"`
				}
				bound := make([]boundPlan, 0, len(cfg.Plans))
				for _, provider := range sortedPlanProviders(cfg.Plans) {
					p, ok := planswitch.Lookup(cfg.Plans[provider])
					bound = append(bound, boundPlan{Provider: provider, Plan: cfg.Plans[provider], Display: p.Display, Known: ok})
				}
				return writeControlJSON(cmd, bound)
			}
			if len(cfg.Plans) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no plans configured; run `tokenops plan set <provider> <plan>` (e.g. `tokenops plan set anthropic claude-ultra`)")
				return nil
			}
			// Sorted for the same reason headroom is: a table whose rows
			// reshuffle between runs is one an operator cannot diff.
			for _, provider := range sortedPlanProviders(cfg.Plans) {
				planName := cfg.Plans[provider]
				p, ok := planswitch.Lookup(planName)
				if !ok {
					fmt.Fprintf(cmd.OutOrStdout(), "%-12s %s (unknown plan!)\n", provider, planName)
					continue
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%-12s %s (%s)\n", provider, p.Display, planName)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON")
	return cmd
}

// headroomDaemonWait bounds asking the daemon for headroom. The daemon
// answers from the events it already holds, in milliseconds once warm;
// one that takes longer is busy, and headroom is computed here instead.
const headroomDaemonWait = 10 * time.Second

// headroomLocalBudget bounds computing headroom here: opening the store
// and reading the plans' windows (the month, or two weeks back) from it.
// It is the glance's local budget, which answers headroom and more. A
// variable so a test can run out of it.
var headroomLocalBudget = 30 * time.Second

func newPlanHeadroomCmd(rf *rootFlags) *cobra.Command {
	var dbPath string
	var jsonOut, local bool
	cmd := &cobra.Command{
		Use:   "headroom",
		Short: "Compute month-to-date headroom for every configured plan",
		Long: `headroom reports each plan's windows, consumption and risk.

The running daemon answers it from the events it already holds, as it
answers the glance and the MCP tool; plan headroom asks it. With --local,
--db or no daemon answering, it reads the event store here, which on a
busy store means decoding a month of events.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(rf)
			if err != nil {
				return err
			}
			// No early "no plans configured": with no plan bound, the
			// capability answers from what the vendors report, as the MCP
			// tool does. It says when there is truly nothing to report.
			daemonNote := "--db and --local read the store here"
			if dbPath == "" && !local {
				res, err := headroomFromDaemon(cmd.Context(), cfg)
				if err == nil {
					return writeHeadroom(cmd, res, jsonOut)
				}
				daemonNote = "the daemon did not answer (" + err.Error() + ")"
			}
			resolvedPath, err := resolvePlanDBIn(dbPath, cfg.Storage.Path)
			if err != nil {
				return err
			}
			if dbPath == "" && !local {
				// Say the answer is computed here, and why: a fallback that
				// looked like the daemon's answer hid a daemon that took
				// longer than it was given (#1086).
				fmt.Fprintf(cmd.ErrOrStderr(), "note: %s; computing headroom here from %s\n", daemonNote, resolvedPath)
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), headroomLocalBudget)
			defer cancel()
			store, err := openStoreForRead(ctx, resolvedPath)
			if err != nil {
				return headroomReadError(fmt.Errorf("open store: %w", err), resolvedPath, daemonNote)
			}
			defer func() { _ = store.Close() }()

			// The capability decides which plans, in what order, with
			// which limits. This command decides how to print them, which
			// is the only part that legitimately differs from the MCP
			// tool answering the same question.
			res, err := headroom.Compute(ctx, localHeadroomDeps(&cfg, store), time.Now().UTC())
			if err != nil {
				return headroomReadError(err, resolvedPath, daemonNote)
			}
			return writeHeadroom(cmd, res, jsonOut)
		},
	}
	cmd.Flags().StringVar(&dbPath, "db", "", "path to events.db (defaults to ~/.tokenops/events.db); read here, not asked of the daemon")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON array instead of text")
	cmd.Flags().BoolVar(&local, "local", false, "compute headroom here instead of asking the running daemon")
	return cmd
}

// headroomFromDaemon is the headroom the running daemon answers with, or
// why it gave none.
func headroomFromDaemon(ctx context.Context, cfg config.Config) (headroom.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, headroomDaemonWait)
	defer cancel()
	var p headroom.HeadroomPayload
	if err := mcp.DaemonReader(mcp.ConfiguredDaemonURL(cfg), headroomDaemonWait)(ctx, "/api/plans/headroom", &p); err != nil {
		return headroom.Result{}, err
	}
	return p.Result(), nil
}

// headroomReadError says what a local headroom read that ran out of time
// was doing and what to do about it; any other error is returned as is.
//
// "sqlite: scan: context deadline exceeded" named neither the store, the
// budget, nor that the daemon holds the answer, and the operator could
// only run the same command again (#1084).
func headroomReadError(err error, path, daemonNote string) error {
	if !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("plan headroom: reading the plans' windows from %s took longer than %s, so nothing is reported; "+
		"%s. The running daemon answers from the events it already holds: `tokenops daemon status` says whether it is up, "+
		"and `tokenops plan headroom` without --db or --local asks it: %w",
		path, headroomLocalBudget, daemonNote, err)
}

// writeHeadroom renders res, computed here or answered by the daemon.
func writeHeadroom(cmd *cobra.Command, res headroom.Result, jsonOut bool) error {
	if !res.Answered() && res.StorageDisabled != "" {
		return errors.New(res.StorageDisabled)
	}
	if !res.Answered() && res.Unconfigured != "" {
		return errors.New(res.Unconfigured)
	}
	if jsonOut {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(res.Reports)
	}
	for _, note := range res.Notes {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", note)
	}
	for _, r := range res.Reports {
		fmt.Fprintf(cmd.OutOrStdout(),
			"%s: %s (%s) — risk %s\n",
			r.Provider, r.Display, r.PlanName, r.OverageRisk,
		)
		if r.QuotaTokens > 0 {
			fmt.Fprintf(cmd.OutOrStdout(),
				"  monthly: %d / %d tokens (%.1f%%)",
				r.ConsumedTokens, r.QuotaTokens, r.ConsumedPct,
			)
			if !math.IsNaN(r.HeadroomDays) && r.HeadroomDays > 0 {
				fmt.Fprintf(cmd.OutOrStdout(), " — %.1f days headroom", r.HeadroomDays)
			}
			fmt.Fprintln(cmd.OutOrStdout())
		} else if r.SpendLimitUSD == 0 && r.SpendUSD == 0 {
			fmt.Fprintf(cmd.OutOrStdout(),
				"  tokens this month: %d (no monthly cap)\n", r.ConsumedTokens,
			)
		}
		for _, line := range planWindowLines(r) {
			fmt.Fprintln(cmd.OutOrStdout(), line)
		}
		// A spend-denominated plan reports money against the org's
		// own limit; it has no window and renders none.
		switch {
		case r.SpendLimitUSD > 0:
			fmt.Fprintf(cmd.OutOrStdout(),
				"  spend:   %.2f / %.2f USD (%.1f%%) — %s%s\n",
				r.SpendUSD, r.SpendLimitUSD, r.SpendPct, spendSourceLabel(r.SpendSource), spendWhose(r.SpendScopeLabel),
			)
		case r.SpendSource != "" && r.SpendLimitUnknown:
			fmt.Fprintf(cmd.OutOrStdout(), "  spend:   %.2f USD (limit not read)%s\n", r.SpendUSD, spendWhose(r.SpendScopeLabel))
		case r.SpendSource != "" || r.SpendUSD > 0:
			fmt.Fprintf(cmd.OutOrStdout(), "  spend:   %.2f USD (no limit configured)%s\n", r.SpendUSD, spendWhose(r.SpendScopeLabel))
		}
		if r.BalanceUSD != nil {
			fmt.Fprintf(cmd.OutOrStdout(), "  balance: %.2f USD prepaid credit left — vendor\n", *r.BalanceUSD)
		}
		if r.Note != "" {
			fmt.Fprintf(cmd.OutOrStdout(), "  note: %s\n", r.Note)
		}
		if r.VendorPlan != "" {
			fmt.Fprintf(cmd.OutOrStdout(),
				"  vendor reports %q, which is %s — run: tokenops plan set %s %s\n",
				r.VendorPlanType, r.VendorPlan, r.Provider, r.VendorPlan,
			)
		}
	}
	return nil
}

func newPlanCatalogCmd() *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "catalog",
		Short: "List every subscription plan TokenOps recognises",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if jsonOut {
				return writeControlJSON(cmd, planswitch.Catalog())
			}
			for _, p := range planswitch.Catalog() {
				price := "no flat price"
				if p.MonthlyUSD > 0 {
					price = fmt.Sprintf("$%g/month", p.MonthlyUSD)
					if p.PerSeat {
						price += " per seat"
					}
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%-22s %-40s %s\n", p.Name, p.Display+" ("+p.Provider+")", price)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON")
	return cmd
}

// localHeadroomDeps is the headroom capability's inputs for a command
// reading store: the same ones every surface reads (headroom.LocalDeps),
// priced by the rate card when it loads.
func localHeadroomDeps(cfg *config.Config, store *sqlite.Store) headroom.Deps {
	deps := headroom.LocalDeps(cfg, storeReader{store: store}, nil)
	if eng, err := buildSpendEngine(*cfg); err == nil {
		deps.Price = eng.ComputeAt
	}
	return deps
}

// storeReader adapts *sqlite.Store to the ports the domain and the
// capability layer declare, so neither imports sqlite directly.
type storeReader struct{ store *sqlite.Store }

// CountBySource satisfies headroom.Reader. The capability needs both
// reads, and taking them through one port is what stopped the CLI and
// the MCP server each carrying their own wrapper around this store.
// LatestAttributesBySource and AttributesBySourceBetween let the
// capability read a plan meter's earlier readings, for the run-out
// forecast glance shares with the coach.
func (s storeReader) LatestAttributesBySource(ctx context.Context, source, key string, since time.Time) (map[string]string, time.Time, bool, error) {
	return s.store.LatestAttributesBySource(ctx, source, key, since)
}

func (s storeReader) AttributesBySourceBetween(ctx context.Context, source, key string, since, until time.Time) (map[string]string, time.Time, bool, error) {
	return s.store.AttributesBySourceBetween(ctx, source, key, since, until)
}

func (s storeReader) CountBySource(ctx context.Context, since, until time.Time) (map[string]int64, error) {
	return s.store.CountBySource(ctx, since, until)
}

func (s storeReader) ReadEvents(ctx context.Context, t eventschema.EventType, since time.Time) ([]*eventschema.Envelope, error) {
	return s.store.ReadEvents(ctx, t, since)
}

// resolvePlanDB is the event store a command reads: --db, else the
// storage.path of the default config file, else ~/.tokenops/events.db.
// A command that loaded a config of its own passes it to resolvePlanDBIn.
//
// It skipped the config: an operator who had moved the store had glance,
// plan headroom, verify and the rest read (or fail to open) a database the
// daemon never writes, though glance's --db help says it defaults to the
// configured one.
func resolvePlanDB(override string) (string, error) {
	return resolvePlanDBIn(override, defaultStoragePath())
}

// resolvePlanDBIn is resolvePlanDB with the configured storage path given.
func resolvePlanDBIn(override, configured string) (string, error) {
	if override != "" {
		return override, nil
	}
	if v := os.Getenv("TOKENOPS_STORAGE_PATH"); v != "" {
		return v, nil
	}
	if configured != "" {
		return configured, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".tokenops", "events.db"), nil
}

// defaultStoragePath is storage.path in the default config file, or ""
// when there is none to read.
func defaultStoragePath() string {
	p, err := config.DefaultPath()
	if err != nil {
		return ""
	}
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	cfg, err := config.Load(p)
	if err != nil {
		return ""
	}
	return cfg.Storage.Path
}

// spendSourceLabel says whose figure the spend line is, so an estimate is
// never read as the bill.
func spendSourceLabel(source string) string {
	if source == "vendor" {
		return "reported by the vendor"
	}
	return "estimated from token counts"
}

// spendWhose names an account-wide spend (every member of an organisation
// together), so it is not read as the operator's own. Empty otherwise.
func spendWhose(label string) string {
	if label == "" {
		return ""
	}
	return " — " + label
}

// sortedPlanProviders keeps `plan list` in a stable order.
func sortedPlanProviders(bindings map[string]string) []string {
	out := make([]string, 0, len(bindings))
	for p := range bindings {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// planWindowLines words a plan's rate-limit windows as shares left, the
// way a fuel gauge reads: what the vendor reported when it reported
// shares, else the count against the cap.
func planWindowLines(r headroom.Report) []string {
	var out []string
	switch {
	case len(r.Windows) > 0:
		for _, w := range r.Windows {
			if w.Lapsed {
				// Its share is the last window's, so none is given.
				out = append(out, "  window:  the "+w.Name+" has reset since it was last read")
				continue
			}
			line := "  window:  " + shareLeftOf(w.UsedPct, "%.0f", w.Name)
			if w.NotStarted {
				line += " — starts at your next request"
			} else if w.ResetsIn != "" {
				line += " — resets in " + friendlyDuration(w.ResetsIn)
			}
			out = append(out, line)
		}
	case r.WindowCap > 0:
		out = append(out, fmt.Sprintf("  window:  %d / %d %s per %s (%s)",
			r.WindowConsumed, r.WindowCap, r.WindowUnit,
			windowName(r.WindowDuration), leftWords(r.WindowPct, "%.1f"))+resetsIn(r.WindowResetsIn))
	case r.WindowPctSource != "" || r.WindowResetsIn != "":
		// The vendor reports a percentage and no cap (Codex's rate limits).
		out = append(out, "  window:  "+
			shareLeftOf(r.WindowPct, "%.1f", windowName(r.WindowDuration))+resetsIn(r.WindowResetsIn))
	}
	return out
}

// resetsIn words when a window resets; nothing when that is not known.
func resetsIn(d string) string {
	if d == "" {
		return ""
	}
	return " — resets in " + friendlyDuration(d)
}

// leftWords words a share used as the share left ("70% left"), or "used
// up" once nothing is.
func leftWords(usedPct float64, verb string) string {
	if usedPct >= 100 {
		return "used up"
	}
	return fmt.Sprintf(verb+"%% left", max(0, 100-usedPct))
}

// shareLeftOf words a window's share left ("70% of the week left"), or
// "the week used up".
func shareLeftOf(usedPct float64, verb, window string) string {
	if usedPct >= 100 {
		return "the " + window + " used up"
	}
	return fmt.Sprintf(verb+"%% of the %s left", max(0, 100-usedPct), window)
}

// windowName words a window length: "week", "day", or the length.
func windowName(d string) string {
	dur, err := time.ParseDuration(d)
	if err != nil {
		return d
	}
	switch dur {
	case 7 * 24 * time.Hour:
		return "week"
	case 24 * time.Hour:
		return "day"
	}
	return friendlyDuration(d)
}

// friendlyDuration renders a Go duration string as "6d 20h", "1h 7m" or
// "12m".
func friendlyDuration(d string) string {
	dur, err := time.ParseDuration(d)
	if err != nil || dur < 0 {
		return d
	}
	dur = dur.Round(time.Minute)
	days, hours, mins := int(dur/(24*time.Hour)), int(dur%(24*time.Hour)/time.Hour), int(dur%time.Hour/time.Minute)
	switch {
	case days > 0 && hours > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case days > 0:
		return fmt.Sprintf("%dd", days)
	case hours > 0 && mins > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dh", hours)
	default:
		return fmt.Sprintf("%dm", mins)
	}
}

// configFlag is the global --config, the one file every command reads
// and writes; empty means the default path.
func configFlag(cmd *cobra.Command) string {
	if f := cmd.Flag("config"); f != nil {
		return f.Value.String()
	}
	return ""
}
