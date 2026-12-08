// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package programsettings

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/corefeatures"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/runtimeenv"
)

// The margince.yaml switches a program reads at boot. They carry no flag: a
// deployment states them in the file it reviews, or in the environment.
var (
	PasswordLogin = config.Define(config.Spec[bool]{
		Key: "auth.password.enabled", Env: "MARGINCE_AUTH_PASSWORD_ENABLED", Type: config.Bool, Default: config.Some(true), Roles: apiOnly,
		Doc: "Email and password sign-in; an installation behind its own identity provider turns it off.",
	})
	SessionIdle = config.Define(config.Spec[time.Duration]{
		Key: "auth.session.idle_lifetime", Env: "MARGINCE_AUTH_SESSION_IDLE_LIFETIME", Type: config.Duration,
		Default: config.Some(identity.DefaultSessionIdle), Validate: positiveWindow, Roles: apiOnly,
		Doc: "How long a browser session lives without use; from 5m up to auth.session.absolute_lifetime.",
	})
	SessionAbsolute = config.Define(config.Spec[time.Duration]{
		Key: "auth.session.absolute_lifetime", Env: "MARGINCE_AUTH_SESSION_ABSOLUTE_LIFETIME", Type: config.Duration,
		Default: config.Some(identity.DefaultSessionAbsolute), Validate: positiveWindow, Roles: apiOnly,
		Doc: "How long a browser session lives at most, used or not; the member then signs in again.",
	})
	SessionAdminIdle = config.Define(config.Spec[time.Duration]{
		Key: "auth.session.admin_idle_lifetime", Env: "MARGINCE_AUTH_SESSION_ADMIN_IDLE_LIFETIME", Type: config.Duration,
		Default: config.Some(time.Duration(0)), Roles: apiOnly,
		Doc: "How long a browser session lives without use for a member whose roles may change roles, members, teams or connections; from 5m up to auth.session.absolute_lifetime. Zero uses auth.session.idle_lifetime.",
	})
	CapturePayloads = config.Define(config.Spec[bool]{
		Key: "ai.capture_payloads", Env: "MARGINCE_AI_CAPTURE_PAYLOADS", Type: config.Bool, Default: config.Some(false), Roles: both,
		Doc: "Keep each AI call's request and answer in ai_call_payload, aged by its retention policy; set it on the api and the worker together.",
	})
	MCPCallLog = config.Define(config.Spec[string]{
		Key: "mcp.call_log", Env: "MARGINCE_MCP_CALL_LOG", Type: config.String, Roles: apiOnly,
		Doc: "Dev and debugging only, refused in production: a file the api adds one JSON line to for each /mcp call, with caller, tool, arguments, outcome and answer, secrets stripped. It holds personal data, and nothing caps or ages it; unset writes none.",
	})
	MCPConnector = config.Define(config.Spec[bool]{
		Key: "mcp.connector_enabled", Env: "MARGINCE_MCP_CONNECTOR_ENABLED", Type: config.Bool, Default: config.Some(false), Roles: apiOnly,
		Doc: "Serve /mcp and the OAuth authorization server to outside agent clients; needs --public-base-url.",
	})
	// The two ways an AI tool gets an OAuth client ID without an admin. False
	// holds a way off whatever the admin's switch says; a client an admin
	// registers by hand is always allowed while the connector is on.
	MCPDynamicRegistration = config.Define(config.Spec[bool]{
		Key: "mcp.client_registration.dynamic", Env: "MARGINCE_MCP_CLIENT_REGISTRATION_DYNAMIC", Type: config.Bool, Default: config.Some(true), Roles: apiOnly,
		Doc: "Let AI tools register their own OAuth client at /oauth/register (DCR); false keeps it off whatever the admin's switch in Settings > AI tool access says.",
	})
	MCPMetadataDocument = config.Define(config.Spec[bool]{
		Key: "mcp.client_registration.metadata_document", Env: "MARGINCE_MCP_CLIENT_REGISTRATION_METADATA_DOCUMENT", Type: config.Bool, Default: config.Some(true), Roles: apiOnly,
		Doc: "Accept a client ID that is the URL of the tool's published metadata document (CIMD); false keeps it off whatever the admin's switch in Settings > AI tool access says.",
	})
	// The bounds on clients that made themselves, by registration or a metadata
	// document, and that no consent has used. They set how many may exist and
	// how long one is kept.
	MCPUnusedClientLimit = config.Define(config.Spec[int]{
		Key: "mcp.client_registration.unused_limit", Env: "MARGINCE_MCP_CLIENT_REGISTRATION_UNUSED_LIMIT", Type: config.Int,
		Default: config.Some(identity.DefaultUnusedDynamicClientCap), Validate: atLeastOne, Roles: apiOnly,
		Doc: "Most clients that AI tools made themselves (at /oauth/register or by a metadata document) and that no sign-in has used yet; a new one past it removes the oldest such client over an hour old. While none is that old, up to twice this many may wait, and a further one is refused with 429.",
	})
	MCPUnusedClientRetention = config.Define(config.Spec[time.Duration]{
		Key: "mcp.client_registration.unused_retention", Env: "MARGINCE_MCP_CLIENT_REGISTRATION_UNUSED_RETENTION", Type: config.Duration,
		Default: config.Some(identity.DefaultUnusedDynamicClientRetention), Validate: positiveWindow, Roles: workerOnly,
		Doc: "How long a client an AI tool made itself, and that no sign-in has used, is kept before the hourly sweep deletes it.",
	})
	AnalyticsPerformance = config.Define(config.Spec[bool]{
		Key: "analytics.performance_enabled", Env: "MARGINCE_ANALYTICS_PERFORMANCE_ENABLED", Type: config.Bool, Default: config.Some(false), Roles: both,
		Doc: "Ignored; kept so existing files load.",
	})
	CoreFeaturesDisabled = config.Define(config.Spec[[]string]{
		Key: "features.disabled", Type: config.List(config.String), Default: config.Some([]string{}), Roles: both,
		Validate: corefeatures.ValidateDisabled,
		Doc:      "Main-menu features to turn off; their pages and API and agent calls are not available, and their data is kept.",
	})
	ListsEnabled = config.Define(config.Spec[bool]{
		Key: "lists.enabled", Env: "MARGINCE_LISTS_ENABLED", Type: config.Bool, Default: config.Some(true), Roles: both,
		Doc: "Live Lists and Shortlists; false hides every list surface and deletes no list.",
	})
	// AllowDataReset is not inferred from MARGINCE_ENV: a deployment called
	// staging may hold real users, and erasing tenant data is stated, never
	// inferred. Nor is it a stored setting, which an admin could arm through
	// the API against their own tenant.
	AllowDataReset = config.Define(config.Spec[bool]{
		Key: "operations.allow_data_reset", Env: "MARGINCE_OPERATIONS_ALLOW_DATA_RESET", Type: config.Bool, Default: config.Some(false), Roles: both,
		Doc: "Arm POST /v1/admin/reset-data, which purges this installation's tenant data back to its first-boot state.",
	})
	// AllowTestMailbox stays inert until a human connects it, and a rep with a
	// real mailbox grant still sends through that one.
	AllowTestMailbox = config.Define(config.Spec[bool]{
		Key: "operations.allow_test_mailbox", Env: "MARGINCE_OPERATIONS_ALLOW_TEST_MAILBOX", Type: config.Bool, Default: config.Some(false), Roles: both,
		Doc: "Arm the test_mailbox connector, a no-network fake mailbox that captures and sends; never on a real deployment.",
	})
	RatesFxSource = config.Define(config.Spec[string]{
		Key: "rates.fx_source", Env: "MARGINCE_RATES_FX_SOURCE", Type: config.String, Roles: workerOnly,
		Doc: "Page the FX refresh reads rates from; unset reads a free source of ECB rates.",
	})
	RatesFxCurrencies = config.Define(config.Spec[[]string]{
		Key: "rates.fx_currencies", Env: "MARGINCE_RATES_FX_CURRENCIES", Type: config.List(config.String), Roles: workerOnly,
		Validate: distinctCurrencies,
		Doc:      "ISO 4217 codes the FX refresh offers for an empty rate sheet; unset offers USD, GBP and CHF.",
	})
)

// distinctCurrencies fails a typo at boot rather than as a symbol the FX
// source silently omits.
func distinctCurrencies(codes []string) error {
	seen := make(map[string]bool, len(codes))
	for _, c := range codes {
		code := strings.ToUpper(strings.TrimSpace(c))
		if !values.AssignableCurrency(code) {
			return fmt.Errorf("%q is not a 3-letter ISO 4217 code", c)
		}
		if seen[code] {
			return fmt.Errorf("%q is listed twice", code)
		}
		seen[code] = true
	}
	return nil
}

// CallLogFault refuses mcp.call_log in production. Its file holds personal data
// that no retention policy or erasure reaches, and nothing caps its size.
func CallLogFault(c *config.Config, posture runtimeenv.Environment) error {
	path, origin := config.ValWithSource(c, MCPCallLog)
	if path == "" || posture != runtimeenv.Production {
		return nil
	}
	return fmt.Errorf("mcp.call_log from %s is for dev and debugging only, and %s is production: unset it",
		origin, runtimeenv.EnvVar)
}

// SessionLifetimes are the browser session lifetimes the settings above name.
func SessionLifetimes(c *config.Config) identity.SessionLifetimes {
	return identity.SessionLifetimes{
		Idle: config.Val(c, SessionIdle), Absolute: config.Val(c, SessionAbsolute), AdminIdle: config.Val(c, SessionAdminIdle),
	}
}

// SessionLifetimeFault refuses an idle lifetime longer than the absolute one.
func SessionLifetimeFault(c *config.Config) error {
	if err := SessionLifetimes(c).Fault(); err != nil {
		return fmt.Errorf("auth.session: %w", err)
	}
	return nil
}

// FileSettings lists the margince.yaml switches above.
func FileSettings() []config.Any {
	return []config.Any{PasswordLogin, SessionIdle, SessionAbsolute, SessionAdminIdle, CapturePayloads, MCPCallLog, MCPConnector, MCPDynamicRegistration, MCPMetadataDocument, MCPUnusedClientLimit, MCPUnusedClientRetention, AnalyticsPerformance, CoreFeaturesDisabled, ListsEnabled, AllowDataReset, AllowTestMailbox, RatesFxSource, RatesFxCurrencies}
}

// atLeastOne refuses a limit that would refuse every registration: an install
// that wants none turns mcp.client_registration.dynamic off instead.
func atLeastOne(value int) error {
	if value < 1 {
		return errors.New("must be at least 1")
	}
	return nil
}
