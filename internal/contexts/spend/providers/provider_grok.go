package providers

func providerGrok() Descriptor {
	return Descriptor{
		ID:          "grok",
		DisplayName: "Grok",
		Logo:        true,
		// Ported from CodexBar's Grok provider
		// (Sources/CodexBarCore/Providers/Grok/GrokCreditsProxyFetcher.swift,
		// GrokWebBillingFetcher.swift, docs/grok.md). The Grok CLI's
		// ~/.grok/auth.json is read only once granted (`setup grok
		// --use-app-login`, ADR 0013): the OIDC entry's access token, else
		// the sign-in entry's; its refresh token never. Not read: `grok
		// agent stdio`'s x.ai/billing, which the current CLI answers
		// "method not found" outside its own TUI.
		//
		// Grok.app is the Grok app on a Mac, and the operator's grok.com
		// account: xAI's iPhone and iPad app (App Store 6670324846, bundle
		// ai.x.GrokApp), which macOS puts in /Applications under its name
		// when an Apple silicon Mac installs it from the App Store, or a
		// wrapper of grok.com. xAI publishes no native Mac chat app; Grok
		// Bot.app and Grok Build.app sign in with a cursor.com account,
		// which the Cursor provider reads. The app's own sign-in is not
		// read: where it keeps it is not documented, and an iPhone app's
		// sandbox container and data-protection Keychain are closed to
		// other applications. So its hint is the grok.com browser session:
		// the same account and the same credit window.
		Presence: []Presence{{Dir: "~/.grok"}, {App: "Grok.app"}},
		Sources: []Source{
			{Name: "grok_account", Tag: "grok-account", Kind: Subscription, Credential: APIKey,
				Switch: SwitchAccounts, Reader: AccountReader, Verified: FromCodexBar,
				AppLogins: []AppLoginItem{{App: "the grok CLI", Kind: AppLoginJSON,
					Paths:  []string{"~/.grok/auth.json"},
					Fields: []string{"{https://auth.x.ai::*}.key|{*/sign-in*}.key"}, Host: "cli-chat-proxy.grok.com"}},
				KeyFormat: "the Grok CLI's sign-in token (GROK_OAUTH_TOKEN)",
				// Only the Grok CLI has that token: without its sign-in on
				// this machine, the operator is pointed at grok.com.
				KeyFromAppLogin: true,
				Endpoint:        "`GET cli-chat-proxy.grok.com/v1/billing?format=credits`",
				Shows:           "the SuperGrok credit window used, and the prepaid balance"},
			{Name: "grok_web", Tag: "grok-web", Kind: Subscription, Credential: BrowserCookie,
				Switch: SwitchAccounts, Reader: AccountReader, Verified: FromCodexBar,
				Cookie: &Cookie{Host: "grok.com", AllForHost: true, Names: []string{"sso", "sso-rw"},
					Proof: []string{"sso", "sso-rw"}},
				Endpoint: "`POST grok.com/grok_api_v2.GrokBuildBilling/GetGrokCreditsConfig` (gRPC-web)",
				Shows:    "the credit window used"},
		},
		EnvVars: []string{"GROK_OAUTH_TOKEN"},
		Docs:    Docs{Label: "Grok (SuperGrok)"},
	}
}
