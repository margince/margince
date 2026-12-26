// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/identity/internal/password"
	"github.com/margince/margince/backend/internal/modules/identity/internal/policy"
	"github.com/margince/margince/backend/internal/platform/agentgrant"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// Service owns identity: the singleton company, users, opaque
// server-side sessions.
type Service struct {
	memberGrantWithdrawal MemberGrantWithdrawal
	memberWork            MemberWork
	// standingGrants holds each member's standing yes to a scheduled agent, which
	// another module owns. Nil keeps none. See standingrenewal.go.
	standingGrants agentgrant.Store
	onProof        func(ctx context.Context, tx pgx.Tx, member ids.UserID)
	// workingHoursChanged runs in the transaction that saves a member's working
	// hours, injected because the stored deal standings that read them belong to
	// compose. Nil queues nothing.
	workingHoursChanged func(ctx context.Context, tx pgx.Tx, member ids.UUID) error
	mailCapture         MailCapture
	leadForms           LeadFormsClaimedBy
	// db binds the installation's workspace, resolved through this service's
	// own InstallationWorkspace — which reads no tenant table, so a service
	// holding a handle that resolves through it is not circular at runtime
	// (ADR-0091 §9 step 3).
	db *database.DB
	// now is the service's clock: the §27 lockout window and duration are
	// judged against it, so tests prove the lock/expiry transitions
	// without sleeping. Session/passport expiries stay on the database's
	// now() — they are enforced inside SQL predicates, not Go logic.
	now func() time.Time
	// lifetimes bound the sessions this service opens and admits.
	lifetimes SessionLifetimes
	// cimdClient fetches client metadata documents. Production shares the one
	// guarded client of oauth_cimd.go; a test points it at its own server.
	cimdClient *http.Client
	// seatCeiling answers how many full seats the installation's license
	// admits, injected by the composition root (seatceiling.go) because what
	// a license grants is resolved from the deployment file and a validation
	// module identity never imports. Nil ⟹ nothing caps seats, which is what
	// a role that resolved no license posture means.
	seatCeiling SeatCeiling
	// installationDescribed answers whether the anchor company exists, injected
	// because contacts owns it (installationdescribed.go). Nil refuses every seat.
	installationDescribed InstallationDescribed
	// entityMembership places an invited member in the legal entity the invite
	// names, injected because contacts owns it (inviteentity.go).
	entityMembership EntityMembership
	// captureReaper destroys the provider secrets a deactivation's withdrawal
	// left in the vault, injected because capture owns it (capturereaper.go).
	// Nil leaves them for capture's own sweep; the withdrawal itself has
	// already committed either way.
	captureReaper CaptureCredentialReaper
	// requireSSO answers whether this installation has switched password sign-in
	// off (enforced-SSO mode). Nil when unwired — a deployment that never
	// composed the reader behaves exactly as one whose policy is off, so the
	// password path stays open. See ssoenforcement.go.
	requireSSO func(ctx context.Context) (bool, error)
	// admissionSettings reads the settings Authenticate applies, require-MFA
	// among them, in the caller's transaction. Nil when unwired: no MFA
	// enforcement. See mfachallenge.go.
	admissionSettings func(ctx context.Context, tx pgx.Tx) (AdmissionSettings, error)
	// challengeEpochKey keys a member's credential epoch with the challenge
	// signing key. Unset, no challenge can be completed.
	challengeEpochKey func(material string) string
	// challengeLocked runs once a second-factor attempt holds its row locks.
	// Tests use it to show another writer cannot reach those rows. Nil in
	// production.
	challengeLocked func()
	// groupRoleMap answers the admin's group→role grant map for federated
	// sign-in, read inside the login's own transaction so the grant commits
	// against the map as it stands then. Nil when unwired — no grants, the same
	// posture as an empty map — and it is only ever read when a token actually
	// carried groups, so the common groupless login costs no extra query. See
	// grouprolesync.go.
	groupRoleMap func(ctx context.Context, tx pgx.Tx) (map[string]string, error)
	// directory reads a Google member's groups at sign-in, because Google's ID
	// tokens carry none. Nil when unwired: no lookup. See googledirectory.go.
	directory *googleDirectory
	// vault seals a member's TOTP secret at rest: the secret must be recoverable
	// to verify a code (unlike a password, which is only ever compared), so it is
	// sealed rather than hashed. Nil when unwired, which is what the MFA methods
	// check before they touch it. See mfa.go.
	vault keyvault.Vault
	// config answers the stored settings a boot source may set. Nil refuses an
	// OAuth mint (settingsoauthtoken.go) and a client check read.
	config *config.Config
	// pictureFill stores a sign-in's provider picture as the seat's own. Nil
	// leaves every seat's picture as it is. See providerpicture.go.
	pictureFill ProviderPictureFill
	// rbac is the extension RBAC vocabulary of the composition this service
	// serves (rbacobjects.go).
	rbac RbacObjects
}

// WithWorkingHoursChanged binds the work a saved set of working hours owes the
// readers of them, in the saving transaction.
func (s *Service) WithWorkingHoursChanged(run func(ctx context.Context, tx pgx.Tx, member ids.UUID) error) *Service {
	s.workingHoursChanged = run
	return s
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{db: database.ForInstallation(pool), now: time.Now, cimdClient: processCIMDClient}
}

// NewServiceFor is NewService over a handle whose workspace is already decided.
//
// A server resolves the installation's singleton, which is what NewService does
// for it. A suite that seeds a workspace per test has no singleton to resolve —
// identity is the module that refuses when a second one exists — so it names the
// one it means instead (ADR-0091 §9 step 3).
func NewServiceFor(db *database.DB) *Service {
	return &Service{db: db, now: time.Now, cimdClient: processCIMDClient}
}

// Identity is the authenticated principal's resolved state — what /me
// returns and what the middleware binds into the request context.
type Identity struct {
	UserID        ids.UserID
	WorkspaceID   ids.WorkspaceID
	WorkspaceName string
	Email         string
	DisplayName   string
	// GreetingName is the name colleagues greet this member by, nil when
	// nobody has said and greetings use the given name in DisplayName.
	GreetingName *string
	SeatType     string
	// Locale is the language this member chose for their own interface, empty
	// when they never chose one. Distinct from the installation's base
	// language, which is what AI writes in for the whole team.
	Locale string
	// Timezone is the IANA zone this member's own display and send-times are
	// localized in, empty when the row carries none.
	//
	// It is the PERSONAL zone, and the workspace's reporting zone is a
	// different value that buckets periods and as-of dates for everyone
	// (data-semantics §2.2). Both are stored; only this one is a property of
	// the seat.
	Timezone string
	// TimezoneChosen is true when the member picked Timezone themselves, and
	// false when it is the browser's guess or nothing is stored.
	TimezoneChosen bool
	// TimezoneSetBy names the agent that set Timezone, nil when none did.
	TimezoneSetBy *string
	// AvatarKey is where this member's picture bytes live, nil when they have none.
	AvatarKey *string
	// MustChangePassword is true while this account is still using a password
	// somebody else chose — a configured bootstrap's operator-supplied
	// credential. Every authenticated route is refused until it is replaced.
	MustChangePassword bool
	// MustEnrolMFA is true while require-MFA is on and this account has no
	// confirmed second factor: every route but MFA enrolment is refused until
	// one is set up, the same confinement MustChangePassword uses. Derived per
	// request from the policy and the enrolment, not a stored column.
	MustEnrolMFA bool
	// SignedInWithProvider is true on a session an identity provider opened.
	SignedInWithProvider bool
	// IndividualPerformance is the installation's switch, read once with the
	// session so every check in the request answers alike.
	IndividualPerformance bool
	// RecentlyProved says the session's member proved who they are, at sign-in
	// or at a re-prompt, inside auth.RecentSignInWindow.
	RecentlyProved bool
	// BaseLanguage is the installation's base language, read with the session.
	// Empty when the admission did not read it.
	BaseLanguage string
	Roles        []string
	Teams        []ids.TeamID
	Permissions  principal.Permissions
}

// systemRoles is the seeded default role set (ADR-0110).
// An operator makes further roles at runtime by copying one of these
// (CreateRole), under a generated custom_ key. The keys are wire vocabulary and diverge from the product names on purpose:
// `manager` is the Team Lead, `rep` the User — renaming the keys would churn
// the contract enum, every historical migration and three locales to change a
// string the UI already indirects through i18n. A migration carries each rename
// to installations seeded earlier: two surfaces render this name from the row.
var systemRoles = []struct{ key, name string }{
	{"admin", "Admin"},
	{"management", "Management"},
	{"manager", "Team Lead"},
	{"rep", "User"},
	{"read_only", "Read-only"},
	{"ops", "Ops / Integrations"},
}

// BootstrapInput creates the tenant root and its first admin.
type BootstrapInput struct {
	WorkspaceName string
	AdminEmail    string
	AdminName     string
	AdminPassword string
	Timezone      string
}

// normalize parse-don't-validates the tenant-root inputs in place. The timezone
// drives every date-boundary sweep, so a malformed value here would haunt the
// whole installation's lifetime and is rejected before any row is written.
func (in *BootstrapInput) normalize() error {
	if in.Timezone == "" {
		in.Timezone = "UTC"
	}
	tz, err := values.ParseTimezone(in.Timezone)
	if err != nil {
		return err
	}
	in.Timezone = tz.String()
	adminEmail, err := values.ParseEmail(in.AdminEmail)
	if err != nil {
		return err
	}
	in.AdminEmail = adminEmail.String()
	in.AdminName = displayNameLine(in.AdminName)
	if err := validateDisplayName(in.AdminName); err != nil {
		return err
	}
	// The floor every path that sets a password already applies —
	// deployconfig checks it when reading bootstrap_admin's file, the reset
	// endpoint checks it on redemption. It belongs HERE too, because a claim
	// (ADR-0105) arrives from an untrusted request body on an unauthenticated
	// route: without it, `"admin_password": ""` mints a loginable root account.
	// Stated once at the point both provisioning paths converge rather than a
	// third time at a call site.
	if err := passwordRuleError("admin_password", in.AdminPassword); err != nil {
		return err
	}
	return passwordEmailError("admin_password", in.AdminPassword, in.AdminEmail)
}

// SeedSystemRoles lays down the compiled-in role set, and assigns nothing.
//
// Exported for the integration harness, which builds its workspace row by row
// rather than through Bootstrap and so reaches no role at all. What a fixture
// must not invent is the POLICY DOCUMENT: a hand-written one drifts from the
// shipped defaults silently, and every test resting on it then proves
// something about the fixture. This is the shipped set or nothing.
//
// The ASSIGNMENT is the caller's, deliberately. Bootstrap gives its first user
// the admin role below, because that is what provisioning means; a fixture
// gives out roles one at a time, because which seat holds what is the thing
// most of its cases are about. Folding the two would hand every harness seat
// an authority no test asked for — and the tests that use an UNGRANTED seat on
// purpose, to prove one ungranted seat does not cost a workspace its morning,
// would quietly stop testing that.
func SeedSystemRoles(ctx context.Context, tx pgx.Tx) (adminRoleID ids.UUID, err error) {
	// note: role is not a first-class entity in the id kind vocabulary, so
	// its ids stay ids.UUID (kernel gap — no RoleKind to assert).
	for _, role := range systemRoles {
		var roleID ids.UUID
		err := tx.QueryRow(ctx,
			`INSERT INTO role (key, name, is_system, permissions) VALUES ($1, $2, true, $3) RETURNING id`,
			role.key, role.name, policy.MustDefaultJSON(role.key)).Scan(&roleID)
		if err != nil {
			return ids.Nil, err
		}
		if role.key == "admin" {
			adminRoleID = roleID
		}
	}
	return adminRoleID, nil
}

// seedSystemRolesForBootstrap is the provisioning half: the role set with the
// composed units' starting grants, plus the admin role on the workspace's first user.
func seedSystemRolesForBootstrap(ctx context.Context, tx pgx.Tx, rbac RbacObjects, adminUserID ids.UserID) error {
	adminRoleID, err := SeedSystemRoles(ctx, tx)
	if err != nil {
		return err
	}
	if err := fillRegisteredDefaults(ctx, tx, rbac); err != nil {
		return err
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO role_assignment (role_id, user_id) VALUES ($1, $2)`,
		adminRoleID, adminUserID)
	return err
}

// ErrBadCredentials deliberately does not distinguish unknown-user from
// wrong-password.
var ErrBadCredentials = errors.New("crmauth: invalid email or password")

// decoyHash is verified against on the unknown-user / no-password branch
// so a failed login costs the full Argon2 work either way — without it,
// the latency difference discloses which emails exist even though the
// response body does not. Minted once at startup from a
// throwaway random secret nobody knows.
var decoyHash = func() string {
	h, err := password.Hash(mustRandomSecret())
	if err != nil {
		panic(fmt.Sprintf("crmauth: minting decoy hash: %v", err))
	}
	return h
}()

func mustRandomSecret() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		//craft:ignore panic-in-domain runs only during package initialization (the decoyHash var) — a process without crypto/rand cannot mint any credential and must not boot
		panic(fmt.Sprintf("crmauth: crypto/rand unavailable: %v", err))
	}
	return base64.RawURLEncoding.EncodeToString(buf)
}

// Authenticate resolves a session cookie value to its Identity, enforcing
// revocation + idle + absolute expiry at lookup, and rolls the idle window
// forward.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (Identity, error) {
	tokenHash := hashToken(rawToken)

	// The workspace is the installation's, resolved once and cached, not a
	// column on the session: ADR-0091 §8 phase D took the tenant column off
	// session and app_user, and a request already carries this same value from
	// the middleware before any session is looked up.
	wsID, err := s.InstallationWorkspace(ctx)
	if err != nil {
		return Identity{}, err
	}
	id := Identity{WorkspaceID: wsID}
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		// note: a session is keyed by its opaque token, not exposed as a
		// first-class entity id — its row id has no kind and stays ids.UUID.
		var sessionID ids.UUID
		var providerAuthenticated, stampDue bool
		var unusedSeconds float64
		var userID ids.UserID
		// The locale and the zone ride the session read because /me carries
		// both: the SPA needs to know which catalog to render before it draws
		// anything, and which zone to render an instant in before it prints a
		// date. A second round-trip for two columns would paint the wrong
		// language and the wrong day first.
		var locale, timezone *string
		err := tx.QueryRow(ctx,
			`SELECT s.id, u.id, u.email, u.display_name, u.seat_type, u.must_change_password,
			        u.locale, u.timezone, u.timezone_chosen, u.timezone_set_by, u.greeting_name, u.avatar_object_key,
			        coalesce((SELECT value #>> '{}' FROM setting WHERE key = $2), ''), s.provider_authenticated,
			        (s.last_seen_at IS NULL OR s.last_seen_at < now() - $3::interval),
			        s.proved_at > now() - $4::interval, extract(epoch FROM now() - s.last_seen_at)::float8
			 FROM session s
			 JOIN app_user u ON u.id = s.user_id
			 WHERE s.token_hash = $1
			   AND s.revoked_at IS NULL
			   AND now() < s.idle_expires_at
			   AND now() < s.expires_at
			   AND `+LiveMemberSQL("u")+``,
			tokenHash, Name.Key(), stampInterval.String(), auth.RecentSignInWindow.String()).Scan(&sessionID, &userID, &id.Email, &id.DisplayName, &id.SeatType, &id.MustChangePassword, &locale, &timezone, &id.TimezoneChosen, &id.TimezoneSetBy, &id.GreetingName, &id.AvatarKey, &id.WorkspaceName, &providerAuthenticated, &stampDue, &id.RecentlyProved, &unusedSeconds)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperrors.ErrNotFound
		}
		if err != nil {
			return err
		}
		if name, ok := config.BootVal(ctx, config.Bound(ctx), Name); ok {
			id.WorkspaceName = name
		}
		id.UserID = userID
		// NULL stays empty: somebody who never chose a language is not somebody
		// who chose English, and only the reader's own browser can answer for
		// the first case.
		if locale != nil {
			id.Locale = *locale
		}
		// NULL stays empty here too, and for a sharper reason than locale's: a
		// seat with no stored zone must not be reported as UTC, because UTC is
		// a real answer somebody could have chosen. The caller decides what to
		// fall back to, and can only do that if absent and chosen are
		// distinguishable.
		if timezone != nil {
			id.Timezone = *timezone
		}

		var loadErr error
		id.Roles, id.Teams, id.Permissions, loadErr = loadGrants(ctx, tx, s.rbac, userID)
		if loadErr != nil {
			return loadErr
		}
		// A member whose roles allow an admin act may have a shorter idle
		// window, known only now that the grants are loaded. A session past it
		// is refused as an expired one, and left untouched.
		idle := s.sessionLifetimes().idleFor(id.Permissions)
		if unusedSeconds >= idle.Seconds() {
			return apperrors.ErrNotFound
		}
		applied, err := s.admission(ctx, tx)
		if err != nil {
			return err
		}
		id.IndividualPerformance, id.BaseLanguage = applied.IndividualPerformance, applied.BaseLanguage
		id.SignedInWithProvider = providerAuthenticated
		// Provider sessions rely on the provider’s MFA policy, even when the
		// same member also has a password session requiring enrolment.
		if !providerAuthenticated && applied.RequireMFA {
			confirmed, err := hasConfirmedMFA(ctx, tx, userID)
			if err != nil {
				return err
			}
			id.MustEnrolMFA = !confirmed
		}
		// Written last, to keep concurrent requests off the session row lock while
		// the reads run. The UPDATE repeats the age test, so a burst that read
		// stampDue together still writes once; the idle window ends up to a minute early.
		if !stampDue {
			return nil
		}
		_, err = tx.Exec(ctx,
			`UPDATE session SET last_seen_at = now(),
			   idle_expires_at = least(now() + $2::interval, expires_at)
			 WHERE id = $1 AND (last_seen_at IS NULL OR last_seen_at < now() - $3::interval)`,
			sessionID, idle.String(), stampInterval.String())
		return err
	})
	if err != nil {
		return Identity{}, err
	}
	return id, nil
}

// Logout revokes the session behind the cookie. Revoking an unknown or
// already-revoked token is a no-op: logout is idempotent.
func (s *Service) Logout(ctx context.Context, rawToken string) error {
	_, live, err := s.liveCompany(ctx)
	if err != nil {
		return err
	}
	if !live {
		// An installation with no company holds no sessions, so there is
		// nothing to revoke. It is the same no-op as an unknown token.
		return nil
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`UPDATE session SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`,
			hashToken(rawToken))
		return err
	})
}

// auditLogin appends the login fact to system_log — the ledger for
// non-entity operational events. A login mutates no record (it has no
// entity), so it belongs in system_log, not the audit_log record-mutation
// spine.
func auditLogin(ctx context.Context, tx pgx.Tx, userID ids.UserID, detail string) error {
	return logAuthEvent(ctx, tx, userID, "login", detail)
}

// logAuthEvent writes one system_log row for a human auth event (login,
// password reset, …). It writes the row directly (not via
// storekit.LogSystem) because the auth paths have no authenticated
// principal for LogSystem to stamp from — the same reason identity owns
// its own audit-ledger writer.
func logAuthEvent(ctx context.Context, tx pgx.Tx, userID ids.UserID, action, detail string) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO system_log (actor_type, actor_id, action, detail)
		 VALUES ('human', $1, $2, jsonb_build_object('detail', $3::text))`,
		"human:"+userID.String(), action, detail)
	return err
}
