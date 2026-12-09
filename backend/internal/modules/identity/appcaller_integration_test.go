// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const testAppIssuer = "https://chat.example.test"

// appCtx is what the edge hands identity: the workspace and nobody acting yet.
func (e *revocationEnv) appCtx() context.Context {
	return principal.WithCorrelationID(context.Background(), ids.NewV7())
}

func (e *revocationEnv) appCaller(subject, email string) AppCaller {
	return AppCaller{Issuer: testAppIssuer, Subject: subject, Email: email, Label: "Dispact"}
}

func (e *revocationEnv) appPassports(t *testing.T, subject string) int {
	t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM passport WHERE app_issuer = $1 AND app_subject = $2`, testAppIssuer, subject).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAnAppCallerGetsOnePassportForTheMemberItNames(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-mint")
	first, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email))
	if err != nil {
		t.Fatalf("the first call: %v", err)
	}
	if first.OnBehalfOf != e.member.UserID {
		t.Fatalf("the passport acts for %v, want the member %v", first.OnBehalfOf, e.member.UserID)
	}
	if !first.Scopes.Has(principal.ScopeRead) || !first.Scopes.Has(principal.ScopeSend) {
		t.Fatalf("the app passport carries %v", first.Scopes)
	}
	again, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email))
	if err != nil {
		t.Fatalf("the second call: %v", err)
	}
	if again.PassportID != first.PassportID || e.appPassports(t, "u-1") != 1 {
		t.Fatalf("the second call used passport %v, want the first one %v, and one row", again.PassportID, first.PassportID)
	}
	var audited int
	if err := e.owner.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE entity_type = 'passport' AND entity_id = $1 AND action = 'create'`,
		first.PassportID).Scan(&audited); err != nil {
		t.Fatal(err)
	}
	if audited != 1 {
		t.Fatalf("minting the app passport left %d audit rows, want 1", audited)
	}
}

func TestARevokedAppPassportStaysRefused(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-revoked")
	agent, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.RevokePassport(e.wsCtx(e.member), e.member, agent.PassportID); err != nil {
		t.Fatalf("revoking: %v", err)
	}
	if _, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email)); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a call after the revoke answered %v, want not found", err)
	}
	if n := e.appPassports(t, "u-1"); n != 1 {
		t.Fatalf("the revoke was answered by minting a new passport (%d rows)", n)
	}
}

func TestAChangedEmailIsRefused(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-email")
	if _, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email)); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.admin.Email)); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("the same chat user vouched for another member's address and got %v, want not found", err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE app_user SET email = 'moved-'||email WHERE id = $1`, e.member.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email)); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("a member whose login changed still matched the old address: %v", err)
	}
}

func TestAnAddressNoMemberHoldsHasNoSeat(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-noseat")
	if _, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-9", "nobody@elsewhere.test")); !errors.Is(err, ErrNoSeat) {
		t.Fatalf("an unknown address answered %v, want ErrNoSeat", err)
	}
	if n := e.appPassports(t, "u-9"); n != 0 {
		t.Fatalf("an unknown address left %d passports", n)
	}
}

func TestAnExpiredAppPassportIsRenewedForTheSameMemberOnly(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-expired")
	first, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email))
	if err != nil {
		t.Fatal(err)
	}
	expire := func() {
		if _, err := e.owner.Exec(context.Background(),
			`UPDATE passport SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day'
			  WHERE app_subject = 'u-1'`); err != nil {
			t.Fatal(err)
		}
	}
	expire()
	renewed, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email))
	if err != nil {
		t.Fatalf("renewing: %v", err)
	}
	if renewed.PassportID == first.PassportID || renewed.OnBehalfOf != e.member.UserID {
		t.Fatalf("the renewal is %+v", renewed)
	}
	expire()
	if _, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.admin.Email)); !errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("an expired passport was renewed for another member: %v", err)
	}
}

// The areas a member limited the app passport to are the member's choice, so a
// renewal keeps them and an unlimited passport renews unlimited.
func TestARenewedAppPassportKeepsTheAreasItsMemberLimitedItTo(t *testing.T) {
	t.Parallel()
	expire := func(e *revocationEnv, subject string) {
		t.Helper()
		if _, err := e.owner.Exec(context.Background(),
			`UPDATE passport SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day'
			  WHERE app_subject = $1`, subject); err != nil {
			t.Fatal(err)
		}
	}
	e := setupRevocationEnv(t, "app-caller-areas")
	limited, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-limited", e.member.Email))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE passport SET work_areas = ARRAY['business'] WHERE id = $1`, limited.PassportID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-open", e.member.Email)); err != nil {
		t.Fatal(err)
	}
	expire(e, "u-limited")
	expire(e, "u-open")

	renewed, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-limited", e.member.Email))
	if err != nil {
		t.Fatalf("renewing the limited passport: %v", err)
	}
	if !renewed.Areas.Limited || len(renewed.Areas.Chosen) != 1 || renewed.Areas.Chosen[0] != "business" {
		t.Errorf("the renewed passport reaches %+v, want it limited to business", renewed.Areas)
	}
	open, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-open", e.member.Email))
	if err != nil {
		t.Fatalf("renewing the unlimited passport: %v", err)
	}
	if open.Areas.Limited {
		t.Errorf("an unlimited passport renewed limited to %+v", open.Areas)
	}
}

func TestAReleasedAppPassportLetsItsUserBeBoundAgain(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-release")
	agent, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ReleaseAppBinding(e.wsCtx(e.member), e.member, agent.PassportID); !errors.Is(err, ErrAppBindingLive) {
		t.Fatalf("releasing a live passport = %v, want refused until it is revoked", err)
	}
	if err := e.svc.RevokePassport(e.wsCtx(e.member), e.member, agent.PassportID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.ReleaseAppBinding(e.wsCtx(e.member), e.member, agent.PassportID); err != nil {
		t.Fatalf("releasing the revoked passport: %v", err)
	}
	again, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email))
	if err != nil {
		t.Fatalf("the call after the release: %v", err)
	}
	if again.PassportID == agent.PassportID || again.OnBehalfOf != e.member.UserID {
		t.Fatalf("after the release the user acts through %v for %v, want a fresh passport for the member", again.PassportID, again.OnBehalfOf)
	}
	var revoked bool
	if err := e.owner.QueryRow(context.Background(), `SELECT revoked_at IS NOT NULL FROM passport WHERE id = $1`,
		agent.PassportID).Scan(&revoked); err != nil || !revoked {
		t.Fatalf("the released passport is revoked=%v (%v), want it to stay revoked", revoked, err)
	}
}

func TestAnAdminMayReleaseAMembersAppPassport(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-release-admin")
	agent, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-1", e.member.Email))
	if err != nil {
		t.Fatal(err)
	}
	// Ending a colleague's passport takes access away and needs no recent sign-in.
	// Releasing its chat user gives access back, so it does.
	stale := auth.WithSessionProof(e.wsCtx(e.admin), false)
	if err := e.svc.RevokePassport(stale, e.admin, agent.PassportID); err != nil {
		t.Fatalf("an admin with a stale sign-in revoking a member's app passport: %v", err)
	}
	if err := e.svc.ReleaseAppBinding(stale, e.admin, agent.PassportID); !errors.As(err, new(auth.RecentSignInRequiredError)) {
		t.Fatalf("an admin with a stale sign-in releasing it = %v, want a recent sign-in required", err)
	}
	if err := e.svc.ReleaseAppBinding(e.wsCtx(e.admin), e.admin, agent.PassportID); err != nil {
		t.Fatalf("an admin releasing a member's revoked app passport: %v", err)
	}
	if n := e.appPassports(t, "u-1"); n != 0 {
		t.Fatalf("after the release %d passports still name the user, want none", n)
	}
}

// A member who limits an app passport that a renewal has just replaced limits
// the passport the app now calls with.
func TestLimitingARenewedAppPassportReachesItsReplacement(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-stale-areas")
	first, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-stale", e.member.Email))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE passport SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE id = $1`,
		first.PassportID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-stale", e.member.Email)); err != nil {
		t.Fatalf("renewing: %v", err)
	}

	limit := principal.WorkAreas{Limited: true, Chosen: []string{"business"}}
	if err := e.svc.SetPassportAreas(e.wsCtx(e.member), e.member, first.PassportID, limit); err != nil {
		t.Fatalf("limiting the replaced passport: %v", err)
	}
	renewed, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-stale", e.member.Email))
	if err != nil {
		t.Fatal(err)
	}
	if renewed.PassportID == first.PassportID {
		t.Fatal("the renewal kept the expired passport")
	}
	if !renewed.Areas.Limited || len(renewed.Areas.Chosen) != 1 || renewed.Areas.Chosen[0] != "business" {
		t.Errorf("the app calls with a passport reaching %+v, want it limited to business", renewed.Areas)
	}
	var audited int
	if err := e.owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_log
		 WHERE entity_type = 'passport' AND entity_id = $1 AND action = 'update'`, renewed.PassportID).Scan(&audited); err != nil {
		t.Fatal(err)
	}
	if audited != 1 {
		t.Errorf("the replacement passport's limit left %d audit rows, want 1", audited)
	}
}

// Two area changes on the old and the new passport of one binding both land.
// The binding is locked in one order, so neither deadlocks.
func TestTwoAreaChangesOnOneBindingDoNotDeadlock(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-area-race")
	first, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-race", e.member.Email))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE passport SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE id = $1`,
		first.PassportID); err != nil {
		t.Fatal(err)
	}
	second, err := e.svc.AuthenticateAppCaller(e.appCtx(), e.appCaller("u-race", e.member.Email))
	if err != nil {
		t.Fatal(err)
	}
	for range 20 {
		var wg sync.WaitGroup
		failures := make(chan error, 2)
		for _, passport := range []ids.PassportID{first.PassportID, second.PassportID} {
			wg.Go(func() {
				limit := principal.WorkAreas{Limited: true, Chosen: []string{"business"}}
				failures <- e.svc.SetPassportAreas(e.wsCtx(e.member), e.member, passport, limit)
			})
		}
		wg.Wait()
		close(failures)
		for err := range failures {
			if err != nil {
				t.Fatalf("an area change failed beside another on the same binding: %v", err)
			}
		}
	}
}

// A renewal minting while a member limits the expiring passport cannot slip
// past the limit. The replacement never keeps the old areas.
func TestALimitRacingARenewalReachesTheReplacement(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "app-caller-renewal-race")
	caller := e.appCaller("u-renew-race", e.member.Email)
	first, err := e.svc.AuthenticateAppCaller(e.appCtx(), caller)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE passport SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE id = $1`,
		first.PassportID); err != nil {
		t.Fatal(err)
	}
	// Every setup exit reports on setup, so a failed setup fails the test
	// instead of leaving it waiting for an id that never comes.
	type minted struct {
		id  ids.PassportID
		err error
	}
	setup, release := make(chan minted, 1), make(chan struct{})
	renewal := make(chan error, 1)
	go func() {
		err := e.svc.db.Tx(e.appCtx(), func(tx pgx.Tx) error {
			id, err := func() (ids.PassportID, error) {
				if err := lockAuthorization(e.appCtx(), tx); err != nil {
					return ids.PassportID{}, err
				}
				expired, _, err := newestAppBinding(e.appCtx(), tx, caller)
				if err != nil {
					return ids.PassportID{}, err
				}
				return mintAppPassport(e.appCtx(), tx, caller, expired, true)
			}()
			setup <- minted{id, err}
			if err != nil {
				return err
			}
			<-release
			return nil
		})
		select {
		case setup <- minted{err: err}:
		default:
		}
		renewal <- err
	}()
	ready := <-setup
	if ready.err != nil {
		t.Fatalf("setting up the renewal: %v", ready.err)
	}
	replacement := ready.id
	limited := make(chan error, 1)
	go func() {
		limit := principal.WorkAreas{Limited: true, Chosen: []string{"business"}}
		limited <- e.svc.SetPassportAreas(e.wsCtx(e.member), e.member, first.PassportID, limit)
	}()
	waitForALockWaiter(t, e)
	close(release)
	if err := <-renewal; err != nil {
		t.Fatalf("renewing: %v", err)
	}
	if err := <-limited; err != nil {
		t.Fatalf("limiting: %v", err)
	}
	var areas []string
	if err := e.owner.QueryRow(context.Background(), `SELECT work_areas FROM passport WHERE id = $1`, replacement).Scan(&areas); err != nil {
		t.Fatal(err)
	}
	if len(areas) != 1 || areas[0] != "business" {
		t.Errorf("the replacement minted during the limit reaches %v, want only business", areas)
	}
}
