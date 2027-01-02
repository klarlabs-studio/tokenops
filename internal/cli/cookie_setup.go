package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"go.klarlabs.de/tokenops/internal/capability/providersetup"
	"go.klarlabs.de/tokenops/internal/capability/usagemeter"
	"go.klarlabs.de/tokenops/internal/infra/browsercookie"
)

// meterBaseURL overrides claude.ai's address for the verification request.
// Empty in production, which leaves the client on https://claude.ai.
//
// It exists because the refusal tests used to reach the live internet: they
// sent a bogus key to claude.ai and asserted on whatever came back, so they
// passed from a laptop, where Anthropic answers 401, and failed from CI,
// where Cloudflare answers its bot check first. A test of how this command
// reports a refusal should not depend on which IP runs it.
var meterBaseURL string

// newVendorUsageSetupCmd walks an operator through wiring the claude.ai
// cookie poller, and proves it works before writing anything.
//
// `vendor-usage enable claude-subscription --session-key ...` already existed
// and is the wrong shape for this particular source. It writes the key and
// reports success without ever contacting Anthropic, so a mistyped or
// expired cookie surfaces as nothing at all — the poller simply logs
// "Usage() failed" on every tick into a file nobody reads. One machine
// accumulated 3,019 of those.
//
// It is also the only source whose credential has to be fished out of
// browser devtools, which is four clicks the help text can describe and a
// flag cannot.
func newVendorUsageSetupCmd() *cobra.Command {
	var (
		noRestartFlag bool
		browser       string
		paste         bool
		pasteRequest  bool
		org           string
		scope         string
		noKeychain    bool
		keychainFlag  bool
		useAppLogin   bool
		revokeLogin   bool
	)
	cmd := &cobra.Command{
		Use:   "setup claude-subscription|claude-code|<provider>",
		Short: "Connect a usage source (Claude's plan windows, a vendor account), and verify it",
		Long: `setup connects the claude.ai session cookie that carries Anthropic's own
utilisation percentages — the 5-hour and 7-day windows shown in the app.

It is the only authoritative reading TokenOps can get for a Claude
subscription: everything else is estimated from message counts against a
published cap. The cookie is read locally, sent only to claude.ai, and
stored in your config file.

The session key is verified against Anthropic before anything is written,
so a mistyped or expired cookie fails here rather than silently producing
no data. After setup, TokenOps restarts its supervised daemon automatically;
the MCP server observes the updated config without a client restart.

setup claude-code reads the windows with Claude Code's own sign-in instead
(opt-in, ADR 0011): the token Claude Code keeps in ~/.claude/.credentials.json,
or, with --keychain on macOS, in the Keychain, which asks you to allow it. The token is held
in memory only, sent only to api.anthropic.com, and never refreshed by
TokenOps; Claude Code renews it when it runs. Nothing is written to your
config but the switch.

setup <provider> connects any other vendor account TokenOps reads
(openrouter, zai, kimi, ...: see the provider list in the docs) for which
no harness or environment variable already holds a key. It asks for the
API key without echoing it, or, for a vendor read with a browser session,
reads the session from your browser (macOS may ask to allow the Keychain
read; --paste types it instead). The credential is read once against the
vendor before anything is written, then stored in your config file and
sent only to that vendor. The daemon never reads a browser with a prompt.

For a gateway (sub2api, LiteLLM, Aixy, ...) it asks for the gateway's
address and then the key, and reads it only there. For a provider read
with its vendor's own credentials on this machine (bedrock: AWS's
environment, or its profile: keys, an SSO sign-in cached by aws sso login,
or an assume-role profile; never the AWS CLI, never a prompt) it asks nothing: it checks them
once and stores only that the daemon may read them, never the credential.

--use-app-login reads a provider with another application's own sign-in
on this machine instead (the kilo CLI's auth.json, Hugging Face's token
file, ...; ADR 0013). Nothing another application owns is read without
it: setup first prints exactly which file, Keychain item or process is
read, which field, and the one host the token is sent to, and asks. It
then reads it once against the vendor and records only the grant
(vendor_usage.grants.<provider>); the daemon re-reads the item read-only
as it polls, never writes, refreshes or logs it, and reads a Keychain
item only without a prompt. --revoke-app-login removes the grant.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 && strings.EqualFold(args[0], "claude-code") {
				return runClaudeCodeSetup(cmd, configFlag(cmd), !noRestartFlag, keychainFlag)
			}
			if useAppLogin || revokeLogin {
				if len(args) != 1 {
					return errors.New("name the provider: setup <provider> --use-app-login")
				}
				opts := providerSetupOptions{configPath: configFlag(cmd), restart: !noRestartFlag}
				if revokeLogin {
					return runAppLoginRevoke(cmd, strings.ToLower(strings.TrimSpace(args[0])), opts)
				}
				p, ok := providersetup.Lookup(args[0])
				if !ok {
					return fmt.Errorf("no provider %q reads another application's sign-in", args[0])
				}
				return runAppLoginSetup(cmd, p, opts)
			}
			if len(args) == 1 && !isClaudeSubscriptionSource(args[0]) {
				if p, ok := providersetup.Lookup(args[0]); ok {
					if p.AppLoginOnly {
						return fmt.Errorf("%s is read only with another application's sign-in: run setup %s --use-app-login to see exactly what would be read, and grant it", p.Name, p.ID)
					}
					return runProviderSetup(cmd, p, providerSetupOptions{
						configPath: configFlag(cmd), restart: !noRestartFlag, browser: browser, paste: paste,
						scope: scope, scopeSet: cmd.Flags().Changed("scope"),
					})
				}
				if cmd.Flags().Changed("scope") {
					return fmt.Errorf("--scope is for a provider whose reader takes one (kilo, v0); got %q", args[0])
				}
				return fmt.Errorf("setup covers claude-subscription, claude-code and %s; got %q",
					strings.Join(providersetup.IDs(), ", "), args[0])
			}
			return runCookieSetup(cmd, cookieSetupOptions{
				configPath:   configFlag(cmd),
				restart:      !noRestartFlag,
				browser:      browser,
				paste:        paste,
				pasteRequest: pasteRequest,
				org:          org,
			})
		},
	}
	cmd.Flags().StringVar(&browser, "browser", "",
		"read the cookie from this browser instead of searching ("+strings.Join(browsercookie.Names(), ", ")+")")
	cmd.Flags().BoolVar(&paste, "paste", false,
		"skip the browser and paste the session key at a prompt")
	cmd.Flags().BoolVar(&pasteRequest, "paste-request", false,
		"paste a copied claude.ai usage request instead of reading browser storage")
	cmd.MarkFlagsMutuallyExclusive("paste", "paste-request")
	cmd.Flags().StringVar(&org, "org", "",
		"organization to meter, by name or id (default: the one reporting usage)")
	cmd.Flags().StringVar(&scope, "scope", "",
		"<provider>: read this scope instead of the key's default (kilo: an organisation ID; v0: a project ID or slug); \"\" clears it")
	cmd.Flags().BoolVar(&keychainFlag, "keychain", false,
		"claude-code: also read Claude Code's sign-in from the macOS Keychain (macOS asks first)")
	// --no-keychain was the opt-out while the Keychain was read by default;
	// it is now what happens without --keychain.
	cmd.Flags().BoolVar(&noKeychain, "no-keychain", false, "")
	_ = cmd.Flags().MarkDeprecated("no-keychain", "the Keychain is read only with --keychain now")
	cmd.Flags().BoolVar(&useAppLogin, "use-app-login", false,
		"<provider>: read it with another application's own sign-in on this machine; shows exactly what is read and asks first")
	cmd.Flags().BoolVar(&revokeLogin, "revoke-app-login", false,
		"<provider>: stop reading another application's sign-in for it")
	cmd.MarkFlagsMutuallyExclusive("use-app-login", "revoke-app-login")
	addNoRestartFlag(cmd, &noRestartFlag)
	return cmd
}

// cookieSetupOptions are the choices setup was given.
type cookieSetupOptions struct {
	configPath string
	restart    bool
	// browser limits the search to one browser; empty searches all.
	browser string
	// paste skips the browser entirely and asks for the key.
	paste bool
	// pasteRequest imports only bounded authentication metadata from a
	// content-free /usage request copied from browser developer tools.
	pasteRequest bool
	// org names the organization to meter; empty picks the one that
	// reports usage.
	org string
}

func runCookieSetup(cmd *cobra.Command, opts cookieSetupOptions) error {
	out := cmd.OutOrStdout()
	fmt.Fprintln(out, "Connecting claude.ai's usage meter.")

	session, err := cookieSetupKey(cmd, opts)
	if err != nil {
		return err
	}
	key := session.key
	if key == "" {
		return errors.New("no session key entered; nothing was written")
	}
	if session.browser != "" {
		fmt.Fprintf(out, "\nRead the claude.ai session from %s. It is sent only to claude.ai, and stored in your local config.\n", session.browser)
	}
	fmt.Fprintln(out)
	fmt.Fprint(out, sentReport(session, time.Now()))

	ctx, cancel := context.WithTimeout(cmd.Context(), 30*time.Second)
	defer cancel()

	fmt.Fprintln(out)
	progress := startActivity(cmd.ErrOrStderr(), "Checking credentials with Anthropic")
	// Pick the organization that reports usage rather than asking. An
	// account holds several — a personal one, a Console API one, an
	// Enterprise one — and only some carry a usage meter at all, so the
	// question put a choice to the operator that the data already answers.
	conn, err := usagemeter.Verify(ctx, session.meterSession(), opts.org, meterBaseURL)
	if err != nil {
		progress.failure("Anthropic verification failed")
	} else {
		progress.success("Anthropic credentials verified")
	}
	if advice := refusalAdvice(err, session); advice != nil {
		return advice
	}
	switch {
	case errors.Is(err, usagemeter.ErrNothingToMeter):
		return fmt.Errorf("%w — none of this account's organizations reports usage limits. "+
			"Nothing was written", err)
	case err != nil:
		return fmt.Errorf("that key was not accepted: %w\n  "+
			"session cookies rotate — if the browser session is old, sign in to claude.ai again. "+
			"Nothing was written", err)
	}
	org, usage := conn.Org, conn.Usage
	if len(conn.Orgs) > 1 {
		fmt.Fprintf(out, "This account has %d organizations; %q is the one reporting usage (--org picks another).\n",
			len(conn.Orgs), org.Name)
	}

	if !usage.HasSignal() {
		return fmt.Errorf("the key works, but Anthropic reports no usage limits for %q — nothing to meter there. "+
			"If you belong to another organization, run setup again and choose it. Nothing was written", org.Name)
	}
	fmt.Fprintf(out, "\nConnected to %s. Anthropic reports:\n", org.Name)
	for _, line := range usage.Summary() {
		fmt.Fprintln(out, "  "+line)
	}
	if usage.UsageBilledOnly() {
		fmt.Fprintf(out, "  (%s reports no 5-hour or 7-day windows and is billed by usage: TokenOps meters its spend against the monthly limit)\n", org.Name)
	}
	if len(usage.Unrecognised) > 0 {
		fmt.Fprintf(out, "  (also returned, in a shape this version cannot read: %s — skipped, not shown as zero)\n",
			strings.Join(usage.Unrecognised, ", "))
	}

	path, err := resolveMutableConfigPath(opts.configPath)
	if err != nil {
		return err
	}
	cfg, err := readMutableConfig(path)
	if err != nil {
		return err
	}
	usagemeter.Apply(&cfg, session.meterSession(), conn)
	if err := writeMutableConfig(path, cfg); err != nil {
		return err
	}
	fmt.Fprintf(out, "\nwrote %s\n", path)
	fmt.Fprintln(out, "These readings now replace the estimated window in `plan headroom` and the coach.")
	if session.browser != "" {
		fmt.Fprintf(out, "The daemon will keep reading the session from %s as it polls; macOS asks to allow that once per installed version.\n", session.browser)
	}
	// serve watches config.yaml and swaps its snapshot in-process, so only the
	// ingestion daemon needs a restart. Asking the operator to restart their
	// MCP host here was both unnecessary and disruptive.
	applyRestart(out, path, opts.restart, false)
	return nil
}

// chooseOrg asks which organization to meter when the account has several.
// Picking silently would meter the wrong workspace on exactly the accounts

// readSecret reads a credential without echoing it.
//
// Without this the key lands in the terminal scrollback of whoever is
// watching, which is the same exposure as putting it in a flag and the
// reason this command exists rather than another flag.
//
// A non-terminal stdin (a pipe, CI) falls back to a plain read: there is no
// echo to suppress, and refusing would break scripted setup.
func readSecret(cmd *cobra.Command, question string) (string, error) {
	fmt.Fprint(cmd.OutOrStdout(), question)
	in, ok := cmd.InOrStdin().(*os.File)
	if ok && term.IsTerminal(int(in.Fd())) {
		b, err := term.ReadPassword(int(in.Fd()))
		fmt.Fprintln(cmd.OutOrStdout())
		if err != nil {
			return "", fmt.Errorf("read session key: %w", err)
		}
		return string(b), nil
	}
	return readRest(cmd.InOrStdin())
}

func readRest(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("read input: %w", err)
	}
	return line, nil
}

// browserSession is what the browser gave us: the session, the clearance
// cookie that proves it passed claude.ai's bot check, and the agent string
// that cookie is bound to.
// meterSession is s as the usage-meter capability takes it.
func (s browserSession) meterSession() usagemeter.Session {
	return usagemeter.Session{
		Key: s.key, Clearance: s.clearance, UserAgent: s.userAgent,
		BrowserHeaders: s.browserHeaders, BrowserCookies: s.browserCookies,
		Browser: s.browser, OrgID: s.orgID,
	}
}

// keychainNotice says, before macOS asks, which Keychain item the browser
// read opens and what for, so the prompt is one the operator expected.
const keychainNotice = `macOS may ask to let tokenops read your browser's "Safe Storage" item from the Keychain
("Chrome Safe Storage", "Arc Safe Storage", ...): it is the key the browser encrypts its cookies
with. TokenOps uses it to read two claude.ai cookies, sessionKey and cf_clearance, and nothing else.
Choose Always Allow to let the daemon read them again when claude.ai renews the session: it reads
without ever asking, and when macOS would ask (after a TokenOps upgrade) it skips the read and
TokenOps tells you to run this again. --paste skips the browser and the Keychain.`

type browserSession struct {
	key            string
	clearance      string
	userAgent      string
	browserHeaders map[string]string
	browserCookies map[string]string
	browser        string
	orgID          string
	// copied is set when the session came from a pasted copy of the
	// browser's own request (--paste-request).
	copied bool
	// clearanceUpdated is when the browser last wrote the clearance,
	// where its store records that; zero otherwise.
	clearanceUpdated time.Time
	// clearanceWithheld says why the browser's clearance is not sent:
	// TokenOps could not tell the User-Agent it is bound to.
	clearanceWithheld string
}

// cookieSetupKey gets the session key without making the operator handle it
// where that is possible: the browser they are signed in with already holds
// it. macOS asks them to allow the keychain read; that prompt is the
// consent, and it replaces finding a value in devtools and pasting it into
// a terminal. Returns the key and where it came from ("" when pasted).
func cookieSetupKey(cmd *cobra.Command, opts cookieSetupOptions) (browserSession, error) {
	out := cmd.OutOrStdout()
	if opts.pasteRequest {
		fmt.Fprintln(out, requestImportInstructions)
		raw, err := readCopiedRequest(cmd, "\nPaste copied cURL request: ")
		if err != nil {
			return browserSession{}, err
		}
		s, err := parseUsageRequest(raw)
		s.copied = err == nil
		return s, err
	}
	if !opts.paste {
		if _, err := os.UserHomeDir(); err == nil {
			fmt.Fprintln(out, "\nLooking for your claude.ai session in a local browser.")
			fmt.Fprintln(out, keychainNotice)
			// An operator is watching this one: give them time to find the
			// dialog macOS puts up, rather than falling to the paste path
			// while they are still looking for it.
			s, err := usagemeter.FromBrowser(cmd.Context(), opts.browser, browsercookie.InteractiveKeychainWait, keychainDisabled(opts.configPath))
			switch {
			case err == nil:
				return browserSession{key: s.Key, clearance: s.Clearance, userAgent: s.UserAgent, browser: s.Browser,
					clearanceUpdated: s.ClearanceUpdated, clearanceWithheld: s.ClearanceWithheld}, nil
			case errors.Is(err, usagemeter.ErrNotFound):
				fmt.Fprintln(out, "No claude.ai session found in a local browser — sign in there, or paste the key below.")
			default:
				fmt.Fprintf(out, "Could not read it from the browser: %v\n", err)
			}
		}
	}
	fmt.Fprintln(out, "\nTokenOps needs the session cookie your browser already holds:")
	fmt.Fprintln(out, "  1. open https://claude.ai and sign in")
	fmt.Fprintln(out, "  2. open developer tools (⌥⌘I on macOS, F12 elsewhere)")
	fmt.Fprintln(out, "  3. Application → Storage → Cookies → https://claude.ai")
	fmt.Fprintln(out, "  4. copy the value of the `sessionKey` row (it starts sk-ant-sid...)")
	fmt.Fprintln(out, "  Tip: if macOS blocks browser storage or Cloudflare refuses the request, use --paste-request.")
	fmt.Fprintln(out, "\nIt is sent only to claude.ai, and stored in your local config.")
	key, err := readSecret(cmd, "\nPaste sessionKey: ")
	if err != nil {
		return browserSession{}, err
	}
	return browserSession{key: strings.TrimSpace(key)}, nil
}

const maxCopiedRequestBytes = 1 << 20

// readCopiedRequest keeps interactive credential input hidden, while reading
// the complete command from a pipe. Chrome's "Copy as cURL" output is
// multiline, so the ordinary single-line secret reader truncates it before
// the cookie flags when stdin is piped from a clipboard command.
func readCopiedRequest(cmd *cobra.Command, prompt string) (string, error) {
	fmt.Fprint(cmd.OutOrStdout(), prompt)
	in, ok := cmd.InOrStdin().(*os.File)
	if ok && term.IsTerminal(int(in.Fd())) {
		var lines []string
		for {
			b, err := term.ReadPassword(int(in.Fd()))
			if err != nil {
				fmt.Fprintln(cmd.OutOrStdout())
				return "", fmt.Errorf("read copied request: %w", err)
			}
			line := string(b)
			lines = append(lines, line)
			if !curlLineContinues(line) {
				break
			}
		}
		fmt.Fprintln(cmd.OutOrStdout())
		return strings.Join(lines, "\n"), nil
	}

	b, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), maxCopiedRequestBytes+1))
	if err != nil {
		return "", fmt.Errorf("read copied request: %w", err)
	}
	if len(b) > maxCopiedRequestBytes {
		return "", errors.New("copied request is too large; nothing was written")
	}
	if len(b) == 0 {
		return "", errors.New("read copied request: empty input")
	}
	return string(b), nil
}

func curlLineContinues(line string) bool {
	return strings.HasSuffix(strings.TrimSpace(line), `\`)
}

// refusalAdvice says what to do about a 403 from claude.ai, by its cause,
// or returns nil when err is none. Each cause has a different fix, and only
// a challenge that got no clearance is fixed by loading claude.ai: the
// advice that once said so for every 403 sent an operator who was signed in,
// with a fresh clearance, to reload a page that could not help (#1092).
func refusalAdvice(err error, s browserSession) error {
	where := "your browser"
	if s.browser != "" {
		where = s.browser
	}
	var advice string
	switch {
	case errors.Is(err, usagemeter.ErrChallengeNoClearance):
		advice = noClearanceAdvice(s, where)
	case errors.Is(err, usagemeter.ErrClearanceRefused):
		advice = fmt.Sprintf("the cf_clearance cookie from %s was found and sent, and Cloudflare refused it.\n  "+
			"Cloudflare also refuses a clearance it considers stale while the browser still keeps it: %s.\n  "+
			"If that does not help, Cloudflare is refusing it for this client or network. It binds a clearance to the browser "+
			"and the connection that solved its challenge, so it is refused when this terminal reaches claude.ai another way than %s does "+
			"(a VPN or proxy only the browser uses, a managed network's per-app routing), or when it tells TokenOps' HTTP client apart "+
			"from the browser by its TLS fingerprint, even on the same network.\n  %s", sourceName(s), renewOnce(s, where), where, tellApart(s, where))
	case errors.Is(err, usagemeter.ErrBotCheck):
		advice = "open https://claude.ai in " + where + ", then run this again, or use --paste-request (Copy as cURL)"
	case errors.Is(err, usagemeter.ErrCloudflareBlocked):
		advice = "this is Cloudflare's firewall, not the bot check: no cookie or page load clears it, and the session is not at fault.\n  " +
			"It blocks this network or the shape of the request. Try again from another network, or without a VPN or proxy; " +
			"if it persists on a network the browser uses without trouble, the block is on claude.ai's side"
	case errors.Is(err, usagemeter.ErrForbidden):
		advice = "the session was not refused as expired; the account may not have access to this organization's usage — " +
			"--org picks another — or claude.ai changed what it allows"
	default:
		return nil
	}
	return fmt.Errorf("%w\n  %s. Nothing was written", err, advice)
}

// renewOnce says how to get a fresh clearance from where the session came.
func renewOnce(s browserSession, where string) string {
	if s.copied {
		return "copy the request again from a claude.ai tab you have just loaded, and run this again"
	}
	return "load https://claude.ai once in " + where + " and run this again"
}

// tellApart says how to tell a refused clearance's causes apart: the
// browser's own request, copied as cURL and run from this terminal. curl
// shares this terminal's connection but not TokenOps' HTTP client, so if
// curl is refused too, the network is the difference; if curl gets an
// answer and TokenOps does not, it is how TokenOps' client looks.
func tellApart(s browserSession, where string) string {
	how := "Run the copied cURL command in this same terminal"
	if !s.copied {
		how = "In " + where + "'s developer tools, Network, select the request to /api/organizations/…/usage, " +
			"choose Copy as cURL, and run it in this same terminal"
	}
	return "To tell the causes apart: " + how + ". If curl is refused too, it is the network: compare the VPN or proxy this " +
		"terminal uses with the browser's. If curl gets an answer and TokenOps does not, it is how TokenOps' client looks to Cloudflare; " +
		"--paste-request imports the copied request with the browser's client hints and Cloudflare cookies"
}

func noClearanceAdvice(s browserSession, where string) string {
	switch {
	case s.clearanceWithheld != "":
		return where + "'s cf_clearance was not sent: " + s.clearanceWithheld + ".\n  " +
			"Cloudflare binds it to that browser's User-Agent and refuses it under any other, so loading claude.ai would not help. " +
			"Run this again with --paste-request (Copy as cURL from claude.ai in " + where + "'s developer tools), which carries the browser's own"
	case s.clearance != "" && s.userAgent == "":
		return "the copied request's cf_clearance was not sent: it carried no User-Agent header, and Cloudflare refuses a clearance under any agent " +
			"but its browser's; copy the request again with all its headers, then run this again"
	case s.browser != "":
		return "open https://claude.ai in " + where + " — one page load renews its clearance — then run this again"
	case s.copied:
		return "the copied request carried no cf_clearance cookie; copy it again from a claude.ai tab that has loaded, then run this again"
	default:
		return "a pasted session key carries no clearance: run setup without --paste to read it from your browser, " +
			"or with --paste-request (Copy as cURL from claude.ai in your browser's developer tools)"
	}
}

// sourceName names where the session came from, for operator output.
func sourceName(s browserSession) string {
	switch {
	case s.browser != "":
		return s.browser
	case s.copied:
		return "the copied request"
	}
	return "the pasted key"
}

// builtInAgent is how the client's fallback User-Agent is named when no
// browser agent travels with the session.
const builtInAgent = "TokenOps' built-in agent (Chrome 124)"

// sentReport says what setup sends claude.ai besides the session key,
// without a single value: whether a cf_clearance cookie was found and
// where, and the User-Agent's browser and major version. A clearance is
// bound to the agent it was issued to, so a mismatch shows here.
func sentReport(s browserSession, now time.Time) string {
	var b strings.Builder
	b.WriteString("Sending claude.ai the session key with (values not shown):\n")
	switch {
	case s.clearanceWithheld != "":
		fmt.Fprintf(&b, "  cf_clearance: found in %s, not sent: %s; Cloudflare binds it to that browser's User-Agent and refuses it under any other\n",
			sourceName(s), s.clearanceWithheld)
	case s.clearance != "" && s.userAgent == "":
		// The client sends no clearance beside its built-in agent.
		fmt.Fprintf(&b, "  cf_clearance: found in %s, not sent: there is no User-Agent from %s to send it with, and Cloudflare refuses it under any other\n",
			sourceName(s), sourceName(s))
	case s.clearance != "" && !s.clearanceUpdated.IsZero():
		fmt.Fprintf(&b, "  cf_clearance: found in %s, last set %s ago\n", sourceName(s), agoWords(now.Sub(s.clearanceUpdated)))
	case s.clearance != "":
		fmt.Fprintf(&b, "  cf_clearance: found in %s (its age is not recorded there)\n", sourceName(s))
	case s.browser != "" || s.copied:
		fmt.Fprintf(&b, "  cf_clearance: not found in %s\n", sourceName(s))
	default:
		b.WriteString("  cf_clearance: none — a pasted session key carries none\n")
	}
	switch agent := userAgentMajor(s.userAgent); {
	case s.userAgent == "":
		fmt.Fprintf(&b, "  User-Agent:   %s\n", builtInAgent)
	case agent == "":
		fmt.Fprintf(&b, "  User-Agent:   unrecognised (from %s)\n", sourceName(s))
	default:
		fmt.Fprintf(&b, "  User-Agent:   %s (from %s)\n", agent, sourceName(s))
	}
	return b.String()
}

// userAgentMajor names the browser in a User-Agent string and its major
// version ("Chrome 141"), or "" when it names none this recognises. Order
// matters: Edge and Opera also say Chrome, and Chrome also says Safari.
func userAgentMajor(ua string) string {
	for _, p := range []struct{ token, name string }{
		{"Edg/", "Edge"}, {"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"Chrome/", "Chrome"}, {"Version/", "Safari"},
	} {
		i := strings.Index(ua, p.token)
		if i < 0 {
			continue
		}
		version := ua[i+len(p.token):]
		end := strings.IndexFunc(version, func(r rune) bool { return r < '0' || r > '9' })
		if end < 0 {
			end = len(version)
		}
		if end == 0 {
			return ""
		}
		return p.name + " " + version[:end]
	}
	return ""
}
