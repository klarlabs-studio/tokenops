package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"go.klarlabs.de/tokenops/internal/capability/money"
	"go.klarlabs.de/tokenops/internal/capability/planswitch"
	"go.klarlabs.de/tokenops/internal/capability/spending"
	"go.klarlabs.de/tokenops/internal/infra/fxrate"
	"go.klarlabs.de/tokenops/internal/infra/planhistory"
	"go.klarlabs.de/tokenops/internal/infra/svgchart"
)

// writeRatioSVG renders the input-vs-output token proportion — the ratio that
// makes the case that output-side compression is a rounding error. Output is
// drawn to scale (a sliver), which is the point.
func writeRatioSVG(path string, input, output int64) error {
	total := input + output
	if total == 0 {
		return fmt.Errorf("spend --svg: no tokens in window")
	}
	ratio := "—"
	if output > 0 {
		ratio = fmt.Sprintf("%d:1", input/output)
	}
	pct := func(v int64) string { return fmt.Sprintf("%.2f%%", 100*float64(v)/float64(total)) }
	bars := []svgchart.Bar{
		{Label: "Input (context re-sent every turn)", Display: pct(input), Frac: float64(input) / float64(total), Highlight: true},
		{Label: "Output (the model’s reply)", Display: pct(output), Frac: float64(output) / float64(total), Note: "drawn to scale — a hairline"},
	}
	svg := svgchart.HBars("Input vs. output tokens, on real usage — "+ratio, bars, svgchart.Options{
		Caption: "tokenops spend",
	})
	return os.WriteFile(path, []byte(svg), 0o644)
}

// newSpendCmd builds the `tokenops spend` subcommand. It surfaces three
// related views the operator typically wants alongside each other:
//
//   - headline summary (requests, tokens, cost) over the window;
//   - top consumers by group (model / provider / workflow / agent);
//   - burn rate (last 24h cost) and an optional 7-day forecast.
//
// The single command keeps the CLI footprint small. Sub-flags (--forecast,
// --burn, --top) decide which sections render.
func newSpendCmd(rf *rootFlags) *cobra.Command {
	var (
		dbPath        string
		groupBy       string
		topN          int
		sinceFlag     string
		untilFlag     string
		showForecast  bool
		forecastDays  int
		jsonOut       bool
		hideSparkline bool
		includeSrcs   []string
		svgFile       string
	)
	cmd := &cobra.Command{
		Use:   "spend",
		Short: "What you spent, where it went, and where it is heading",
		Long: `spend reads the local event store and prints a summary of the LLM
spend within the selected window. It surfaces:

  - headline tokens / cost
  - top consumers grouped by --by (model, provider, workflow, agent); or
    --by commit, or --by project | client | cost_center for the spend each
    allocation tag carries (allocation.rules in config.yaml)
  - 24h burn rate, with an hourly sparkline
  - optional 7-day spend forecast (--forecast)`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig(rf)
			if err != nil {
				return err
			}
			path, err := resolveStorageReadPath(dbPath, cfg.Storage.Path)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			store, err := openStoreForRead(ctx, path)
			if err != nil {
				return fmt.Errorf("open event store: %w", err)
			}
			defer func() { _ = store.Close() }()

			byCommit := groupBy == "commit"
			tagKey, byTag := allocationKey(groupBy)
			var group spending.Group
			if !byCommit && !byTag {
				group, err = parseGroup(groupBy)
				if err != nil {
					return err
				}
			}
			f := spending.Window{}
			if sinceFlag != "" {
				since, err := parseSince(sinceFlag)
				if err != nil {
					return fmt.Errorf("--since: %w", err)
				}
				f.Since = since
			} else {
				// Default window: last 7 days. --forecast projects its own
				// daily history (spending.ForecastSpend), as the forecast
				// tool does, whatever this window.
				f.Since = time.Now().Add(-7 * 24 * time.Hour)
			}
			if untilFlag != "" {
				until, err := time.Parse(time.RFC3339, untilFlag)
				if err != nil {
					return fmt.Errorf("--until: %w", err)
				}
				f.Until = until
			}
			f.IncludeSources = resolveIncludeSources(cmd.ErrOrStderr(), includeSrcs)

			spendEng, err := buildSpendEngine(cfg)
			if err != nil {
				return err
			}
			agg := spending.NewAggregator(store, spendEng)
			if byCommit {
				return runSpendByCommit(cmd, agg, f, jsonOut)
			}
			if byTag {
				return runSpendByTag(cmd, agg, f, tagKey, cfg.AllocationRules(), jsonOut)
			}
			report, err := spending.SpendReport(ctx, agg, spending.ReportQuery{
				Filter: f, Group: group, Top: topN, Forecast: showForecast, Horizon: forecastDays,
				ForecastFrom: f.Until,
			}, time.Now())
			if err != nil {
				return err
			}
			summary := report.Totals

			view := spendView{
				Window:        spending.WindowLabel(f),
				Currency:      spendEng.Currency(),
				Summary:       summary,
				GroupRows:     report.Top,
				GroupBy:       string(group),
				BurnRate24h:   report.BurnCost,
				BurnTokens24h: report.BurnTokens,
				BurnSeries:    report.Burn,
				Forecast:      report.Forecast,
				ForecastToks:  report.ForecastTokens,
				ForecastNote:  report.ForecastNote,
				HideSparkline: hideSparkline,
			}
			rate, rateOK, rateWarning := fxrate.Resolve(ctx, cfg.Money, time.Now())
			if rateWarning != "" {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s\n", rateWarning)
			}
			fillPlanCost(&view, cfg.Plans, cfg.Money.Currency, rate, rateOK, f.Since, f.Until)
			if svgFile != "" {
				if err := writeRatioSVG(svgFile, summary.InputTokens, summary.OutputTokens); err != nil {
					return err
				}
				fmt.Fprintf(cmd.ErrOrStderr(), "wrote %s\n", svgFile)
			}
			if jsonOut {
				return writeSpendJSON(cmd.OutOrStdout(), view)
			}
			return writeSpendText(cmd.OutOrStdout(), view)
		},
	}
	cmd.Flags().StringVar(&svgFile, "svg", "", "also write an input-vs-output ratio chart (ratio.svg) to this file")
	cmd.Flags().StringVar(&dbPath, "db", "", "path to events.db (defaults to config.storage.path)")
	cmd.Flags().StringVar(&groupBy, "by", "model", "group top consumers by: model | provider | workflow | agent | session | subagent (the session itself, or each kind of subagent) | commit (the work that led to each of your commits) | project | client | cost_center (your allocation rules)")
	cmd.Flags().IntVar(&topN, "top", 5, "number of top consumers to print")
	cmd.Flags().StringVar(&sinceFlag, "since", "", "lower bound (RFC3339 or duration; default 7d)")
	cmd.Flags().StringVar(&untilFlag, "until", "", "upper bound (RFC3339 timestamp)")
	cmd.Flags().BoolVar(&showForecast, "forecast", false, "include a spend forecast section")
	cmd.Flags().IntVar(&forecastDays, "forecast-days", 7, "forecast horizon in days")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON instead of text")
	cmd.Flags().BoolVar(&hideSparkline, "no-sparkline", false, "suppress the burn sparkline")
	cmd.Flags().StringSliceVar(&includeSrcs, "include-source", nil,
		"re-admit an excluded event source (repeatable, comma-separated): mcp-session")
	cmd.AddCommand(newSpendClaudeCodeCmd(rf))
	cmd.AddCommand(newSpendExportCmd(rf))
	cmd.AddCommand(newSpendUnitsCmd(rf), newSpendPRBatchCmd(rf))
	cmd.AddCommand(newSpendWasteCmd(rf))
	return cmd
}

// --- view + helpers -----------------------------------------------------

type spendView struct {
	Window      string          `json:"window"`
	Currency    string          `json:"currency"`
	Summary     spending.Totals `json:"summary"`
	GroupBy     string          `json:"group_by"`
	GroupRows   []spending.Row  `json:"top"`
	BurnRate24h float64         `json:"burn_rate_24h"`
	// BurnTokens24h is the same window measured in tokens. On a
	// subscription BurnRate24h is structurally zero, so this is the only
	// burn figure with signal.
	BurnTokens24h int64                 `json:"burn_tokens_24h"`
	BurnSeries    []spending.Row        `json:"burn_series"`
	Forecast      []spending.Prediction `json:"forecast,omitempty"`
	// ForecastToks projects the same horizon in tokens — the series that
	// stays meaningful when spend is plan-covered.
	ForecastToks []spending.Prediction `json:"forecast_tokens,omitempty"`
	// ForecastNote explains a missing or flat forecast.
	ForecastNote  string `json:"forecast_note,omitempty"`
	HideSparkline bool   `json:"-"`
	// Plans is what the subscriptions in force cost over the window,
	// prorated across switches: your own prices where you gave them, the
	// catalog's US list prices otherwise.
	Plans []planswitch.ProviderCost `json:"plans,omitempty"`
	// PlanCost totals them in PlanCurrency; PlanComplete is false when a
	// plan could not be priced, so the total understates it.
	PlanCost     float64 `json:"plan_cost,omitempty"`
	PlanCurrency string  `json:"plan_currency,omitempty"`
	PlanComplete bool    `json:"plan_complete,omitempty"`
	// ValuePerPlanUnit is the API-equivalent value per unit of plan cost,
	// both in PlanCurrency. Zero when there is no rate to compare them.
	ValuePerPlanUnit float64 `json:"value_per_plan_unit,omitempty"`
	// PlanListPriced is true when some period fell back to a list price.
	PlanListPriced bool `json:"plan_list_priced,omitempty"`
	// Display is the window's money in the operator's currency, with the
	// rate it was converted at. Absent when that currency is USD or no
	// rate is available.
	Display *money.Display `json:"display,omitempty"`
	// Rate converts the dollar figures for text output.
	Rate money.Rate `json:"-"`
}

// money renders a US-dollar amount in the operator's currency when one
// is set and a rate is known, and as before otherwise.
func (v spendView) money(usd float64) string {
	if s, ok := money.Format(v.Rate, usd); ok {
		return s
	}
	return fmtMoney(usd, v.Currency)
}

// moneyWithUSD is money plus the dollar figure it came from, for the
// summary lines where the source amount matters.
func (v spendView) moneyWithUSD(usd float64) string {
	if s, ok := money.Format(v.Rate, usd); ok {
		return fmt.Sprintf("%s (%.2f USD)", s, usd)
	}
	return fmtMoney(usd, v.Currency)
}

// planCosts prices the plans in force over the window, from the plan
// history and the configured bindings. A history that cannot be read
// yields nothing rather than failing the spend report.
func planCosts(current map[string]string, since, until time.Time, fx planswitch.FX) []planswitch.ProviderCost {
	if until.IsZero() {
		until = time.Now()
	}
	file, err := planhistory.Default()
	if err != nil {
		return nil
	}
	h, err := file.Load()
	if err != nil {
		return nil
	}
	return planswitch.Cost(h, current, since, until, fx)
}

func parseGroup(s string) (spending.Group, error) {
	if g, ok := spending.GroupOf(strings.ToLower(s)); ok {
		return g, nil
	}
	return "", fmt.Errorf("unknown --by value %q (use model|provider|workflow|agent|session|subagent)", s)
}

// groupKeyLabel is how a top-consumer key reads. Grouped by subagent, an
// empty key is the session's own turns rather than an unknown one.
func groupKeyLabel(by, key string) string {
	switch {
	case key != "":
		return key
	case strings.EqualFold(by, "subagent"):
		return "(the session itself)"
	}
	return "(unknown)"
}

// sharePct is a 0-to-1 share as a whole percentage, or a dash when it is
// absent.
func sharePct(s *float64) string {
	if s == nil {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", 100**s)
}

// sparklineFromRows renders a unicode block-bar sparkline scaled to the
// row series' max cost. Empty series renders an empty string.
func sparklineFromRows(rows []spending.Row) string {
	return sparklineFromRowsBy(rows, func(r spending.Row) float64 { return r.CostUSD })
}

// sparklineFromRowsBy renders rows through an arbitrary accessor. The
// cost accessor flattens to the baseline bar for plan-covered traffic —
// every row bills $0.00 — so callers plot tokens instead when that is
// the series carrying the variation.
func sparklineFromRowsBy(rows []spending.Row, value func(spending.Row) float64) string {
	if len(rows) == 0 {
		return ""
	}
	bars := []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}
	maxV := 0.0
	for _, r := range rows {
		if v := value(r); v > maxV {
			maxV = v
		}
	}
	if maxV == 0 {
		return strings.Repeat(string(bars[0]), len(rows))
	}
	out := make([]rune, len(rows))
	for i, r := range rows {
		idx := int(value(r) / maxV * float64(len(bars)-1))
		if idx >= len(bars) {
			idx = len(bars) - 1
		}
		if idx < 0 {
			idx = 0
		}
		out[i] = bars[idx]
	}
	return string(out)
}

// --- text rendering ----------------------------------------------------

func writeSpendText(w io.Writer, v spendView) error {
	fmt.Fprintf(w, "Spend report — %s\n", v.Window)
	fmt.Fprintf(w, "  requests:        %d\n", v.Summary.Requests)
	fmt.Fprintf(w, "  input tokens:    %d\n", v.Summary.InputTokens)
	fmt.Fprintf(w, "  output tokens:   %d\n", v.Summary.OutputTokens)
	fmt.Fprintf(w, "  total tokens:    %d\n", v.Summary.TotalTokens)
	fmt.Fprintf(w, "  total spend:     %s\n", v.moneyWithUSD(v.Summary.CostUSD))
	if v.Summary.APIEquivalentUSD > v.Summary.CostUSD {
		fmt.Fprintf(w, "  api equivalent:  %s (plan-covered usage at list price)\n",
			v.moneyWithUSD(v.Summary.APIEquivalentUSD))
	}
	if v.PlanCost > 0 {
		note := "your prices, prorated"
		if v.PlanListPriced {
			note = "prorated; US list price where you gave none"
		}
		if !v.PlanComplete {
			note += "; a plan with no price or rate is left out"
		}
		fmt.Fprintf(w, "  plans:           %.2f %s (%s)\n", v.PlanCost, v.PlanCurrency, note)
		switch {
		case v.ValuePerPlanUnit > 0:
			fmt.Fprintf(w, "  value per plan %s: %.1fx (api equivalent / plans)\n", v.PlanCurrency, v.ValuePerPlanUnit)
		case v.PlanCost < minPlanCostForRatio:
			// Too little plan in the window to compare against.
		case v.Summary.APIEquivalentUSD > 0:
			fmt.Fprintln(w, "  value per plan:  no exchange rate, so dollar usage cannot be compared with your plans")
		}
	}
	if note := v.Rate.Note(); note != "" {
		fmt.Fprintf(w, "  rate:            %s; converted amounts move with it\n", note)
	}
	// Plot whichever series actually varies: cost is a flat zero for
	// plan-covered traffic, so a cost-keyed sparkline would report calm
	// under any load.
	metric := func(r spending.Row) float64 { return r.CostUSD }
	if v.BurnRate24h == 0 && v.BurnTokens24h > 0 {
		metric = func(r spending.Row) float64 { return float64(r.TotalTokens) }
	}
	// Same again: "0.0000 USD / 874275305 tokens" spends its first half
	// saying nothing. On a plan-covered window the tokens are the burn.
	if v.BurnRate24h == 0 && v.BurnTokens24h > 0 {
		fmt.Fprintf(w, "  burn rate (24h): %d tokens (plan-covered, so $0 at the margin)", v.BurnTokens24h)
	} else {
		fmt.Fprintf(w, "  burn rate (24h): %s / %d tokens",
			v.money(v.BurnRate24h), v.BurnTokens24h)
	}
	if !v.HideSparkline {
		if line := sparklineFromRowsBy(v.BurnSeries, metric); line != "" {
			fmt.Fprintf(w, "  %s", line)
		}
	}
	fmt.Fprintln(w)

	if unpriced := v.Summary.Unpriced; len(unpriced) > 0 {
		head := fmt.Sprintf("no API rate for %d model(s)", len(unpriced))
		if slices.ContainsFunc(unpriced, func(u spending.UnpricedModel) bool { return u.Reason != "" }) {
			head = fmt.Sprintf("no price for some usage (%s)", spending.UnpricedWhy(unpriced))
		}
		fmt.Fprintf(w, "\n⚠ %s: API-equivalent is incomplete, an estimate that leaves their usage out; metered cost may omit it too (plan-covered usage still costs $0 at the margin):\n", head)
		for _, u := range unpriced {
			why := ""
			if u.Reason == spending.ReasonPromptLengthUnknown {
				why = "; summed usage, prompt lengths unknown"
			}
			fmt.Fprintf(w, "    %s/%s (%d requests%s)\n", u.Provider, u.Model, u.Requests, why)
		}
		if spending.RateMissing(unpriced) {
			fmt.Fprintln(w, "  update pricing only when authoritative provider rates are available")
		}
	}

	if len(v.GroupRows) > 0 {
		fmt.Fprintf(w, "\nTop consumers by %s:\n", v.GroupBy)
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		// Same reasoning as the sparkline above: on a plan-covered window
		// COST is a column of zeros, so the figure that separates the rows
		// is the list-price equivalent. Shown only when it differs, so a
		// metered deployment does not get a duplicate column.
		showEquiv := groupRowsHaveEquivalent(v.GroupRows)
		// CACHE READ is the share of the row's input read from the
		// prompt cache: low where a session or project keeps rebuilding it.
		header := "RANK\tKEY\tREQS\tIN TOK\tCACHE READ\tOUT TOK\tCOST"
		if showEquiv {
			header += "\tAPI EQUIV"
		}
		fmt.Fprintln(tw, header)
		for i, r := range v.GroupRows {
			key := groupKeyLabel(v.GroupBy, r.GroupKey)
			line := fmt.Sprintf("%d\t%s\t%d\t%d\t%s\t%d\t%s",
				i+1, truncate(key, 32), r.Requests, r.InputTokens, sharePct(r.CacheReadShare), r.OutputTokens,
				v.money(r.CostUSD),
			)
			if showEquiv {
				line += "\t" + v.money(r.APIEquivalentUSD)
			}
			fmt.Fprintln(tw, line)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}

	// A history that cost nothing has no dollar forecast to show. A zero
	// forecast from a history that did cost something is an answer, and
	// is tabulated: nothing is expected on those days.
	unbilled := len(v.Forecast) > 0 && spending.AllZero(v.Forecast) && v.ForecastNote != ""
	if len(v.Forecast) > 0 && !unbilled {
		fmt.Fprintf(w, "\nForecast (next %d points):\n", len(v.Forecast))
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "WHEN\tEXPECTED\tLOW\tHIGH")
		for _, p := range v.Forecast {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n",
				p.At.Format("2006-01-02"),
				v.money(p.Value),
				v.money(p.Lower),
				v.money(p.Upper),
			)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}

	if unbilled {
		fmt.Fprintln(w, "\nNo USD forecast: this window is plan-covered, so every historical point is $0 "+
			"and a forecast of it would be seven rows of zero with confidence bands. The token forecast below is the real one.")
	}

	if len(v.Forecast) == 0 && v.ForecastNote != "" {
		fmt.Fprintf(w, "\nNo forecast: %s.\n", v.ForecastNote)
	}

	if len(v.ForecastToks) > 0 {
		fmt.Fprintf(w, "\nToken forecast (next %d points):\n", len(v.ForecastToks))
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "WHEN\tEXPECTED\tLOW\tHIGH")
		for _, p := range v.ForecastToks {
			fmt.Fprintf(tw, "%s\t%.0f\t%.0f\t%.0f\n",
				p.At.Format("2006-01-02"), p.Value, p.Lower, p.Upper)
		}
		if err := tw.Flush(); err != nil {
			return err
		}
	}
	return nil
}

func writeSpendJSON(w io.Writer, v spendView) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

// groupRowsHaveEquivalent reports whether the list-price equivalent says
// something the cost column does not — i.e. the window is plan-covered.
func groupRowsHaveEquivalent(rows []spending.Row) bool {
	for _, r := range rows {
		if r.APIEquivalentUSD > r.CostUSD {
			return true
		}
	}
	return false
}

// fillPlanCost prices the plans over the window in the operator's
// currency and compares the usage's list-price value with it.
func fillPlanCost(v *spendView, current map[string]string, currency string, rate money.Rate, rateOK bool, since, until time.Time) {
	conv := planswitch.FX{Currency: currency}
	if rateOK {
		conv.PerUSD = rate.PerUSD
		v.Rate = rate
		v.Display = money.Show(rate, v.Summary.CostUSD, v.Summary.APIEquivalentUSD)
	}
	v.Plans = planCosts(current, since, until, conv)
	v.PlanCost, v.PlanComplete = planswitch.Total(v.Plans)
	v.PlanCurrency = strings.ToUpper(strings.TrimSpace(currency))
	if v.PlanCurrency == "" {
		v.PlanCurrency = "USD"
	}
	for _, p := range v.Plans {
		for _, period := range p.Periods {
			if period.Source == "list" {
				v.PlanListPriced = true
			}
		}
	}
	// A ratio over a few cents of plan, a plan bound minutes into the
	// window, reads as a 138x return that nobody earned. Below one unit
	// of currency there is no plan cost to compare with.
	if value, ok := conv.FromUSD(v.Summary.APIEquivalentUSD); ok && v.PlanCost >= minPlanCostForRatio {
		v.ValuePerPlanUnit = value / v.PlanCost
	}
}

// minPlanCostForRatio is the smallest plan cost, in the report's currency,
// that value per plan unit is computed against.
const minPlanCostForRatio = 1.0
