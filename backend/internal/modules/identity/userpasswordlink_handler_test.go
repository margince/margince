// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The set-password-link handler's pre-database refusals, and the gate ORDER
// between them. Order is the behaviour under test as much as the refusals are:
// a non-admin who reaches the configuration gates learns the installation's
// email posture, and one who reaches the limiter can spend another member's
// issuance budget without ever being told they are not an admin.
//
// All of it is provable against a zero Service — nothing here should reach a
// database, and a panic on a nil pool is how this file would say otherwise.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// linkRequest issues one POST /users/{id}/password-link as the given roles.
func linkRequest(t *testing.T, h Handlers, target ids.UserID, roles ...string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/v1/users/"+target.String()+"/password-link", nil)
	actor := seededIdentity(t, roles...)
	r = r.WithContext(withIdentity(r.Context(), actor))
	h.IssueUserPasswordLink(rec, r, commonapi.Id(target.UUID))
	return rec
}

// emailLessInstallation is the posture the whole feature exists for: no mailer,
// a configured public base URL.
func emailLessInstallation() Handlers {
	return NewHandlers(&Service{}).WithPasswordLinkBase("https://crm.example.test")
}

func TestPasswordLinkRefusesANonAdminBeforeAnythingElse(t *testing.T) {
	target := ids.UserID{UUID: ids.NewV7()}
	// A mailer IS wired, so the configuration gate would answer 409 if it ran
	// first. A non-admin must get 403 instead — otherwise the refusal itself
	// discloses that this installation has an email channel.
	h := NewHandlers(&Service{}).WithPasswordReset(nopMailer{}).WithPasswordLinkBase("https://crm.example.test")

	for _, roles := range [][]string{{"rep"}, {"manager"}, {"ops"}, {"read_only"}, nil} {
		rec := linkRequest(t, h, target, roles...)
		if rec.Code != http.StatusForbidden {
			t.Errorf("roles %v = %d, want 403 (and never a 409 disclosing email posture)", roles, rec.Code)
		}
	}
}

func TestPasswordLinkNonAdminCannotSpendTheTargetsIssuanceBudget(t *testing.T) {
	h := emailLessInstallation()
	target := ids.UserID{UUID: ids.NewV7()}

	// Well past the 5/hour per-target ceiling. Every one of these must be
	// refused as unauthorized WITHOUT touching the limiter — a rep able to
	// drain another member's budget is a denial-of-recovery primitive.
	for range 12 {
		if rec := linkRequest(t, h, target, "rep"); rec.Code != http.StatusForbidden {
			t.Fatalf("non-admin attempt = %d, want 403", rec.Code)
		}
	}
	// The target's budget must be untouched by all of that: an admin asking
	// straight afterwards is answered on the merits (here 404, since the test
	// context binds no workspace) and never 429.
	if rec := linkRequest(t, h, target, "admin"); rec.Code == http.StatusTooManyRequests {
		t.Fatal("admin was rate-limited — the non-admin attempts consumed the target's issuance budget")
	}
}

// A wired mailer is not a refusal, and the case is kept rather than deleted
// because the refusal it used to assert is the defect.
//
// `email_channel_configured` said "invite the user instead", which is sound
// advice only while the mail arrives. On an installation whose relay is
// configured and dead the invite answers 201 and delivers nothing, so this
// refused the one fallback — the escape disabled by the fault it escapes.
//
// 404 here rather than 200 because the test context binds no workspace, which
// is how every other case in this file reaches the merits: what it says is that
// the request got PAST configuration to the target.
func TestAWiredMailerNoLongerRefusesAnAdminIssuedLink(t *testing.T) {
	h := NewHandlers(&Service{}).WithPasswordReset(nopMailer{}).WithPasswordLinkBase("https://crm.example.test")
	rec := linkRequest(t, h, ids.UserID{UUID: ids.NewV7()}, "admin")
	if rec.Code == http.StatusConflict {
		t.Fatalf("mailer wired = 409 (%s) — a configured relay may be dead, and this is the only fallback", rec.Body)
	}
	if strings.Contains(rec.Body.String(), "email_channel_configured") {
		t.Fatalf("refusal body = %s, want no email_channel_configured refusal at all", rec.Body)
	}
}

func TestPasswordLinkRefusesWithoutAPublicBaseURL(t *testing.T) {
	// No mailer AND no base: nothing could deliver a link, and nothing could
	// build one either. The refusal names the operator's missing setting rather
	// than failing later with an unusable "/#/reset-password?token=..." link.
	rec := linkRequest(t, NewHandlers(&Service{}), ids.UserID{UUID: ids.NewV7()}, "admin")
	if rec.Code != http.StatusConflict {
		t.Fatalf("no base URL = %d, want 409", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "public_base_url_unset") {
		t.Fatalf("refusal body = %s, want the public_base_url_unset code", rec.Body)
	}
}

func TestRedemptionIsReachableOnAnEmailLessInstallation(t *testing.T) {
	// The regression this whole feature turned on: ResetPassword used to answer
	// 501 whenever no mailer was wired, which is exactly the installation an
	// admin-issued link exists for — so the link was unredeemable by design.
	h := emailLessInstallation()
	rec := post(h.ResetPassword, "/v1/auth/reset-password", `{"token":"x","new_password":"twelve chars!"}`)
	if rec.Code == http.StatusNotImplemented {
		t.Fatal("reset-password answered 501 on an email-less installation — an admin-issued link cannot be redeemed")
	}
	// And with NO delivery configuration at all, because a token lives seven
	// days: an operator who clears the base URL after handing a link over must
	// not strand the human holding it. Possession of the token is the authority.
	bare := post(NewHandlers(&Service{}).ResetPassword,
		"/v1/auth/reset-password", `{"token":"x","new_password":"twelve chars!"}`)
	if bare.Code == http.StatusNotImplemented {
		t.Fatal("reset-password 501s with no delivery configuration — a link already delivered would be stranded")
	}

	// Asking for a reset BY EMAIL stays unavailable there: without a mailer
	// there is genuinely nothing to send. The two are separate capabilities.
	if rec := post(h.RequestPasswordReset, "/v1/auth/forgot-password", `{"email":"a@b.test"}`); rec.Code != http.StatusNotImplemented {
		t.Fatalf("forgot-password without a mailer = %d, want 501", rec.Code)
	}
	// And the login UI must still be told not to offer self-service recovery.
	capabilities := httptest.NewRecorder()
	h.GetAuthCapabilities(capabilities, httptest.NewRequest(http.MethodGet, "/v1/auth/capabilities", nil))
	if !strings.Contains(capabilities.Body.String(), `"password_reset":false`) {
		t.Fatalf("capabilities = %s, want password_reset:false", capabilities.Body)
	}
}

func TestMeAdvertisesTheLinkActionOnlyToAnAdminWhoCanUseIt(t *testing.T) {
	// Seeded from the real role documents, not hand-built. A caller carrying a
	// role NAME and no permissions holds nothing now that this predicate reads a
	// grant, so `Identity{Roles: []string{"admin"}}` would describe a stranger
	// and every assertion below would pass for the wrong reason.
	//
	// A real session always carries a seat; an unset one is fail-closed, so the
	// read-seat fixture names it rather than leaning on a default.
	admin := seededIdentity(t, "admin")
	rep := seededIdentity(t, "rep")
	readSeatAdmin := seededIdentity(t, "admin")
	readSeatAdmin.SeatType = "read"

	emailLess := emailLessInstallation()
	if !emailLess.canIssuePasswordLink(context.Background(), admin) {
		t.Error("admin on an email-less installation with a base URL: want the action advertised")
	}
	// A rep must not learn the installation's email posture from /me, which is
	// why this is a caller capability and not a deployment-posture flag.
	if emailLess.canIssuePasswordLink(context.Background(), rep) {
		t.Error("rep: want the action hidden")
	}
	// The seat ceiling sits ABOVE RBAC: serveAsHuman refuses every mutating
	// method from a read seat before the role is consulted, so advertising this
	// to a read-seat admin would offer a button that can only answer 403.
	if emailLess.canIssuePasswordLink(context.Background(), readSeatAdmin) {
		t.Error("admin on a read seat: want the action hidden, since the seat ceiling refuses it")
	}
	if NewHandlers(&Service{}).canIssuePasswordLink(context.Background(), admin) {
		t.Error("admin with no public base URL: want the action hidden, since it could only 409")
	}
	// A CONFIGURED MAILER NO LONGER HIDES IT. The installation this used to be
	// wrong about is the one with no escape: a dead relay answers 201 to an
	// invite and delivers nothing, and the admin-issued link was refused
	// precisely because a mailer was configured.
	mailed := NewHandlers(&Service{}).WithPasswordReset(nopMailer{}).WithPasswordLinkBase("https://crm.example.test")
	if !mailed.canIssuePasswordLink(context.Background(), admin) {
		t.Error("admin where email is configured: want the action advertised — the mailed flow may be dead, " +
			"and this is the only fallback")
	}
}

func TestAConfigurationRefusalDoesNotSpendTheTargetsBudget(t *testing.T) {
	// The handler decides the configuration gates before the limiter precisely
	// so a request this installation can never serve cannot exhaust the budget
	// protecting one it can. Without that order, an admin could lock a member
	// out of issuance by retrying an operation that was never going to work.
	//
	// The refusal is the MISSING BASE URL, which is the one configuration state
	// left that refuses issuance outright: a link built on an empty origin is
	// worse than no recovery at all. A configured mailer used to stand here and
	// no longer refuses anything.
	unbuildable := NewHandlers(&Service{}).WithPasswordReset(nopMailer{})
	target := ids.UserID{UUID: ids.NewV7()}
	for range 8 { // past the 5/hour per-target ceiling
		if rec := linkRequest(t, unbuildable, target, "admin"); rec.Code != http.StatusConflict {
			t.Fatalf("configuration refusal = %d, want 409", rec.Code)
		}
	}
	if !unbuildable.passwordLinkPerTarget.Allow(target.String()) {
		t.Error("the target's issuance budget was spent by refusals the installation could never serve")
	}
}

func TestTheServiceRefusesAReadSeatAdminOnItsOwn(t *testing.T) {
	// The HTTP middleware already refuses a read seat every mutating method, so
	// this can only be reached by a future non-HTTP caller — which is exactly
	// why it matters: the service is the gate the arch fitness waiver names as
	// the authority, and a role alone must not mint a takeover credential.
	readSeatAdmin := Identity{
		UserID: ids.UserID{UUID: ids.NewV7()}, Roles: []string{"admin"}, SeatType: "read",
	}
	_, _, err := (&Service{}).IssuePasswordLink(t.Context(), readSeatAdmin, ids.UserID{UUID: ids.NewV7()})
	if !errors.Is(err, apperrors.ErrSeatTierInsufficient) {
		t.Fatalf("read-seat admin = %v, want ErrSeatTierInsufficient", err)
	}
}

func TestInviteIsRefusedWhenNothingCouldDeliverTheCredential(t *testing.T) {
	// An invite creates an active member whose only way in is the set-password
	// token. With no mailer and no base URL there is neither a channel to send
	// it over nor a link to build, so a 201 would create an account nobody can
	// ever sign in as — the original defect, in the one posture the
	// admin-issued link cannot serve.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/users",
		strings.NewReader(`{"email":"nobody@acme.test","display_name":"No Body","role":"rep"}`))
	admin := Identity{UserID: ids.UserID{UUID: ids.NewV7()}, Roles: []string{"admin"}, SeatType: "full"}
	NewHandlers(&Service{}).InviteUser(rec, req.WithContext(withIdentity(req.Context(), admin)), identityapi.InviteUserParams{})
	if rec.Code != http.StatusConflict {
		t.Fatalf("invite with no delivery channel = %d, want 409: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "no_delivery_channel") {
		t.Errorf("refusal body = %s, want the no_delivery_channel code", rec.Body)
	}
}
