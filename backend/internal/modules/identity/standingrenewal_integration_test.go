// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

// The renewal seen from this module: which proofs run it, and that a sign-in
// never depends on it. The answers themselves live in another module, so a
// stand-in holds one here. compose/integration/jobfanout tests the two together.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/agentgrant"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// oneAnswer is a store in which the member allowed the Morning brief.
type oneAnswer struct {
	agentgrant.Store
	passport ids.PassportID
	resumed  int
	fault    error
}

func (a *oneAnswer) MyAnswerTx(ctx context.Context, tx pgx.Tx, spec string) (agentgrant.Answer, bool, error) {
	if a.fault != nil {
		_, err := tx.Exec(ctx, `SELECT 1 / 0`)
		return agentgrant.Answer{}, false, errors.Join(a.fault, err)
	}
	return agentgrant.Answer{
		Spec: spec, State: agentgrant.StateGranted, PassportID: &a.passport, PassportScopes: []string{"read", "write"},
	}, spec == "morning_brief", nil
}

func (a *oneAnswer) ResumedTx(context.Context, pgx.Tx) error { a.resumed++; return nil }

// expiringBrief gives the member a standing passport with a day left.
func (e *revocationEnv) expiringBrief(t *testing.T) *oneAnswer {
	t.Helper()
	answer := &oneAnswer{}
	if err := e.svc.db.Tx(e.wsOnlyCtx(), func(tx pgx.Tx) error {
		return tx.QueryRow(e.wsOnlyCtx(), `
			INSERT INTO passport (on_behalf_of, granted_by, scopes, token_hash, expires_at)
			VALUES ($1, $1, ARRAY['read','write'], md5(gen_random_uuid()::text)||md5('x'), now()+interval '1 day') RETURNING id`,
			e.member.UserID).Scan(&answer.passport)
	}); err != nil {
		t.Fatal(err)
	}
	e.svc.WithStandingGrants(answer)
	return answer
}

func (e *revocationEnv) daysLeft(t *testing.T, passport ids.PassportID) (days float64) {
	t.Helper()
	if err := e.svc.db.Tx(e.wsOnlyCtx(), func(tx pgx.Tx) error {
		return tx.QueryRow(e.wsOnlyCtx(), `SELECT extract(epoch FROM expires_at-now())/86400 FROM passport WHERE id=$1`, passport).Scan(&days)
	}); err != nil {
		t.Fatal(err)
	}
	return days
}

func TestOnlyTheSecondFactorRenewsForAMemberWhoHasOne(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "standing-mfa")
	e.withVault()
	base := time.Unix(1_760_000_000, 0)
	e.atInstant(base)
	secret := e.enrolMemberMFA(t)
	answer := e.expiringBrief(t)

	if _, _, err := e.svc.Login(e.wsOnlyCtx(), e.member.Email, memberPassword, noDevice); !errors.Is(err, errMFARequired) {
		t.Fatalf("the password alone → %v, want the second step", err)
	}
	if days := e.daysLeft(t, answer.passport); days > 1 {
		t.Fatalf("half a sign-in renewed the passport to %.1f days", days)
	}
	e.atInstant(base.Add(totpStep))
	code, err := totpCodeAt(secret, e.svc.now(), totpDigits)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.svc.CompleteMFAChallenge(e.wsOnlyCtx(), e.member.UserID, MFAChallenge{Jti: freshJti(), Epoch: e.memberEpoch(t)}, code, ""); err != nil {
		t.Fatal(err)
	}
	if days := e.daysLeft(t, answer.passport); days < 36.9 || answer.resumed != 1 {
		t.Fatalf("the whole sign-in left %.1f days and settled %d times, want 37 and once", days, answer.resumed)
	}
}

func TestASignInNeverFailsWithItsRenewal(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "standing-fault")
	answer := e.expiringBrief(t)
	answer.fault = errors.New("the answers cannot be read")
	_, session, err := e.svc.Login(e.wsOnlyCtx(), e.member.Email, memberPassword, noDevice)
	if err != nil {
		t.Fatalf("the sign-in failed with its renewal: %v", err)
	}
	if _, err := e.svc.Authenticate(e.wsOnlyCtx(), session.Token); err != nil {
		t.Fatalf("the session does not work: %v", err)
	}
}

// A standing passport outlives the longest session an operator allows, and
// never the longest a passport may live.
func TestAStandingPassportOutlivesEverySession(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	for absolute, want := range map[time.Duration]time.Duration{
		7 * day: 37 * day, 30 * day: 37 * day, 60 * day: 67 * day, 120 * day: maxPassportTTL,
	} {
		s := (&Service{}).WithSessionLifetimes(SessionLifetimes{Idle: day, Absolute: absolute})
		if got := s.standingLifetime(); got != want {
			t.Errorf("sessions of %s give a standing passport %s, want %s", absolute, got, want)
		}
	}
}
