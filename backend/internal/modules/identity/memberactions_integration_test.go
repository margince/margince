// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

// The roster's allowed actions agree with the member verbs: every action it
// offers on a member, the real handler accepts, and every one it withholds,
// the handler refuses or answers without changing the member.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// quietRelay takes every mail and keeps none, for suites that only ask whether
// a verb was offered and accepted.
type quietRelay struct{}

func (quietRelay) Send(context.Context, string, string, string) error { return nil }

// mailingRoster is the handlers of an installation that can mail a link, so
// resend_invite is offered at all.
func mailingRoster(e *revocationEnv) Handlers {
	return NewHandlers(e.svc).WithPasswordReset(quietRelay{}).WithPasswordLinkBase("https://crm.example.test")
}

// rosterActions reads the management roster through the handler, as caller.
func rosterActions(t *testing.T, e *revocationEnv, h Handlers, caller Identity) map[ids.UUID][]identityapi.UserAllowedActions {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/users?include_inactive=true", nil).
		WithContext(withIdentity(e.wsCtx(caller), caller))
	inactive, limit := true, 200
	h.ListUsers(rec, req, identityapi.ListUsersParams{IncludeInactive: &inactive, Limit: &limit})
	if rec.Code != http.StatusOK {
		t.Fatalf("roster status = %d: %s", rec.Code, rec.Body)
	}
	var page identityapi.UserListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	out := map[ids.UUID][]identityapi.UserAllowedActions{}
	for _, user := range page.Data {
		if user.AllowedActions == nil {
			t.Fatalf("%s carries no allowed_actions on a member administrator's roster", user.Email)
		}
		out[ids.UUID(user.Id)] = *user.AllowedActions
	}
	return out
}

// callMemberVerb runs one member verb through its handler and answers the
// status code.
func callMemberVerb(e *revocationEnv, h Handlers, caller Identity, action memberAction, target ids.UserID, toRole string) int {
	rec := httptest.NewRecorder()
	body := "{}"
	if action == actionChangeRole {
		body = `{"role":"` + toRole + `"}`
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/users/"+target.String(), strings.NewReader(body)).
		WithContext(withIdentity(e.wsCtx(caller), caller))
	id := commonapi.Id(target.UUID)
	switch action {
	case actionChangeRole:
		h.ChangeUserRole(rec, req, id)
	case actionIssuePasswordLink:
		h.IssueUserPasswordLink(rec, req, id)
	case actionResendInvite:
		h.ResendUserInvite(rec, req, id, identityapi.ResendUserInviteParams{})
	case actionDeactivate:
		h.DeactivateUser(rec, req, id)
	case actionReactivate:
		h.ReactivateUser(rec, req, id)
	case actionHandOver:
		// The handover is served outside this module, behind this gate.
		ctx := actorCtx(e.wsCtx(caller), caller)
		if err := e.svc.db.Tx(ctx, func(tx pgx.Tx) error { return AdmitMemberHandover(ctx, tx, RbacObjects{}, target) }); err != nil {
			return http.StatusForbidden
		}
		return http.StatusOK
	}
	return rec.Code
}

// memberState is what a member verb changes, read as the admin.
func memberState(t *testing.T, e *revocationEnv, userID ids.UserID) string {
	t.Helper()
	row, err := e.svc.GetUser(e.wsCtx(e.admin), e.admin, userID)
	if err != nil {
		t.Fatal(err)
	}
	return row.Status + " " + strings.Join(row.Roles, ",")
}

// assertOfferAgrees calls action on target and holds the answer to the offer.
func assertOfferAgrees(t *testing.T, e *revocationEnv, h Handlers, caller Identity, offered []identityapi.UserAllowedActions,
	action memberAction, name string, target ids.UserID, toRole string,
) {
	t.Helper()
	listed := slices.Contains(offered, identityapi.UserAllowedActions(action))
	before := memberState(t, e, target)
	code := callMemberVerb(e, h, caller, action, target, toRole)
	accepted := code < http.StatusBadRequest
	switch {
	case listed && !accepted:
		t.Errorf("%s on %s: offered, and the handler answered %d", action, name, code)
	case !listed && accepted && action != actionIssuePasswordLink && memberState(t, e, target) != before:
		t.Errorf("%s on %s: withheld, and the handler changed the member (%d)", action, name, code)
	case !listed && accepted && action == actionHandOver:
		t.Errorf("%s on %s: withheld, and the gate admitted it", action, name)
	case !listed && accepted && (action == actionIssuePasswordLink || action == actionResendInvite):
		t.Errorf("%s on %s: withheld, and the handler minted a link", action, name)
	}
}

func TestTheRosterOffersADelegatedAdministratorExactlyTheVerbsTheHandlersAccept(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "allowed-actions")
	h := mailingRoster(e)
	delegate := e.customRole(t, "Member admin", "rep", map[string]storedGrant{objectUserAdmin: fullGrant})
	repCopy := e.customRole(t, "Rep copy", "rep", nil)
	auditor := e.customRole(t, "Auditor", "rep", map[string]storedGrant{"audit_log": {Read: true}})
	closer := e.customRole(t, "Closer", "rep", map[string]storedGrant{"deal": fullGrant})

	// Each verb gets its own caller and targets: every verb it admits changes
	// the member, and the next verb must meet the member as the offer saw it.
	for _, action := range []memberAction{actionChangeRole, actionIssuePasswordLink, actionResendInvite, actionDeactivate, actionReactivate, actionHandOver} {
		tag := string(action)
		caller := e.seat(t, "delegate-"+tag, delegate)
		deactivated := e.seat(t, "gone-"+tag, "rep")
		if err := e.svc.DeactivateUser(e.wsCtx(e.admin), e.admin, DeactivateUserInput{UserID: deactivated.UserID}); err != nil {
			t.Fatal(err)
		}
		targets := map[string]ids.UserID{
			"an admin":                      e.seat(t, "admin-"+tag, roleAdmin).UserID,
			"a wider administration grant":  e.seat(t, "auditor-"+tag, auditor).UserID,
			"a wider record grant":          e.seat(t, "closer-"+tag, closer).UserID,
			"a narrower role":               e.seat(t, "rep-"+tag, "rep").UserID,
			"a deactivated narrower member": deactivated.UserID,
			"the caller":                    caller.UserID,
		}
		offers := rosterActions(t, e, h, caller)
		offeredAnywhere := false
		for name, target := range targets {
			offeredAnywhere = offeredAnywhere || slices.Contains(offers[target.UUID], identityapi.UserAllowedActions(action))
			assertOfferAgrees(t, e, h, caller, offers[target.UUID], action, name, target, repCopy)
		}
		// A roster offering nothing would agree with every refusal above.
		if !offeredAnywhere {
			t.Errorf("%s is offered on no target; the agreement above held vacuously", action)
		}
	}
}

// The literal admin is the sole admin here, so the roster withholds the two
// verbs that would leave nobody able to administer members, and the handlers
// refuse them.
func TestTheRosterWithholdsWhatWouldRemoveTheLastAdmin(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "allowed-last-admin")
	h := NewHandlers(e.svc).WithPasswordLinkBase("https://crm.example.test")
	offered := rosterActions(t, e, h, e.admin)[e.admin.UserID.UUID]
	for _, action := range []memberAction{actionChangeRole, actionDeactivate} {
		if slices.Contains(offered, identityapi.UserAllowedActions(action)) {
			t.Errorf("%s is offered on the sole admin", action)
		}
		assertOfferAgrees(t, e, h, e.admin, offered, action, "the sole admin", e.admin.UserID, "rep")
	}
	if !slices.Contains(offered, identityapi.UserAllowedActions(actionIssuePasswordLink)) {
		t.Errorf("the sole admin's own password link is withheld: %v", offered)
	}
}

// An installation with no public base URL builds no link, so the roster never
// offers one.
func TestTheRosterOffersNoPasswordLinkWithoutABaseURL(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "allowed-no-base")
	offers := rosterActions(t, e, NewHandlers(e.svc), e.admin)
	for user, offered := range offers {
		if slices.Contains(offered, identityapi.UserAllowedActions(actionIssuePasswordLink)) {
			t.Errorf("%s is offered a password link on an installation that cannot build one", user)
		}
	}
	if !slices.Contains(offers[e.member.UserID.UUID], identityapi.UserAllowedActions(actionDeactivate)) {
		t.Errorf("the member's offer %v lost more than the link", offers[e.member.UserID.UUID])
	}
}

// A caller holding one user_admin verb is offered exactly the actions that
// verb opens, and the handlers agree for the ones it does not.
func TestTheRosterOffersOnlyTheVerbsTheCallerHolds(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "allowed-verbs")
	h := mailingRoster(e)
	repCopy := e.customRole(t, "Rep copy", "rep", nil)
	for verb, want := range map[string][]memberAction{
		"delete": {actionDeactivate},
		"update": {actionChangeRole, actionIssuePasswordLink, actionResendInvite, actionHandOver, actionEdit},
	} {
		grant := storedGrant{Read: true, Delete: verb == "delete", Update: verb == "update"}
		caller := e.seat(t, "holder-"+verb, e.customRole(t, "Holds "+verb, "rep", map[string]storedGrant{objectUserAdmin: grant}))
		target := e.seat(t, "target-"+verb, "rep")
		offered := rosterActions(t, e, h, caller)[target.UserID.UUID]
		got := make([]memberAction, 0, len(offered))
		for _, action := range offered {
			got = append(got, memberAction(action))
		}
		if !slices.Equal(got, want) {
			t.Errorf("a %s holder is offered %v on a rep, want %v", verb, got, want)
		}
		for _, action := range []memberAction{actionChangeRole, actionIssuePasswordLink, actionResendInvite, actionDeactivate, actionHandOver} {
			assertOfferAgrees(t, e, h, caller, offered, action, "a rep", target.UserID, repCopy)
		}
	}
}

// The sole admin holding a second role may still be given admin alone, which
// keeps an administrator; the roster offers the change, and every other
// choice for them is refused.
func TestTheRosterOffersTheSoleAdminARoleChangeThatKeepsAdmin(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "allowed-sole-admin-extra")
	h := NewHandlers(e.svc).WithPasswordLinkBase("https://crm.example.test")
	extra := e.customRole(t, "Extra", "rep", nil)
	if _, err := e.owner.Exec(context.Background(),
		`INSERT INTO role_assignment (role_id, user_id) VALUES ($1, $2)`,
		e.roleID(t, extra), e.admin.UserID); err != nil {
		t.Fatal(err)
	}
	offered := rosterActions(t, e, h, e.admin)[e.admin.UserID.UUID]
	if !slices.Contains(offered, identityapi.UserAllowedActions(actionChangeRole)) {
		t.Fatalf("the sole admin holding [admin, %s] is offered %v, want change_role", extra, offered)
	}
	if code := callMemberVerb(e, h, e.admin, actionChangeRole, e.admin.UserID, "rep"); code != http.StatusConflict {
		t.Errorf("demoting the sole admin to rep answered %d, want 409", code)
	}
	assertOfferAgrees(t, e, h, e.admin, offered, actionChangeRole, "the sole admin", e.admin.UserID, roleAdmin)
	if got := memberState(t, e, e.admin.UserID); got != "active admin" {
		t.Errorf("the sole admin after keeping admin alone = %q, want %q", got, "active admin")
	}
}

// Removal is offered only on a deactivated member. The retirement preview
// blocks it on anyone else, and an offer there opens a dialog that cannot
// confirm.
func TestTheRosterOffersRemovalOnlyOnADeactivatedMember(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "allowed-remove")
	h := NewHandlers(e.svc)
	active := e.seat(t, "remove-active", "rep")
	gone := e.seat(t, "remove-gone", "rep")
	if err := e.svc.DeactivateUser(e.wsCtx(e.admin), e.admin, DeactivateUserInput{UserID: gone.UserID}); err != nil {
		t.Fatal(err)
	}
	offers := rosterActions(t, e, h, e.admin)
	remove := identityapi.UserAllowedActions(actionRemove)
	if slices.Contains(offers[active.UserID.UUID], remove) {
		t.Errorf("an active member is offered remove: %v", offers[active.UserID.UUID])
	}
	if !slices.Contains(offers[gone.UserID.UUID], remove) {
		t.Errorf("a deactivated member is not offered remove: %v", offers[gone.UserID.UUID])
	}
}

// rosterRefusals reads the management roster's unavailable_actions, as caller.
func rosterRefusals(t *testing.T, e *revocationEnv, h Handlers, caller Identity) map[ids.UUID][]identityapi.MemberUnavailableAction {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/users?include_inactive=true", nil).
		WithContext(withIdentity(e.wsCtx(caller), caller))
	inactive, limit := true, 200
	h.ListUsers(rec, req, identityapi.ListUsersParams{IncludeInactive: &inactive, Limit: &limit})
	if rec.Code != http.StatusOK {
		t.Fatalf("roster status = %d: %s", rec.Code, rec.Body)
	}
	var page identityapi.UserListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	out := map[ids.UUID][]identityapi.MemberUnavailableAction{}
	for _, user := range page.Data {
		if user.UnavailableActions == nil {
			t.Fatalf("%s carries no unavailable_actions on a member administrator's roster", user.Email)
		}
		out[ids.UUID(user.Id)] = *user.UnavailableActions
	}
	return out
}

func mergeReasons(refused []identityapi.MemberUnavailableAction) []string {
	var out []string
	for _, r := range refused {
		if r.Action == identityapi.MemberUnavailableActionAction(actionMerge) {
			out = append(out, string(r.Reason))
		}
	}
	slices.Sort(out)
	return out
}

// A used account is offered merge and flagged as needing confirmation. An
// unused one is offered merge with no flag. Only a real refusal is a reason.
func TestTheRosterOffersMergeOnAUsedMemberAndSaysItNeedsConfirmation(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "refused-merge")
	h := NewHandlers(e.svc)
	unused := e.seat(t, "refused-unused", "rep")
	passworded := e.seat(t, "refused-password", "rep")
	linked := e.seat(t, "refused-linked", "rep")
	if _, err := e.owner.Exec(context.Background(), `UPDATE app_user SET password_hash = 'x' WHERE id = $1`, passworded.UserID); err != nil {
		t.Fatal(err)
	}
	linkFederatedIdentityRow(t, e.owner, linked.UserID, "refused-linked-subject")

	offers := rosterActions(t, e, h, e.admin)
	refusals := rosterRefusals(t, e, h, e.admin)
	needs := rosterNeedsConfirmation(t, e, h, e.admin)
	merge := identityapi.UserAllowedActions(actionMerge)
	for name, want := range map[string]struct {
		id    ids.UserID
		needs bool
	}{"unused": {unused.UserID, false}, "password only": {passworded.UserID, true}, "linked provider": {linked.UserID, true}} {
		if !slices.Contains(offers[want.id.UUID], merge) {
			t.Errorf("%s: merge is not offered: %v", name, offers[want.id.UUID])
		}
		if len(mergeReasons(refusals[want.id.UUID])) != 0 {
			t.Errorf("%s: refused with %v", name, refusals[want.id.UUID])
		}
		if needs[want.id.UUID] != want.needs {
			t.Errorf("%s: merge_needs_confirmation = %v, want %v", name, needs[want.id.UUID], want.needs)
		}
	}
	if got := mergeReasons(refusals[e.admin.UserID.UUID]); !slices.Contains(got, reasonSelf) {
		t.Errorf("the caller's own row: reasons = %v, want self", got)
	}
	for id, offered := range offers {
		if slices.Contains(offered, merge) && len(mergeReasons(refusals[id])) > 0 {
			t.Errorf("%s is offered merge and refused it: %v", id, refusals[id])
		}
	}
}

// rosterNeedsConfirmation reads merge_needs_confirmation off the roster.
func rosterNeedsConfirmation(t *testing.T, e *revocationEnv, h Handlers, caller Identity) map[ids.UUID]bool {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/users?include_inactive=true", nil).
		WithContext(withIdentity(e.wsCtx(caller), caller))
	inactive, limit := true, 200
	h.ListUsers(rec, req, identityapi.ListUsersParams{IncludeInactive: &inactive, Limit: &limit})
	var page identityapi.UserListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	out := map[ids.UUID]bool{}
	for _, user := range page.Data {
		out[ids.UUID(user.Id)] = user.MergeNeedsConfirmation != nil && *user.MergeNeedsConfirmation
	}
	return out
}

// A caller without the user_admin delete grant is told nothing about merge,
// not even that the sole administrator cannot be merged.
func TestTheRosterGivesNoMergeReasonToACallerWithoutTheVerb(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "refused-merge-no-verb")
	h := NewHandlers(e.svc)
	updater := e.seat(t, "noverb-holder", e.customRole(t, "Updates only", "rep",
		map[string]storedGrant{objectUserAdmin: {Read: true, Update: true}}))
	if got := mergeReasons(rosterRefusals(t, e, h, updater)[e.admin.UserID.UUID]); len(got) != 0 {
		t.Errorf("a caller without the delete verb is told %v", got)
	}
}
