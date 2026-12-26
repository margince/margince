// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

// What a member turned on stays on while they use the product, and ends with
// their own no or their departure. The clock moves by aging the rows, so the
// database judges every end date as it does in production.

import (
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	agentsapi "github.com/margince/margince/backend/internal/contracts/agents"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const runnerEmail = "runner@fable.test"

// standingSpecs are the agents a member can keep running.
var standingSpecs = []string{"morning_brief", "overnight_at_risk_sweep", "home_review"}

func (re *runnerEnv) turnOnEverything(t *testing.T) {
	t.Helper()
	for _, spec := range standingSpecs {
		if status := re.Call(t, http.MethodPut, "/v1/me/agent-grants/"+spec, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
			t.Fatalf("turning on %s returned %d", spec, status)
		}
	}
}

// running is the agents the next night runs for the signed-in member's company.
func (re *runnerEnv) running(t *testing.T) []string {
	t.Helper()
	var on []string
	for _, spec := range standingSpecs {
		grants, err := re.store.LiveGrantsFor(re.wsCtx, spec)
		if err != nil {
			t.Fatal(err)
		}
		if len(grants) > 0 {
			on = append(on, spec)
		}
	}
	return on
}

// passDays lets days go by for every session, passport and answer.
func (re *runnerEnv) passDays(t *testing.T, days int) {
	t.Helper()
	for _, statement := range []string{
		`UPDATE session SET created_at=created_at-$1::int*interval '1 day', proved_at=proved_at-$1::int*interval '1 day',
		        last_seen_at=last_seen_at-$1::int*interval '1 day', idle_expires_at=idle_expires_at-$1::int*interval '1 day',
		        expires_at=expires_at-$1::int*interval '1 day'`,
		`UPDATE passport SET created_at=created_at-$1::int*interval '1 day', expires_at=expires_at-$1::int*interval '1 day',
		        revoked_at=revoked_at-$1::int*interval '1 day'`,
		`UPDATE agent_standing_grant SET decided_at=decided_at-$1::int*interval '1 day', stop_told_at=stop_told_at-$1::int*interval '1 day'`,
	} {
		if _, err := re.Owner.Exec(t.Context(), statement, days); err != nil {
			t.Fatal(err)
		}
	}
}

func (re *runnerEnv) logIn(t *testing.T, password string) {
	t.Helper()
	if status := re.Call(t, http.MethodPost, "/v1/auth/login", integration.AnyMap{"email": runnerEmail, "password": password}, nil, nil); status != http.StatusOK {
		t.Fatalf("signing in returned %d", status)
	}
}

func (re *runnerEnv) myGrants(t *testing.T) map[string]agentsapi.MyAgentGrant {
	t.Helper()
	var list agentsapi.MyAgentGrants
	if status := re.Call(t, http.MethodGet, "/v1/me/agent-grants", nil, nil, &list); status != http.StatusOK {
		t.Fatalf("reading the answers returned %d", status)
	}
	out := map[string]agentsapi.MyAgentGrant{}
	for _, grant := range list.Data {
		out[string(grant.Spec)] = grant
	}
	return out
}

func (re *runnerEnv) wantRunning(t *testing.T, when string, want ...string) {
	t.Helper()
	if got := re.running(t); !slices.Equal(got, want) {
		t.Fatalf("%s, %v runs tonight, want %v", when, got, want)
	}
}

// The member opens the product every day and signs in only when their session
// has lived its full 30 days. Not one night of four months is missed, and
// nothing is ever asked of them.
func TestNothingStopsForAMemberWhoKeepsUsingTheProduct(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.turnOnEverything(t)
	var signIns []int
	for day := 1; day <= 120; day++ {
		re.passDays(t, 1)
		re.wantRunning(t, "before the member opens the product", standingSpecs...)
		switch status := re.Call(t, http.MethodGet, "/v1/me", nil, nil, nil); status {
		case http.StatusOK:
		case http.StatusUnauthorized:
			signIns = append(signIns, day)
			re.logIn(t, apptest.AdminPassword)
		default:
			t.Fatalf("day %d: opening the product returned %d", day, status)
		}
	}
	if !slices.Equal(signIns, []int{30, 60, 90, 120}) {
		t.Fatalf("the sessions ended on days %v, so this did not cover a browser signed in for its full 30 days", signIns)
	}
}

// A session that ends unseen leaves a week to sign in again before a night is
// missed. After that week it stops, and the next sign-in starts it again.
func TestWhatStoppedStartsAgainAtTheNextSignIn(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.turnOnEverything(t)
	re.passDays(t, 36)
	re.wantRunning(t, "six days after the session ended", standingSpecs...)
	re.passDays(t, 1)
	re.wantRunning(t, "a week after the session ended")

	re.logIn(t, apptest.AdminPassword)
	re.wantRunning(t, "after the next sign-in", standingSpecs...)
	for spec, grant := range re.myGrants(t) {
		if grant.StoppedAt != nil || !grant.CredentialUsable {
			t.Errorf("%s still reads as stopped: %+v", spec, grant)
		}
	}
}

func TestANewPasswordKeepsWhatItsMemberTurnedOn(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true, "if_unanswered": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("the Home default returned %d", status)
	}
	if status := re.answerGrant(t, true); status != http.StatusOK {
		t.Fatalf("turning the brief on returned %d", status)
	}
	before := re.myGrants(t)
	const chosen = "a-longer-staple-battery"
	if status := re.Call(t, http.MethodPost, "/v1/auth/change-password", integration.AnyMap{
		"current_password": apptest.AdminPassword, "new_password": chosen,
	}, nil, nil); status != http.StatusNoContent {
		t.Fatalf("changing the password returned %d", status)
	}
	re.wantRunning(t, "right after the member's own change", "morning_brief", "home_review")
	after := re.myGrants(t)
	if home := after["home_review"]; home.Defaulted == nil || !*home.Defaulted || home.DecidedAt != nil {
		t.Errorf("the default became an answer of the member's own: %+v", home)
	}
	if was, now := before["morning_brief"].DecidedAt, after["morning_brief"].DecidedAt; was == nil || now == nil || !was.Equal(*now) {
		t.Errorf("the date of the member's answer moved from %v to %v", was, now)
	}

	// An operator's reset ends it all until the member has a password of their own.
	if err := pgx.BeginFunc(t.Context(), re.pool, func(tx pgx.Tx) error {
		return identity.OperatorResetPassword(t.Context(), tx, runnerEmail, "operator-chose-this-one")
	}); err != nil {
		t.Fatal(err)
	}
	re.wantRunning(t, "after an operator's reset")
	re.logIn(t, "operator-chose-this-one")
	re.wantRunning(t, "with a password somebody else chose")
	if status := re.Call(t, http.MethodPost, "/v1/auth/change-password", integration.AnyMap{
		"current_password": "operator-chose-this-one", "new_password": apptest.AdminPassword,
	}, nil, nil); status != http.StatusNoContent {
		t.Fatalf("choosing a password returned %d", status)
	}
	re.wantRunning(t, "after the member chose their own", "morning_brief", "home_review")

	var live int
	if err := re.Owner.QueryRow(t.Context(), `SELECT count(*) FROM passport WHERE revoked_at IS NULL AND expires_at > now()`).Scan(&live); err != nil || live != 2 {
		t.Errorf("%d passports work, want the two behind the answers: %v", live, err)
	}
}

func TestEveryWayToProveWhoYouAreRenews(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.turnOnEverything(t)
	for name, prove := range map[string]func(){
		"the password again": func() {
			re.logIn(t, apptest.AdminPassword)
			re.passDays(t, 5)
			if status := re.Call(t, http.MethodPost, "/v1/auth/reauthenticate", integration.AnyMap{"password": apptest.AdminPassword}, nil, nil); status != http.StatusNoContent {
				t.Fatalf("proving again returned %d", status)
			}
		},
		"Google": func() {
			if _, err := compose.IdentityService(re.pool).LoginViaFederatedIdentity(principal.WithCorrelationID(t.Context(), ids.NewV7()), "google",
				identity.OIDCClaims{Subject: "standing-renewal", Email: runnerEmail}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		re.passDays(t, 20)
		prove()
		var days float64
		if err := re.Owner.QueryRow(t.Context(), `
			SELECT extract(epoch FROM min(p.expires_at) - now())/86400
			  FROM agent_standing_grant g JOIN passport p ON p.id=g.passport_id`).Scan(&days); err != nil || days < 36.9 {
			t.Errorf("%s leaves %.1f days, want 37: %v", name, days, err)
		}
	}
}

func TestAMembersOwnNoIsNeverRenewed(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.turnOnEverything(t)
	if status := re.answerGrant(t, false); status != http.StatusOK {
		t.Fatalf("turning the brief off returned %d", status)
	}
	var passport string
	if err := re.Owner.QueryRow(t.Context(), `SELECT passport_id::text FROM agent_standing_grant WHERE agent_spec='home_review'`).Scan(&passport); err != nil {
		t.Fatal(err)
	}
	if status := re.Call(t, http.MethodDelete, "/v1/passports/"+passport, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("deleting the passport returned %d", status)
	}
	re.logIn(t, apptest.AdminPassword)
	re.wantRunning(t, "after two answers were withdrawn", "overnight_at_risk_sweep")
	for _, spec := range []string{"morning_brief", "home_review"} {
		if grant := re.myGrants(t)[spec]; grant.State != agentsapi.MyAgentGrantStateDeclined || grant.StoppedAt != nil {
			t.Errorf("%s reads as %+v, want the member's own no", spec, grant)
		}
	}
}

// aSeller is a second member with every preparation on, who shares the admin's password.
func (re *runnerEnv) aSeller(t *testing.T) (*runnerEnv, string) {
	t.Helper()
	const email = "seller@fable.test"
	var id string
	if err := re.Owner.QueryRow(t.Context(), `
		WITH seller AS (
			INSERT INTO app_user (email, display_name, status, password_hash)
			SELECT $1, 'Seller', 'active', password_hash FROM app_user WHERE email=$2
			RETURNING id
		), given AS (
			INSERT INTO role_assignment (user_id, role_id) SELECT seller.id, role.id FROM seller, role WHERE role.key='rep'
		)
		SELECT id::text FROM seller`, email, runnerEmail).Scan(&id); err != nil {
		t.Fatal(err)
	}
	seller := *re
	seller.AppEnv = re.AsSecondSeat(t, email, apptest.AdminPassword)
	seller.turnOnEverything(t)
	return &seller, id
}

func TestADepartedMemberKeepsNothingEvenWhenTheyReturn(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	seller, id := re.aSeller(t)
	re.wantRunning(t, "before the member leaves", standingSpecs...)
	for _, act := range []string{"deactivate", "reactivate"} {
		if status := re.Call(t, http.MethodPost, "/v1/users/"+id+"/"+act, integration.AnyMap{}, nil, nil); status >= http.StatusMultipleChoices {
			t.Fatalf("%s returned %d", act, status)
		}
		re.wantRunning(t, "after "+act)
	}
	if status := seller.Call(t, http.MethodPost, "/v1/auth/login", integration.AnyMap{"email": "seller@fable.test", "password": apptest.AdminPassword}, nil, nil); status != http.StatusOK {
		t.Fatalf("the member could not sign in again: %d", status)
	}
	re.wantRunning(t, "after the member came back")
	for spec, grant := range seller.myGrants(t) {
		if grant.State != agentsapi.MyAgentGrantStateDeclined {
			t.Errorf("%s reads as %+v, want off", spec, grant)
		}
	}
}

// A passport that covers less than the agent needs today stays as narrow as the
// member made it, and is not renewed.
func TestARenewalNeverAddsRights(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	re.turnOnEverything(t)
	if _, err := re.Owner.Exec(t.Context(), `
		UPDATE passport SET scopes=ARRAY['read'], expires_at=now()+interval '5 days'
		 WHERE id=(SELECT passport_id FROM agent_standing_grant WHERE agent_spec='morning_brief')`); err != nil {
		t.Fatal(err)
	}
	re.logIn(t, apptest.AdminPassword)
	var scopes []string
	var renewed bool
	if err := re.Owner.QueryRow(t.Context(), `
		SELECT p.scopes, p.expires_at > now()+interval '6 days'
		  FROM agent_standing_grant g JOIN passport p ON p.id=g.passport_id
		 WHERE g.agent_spec='morning_brief'`).Scan(&scopes, &renewed); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(scopes, []string{"read"}) || renewed {
		t.Fatalf("the narrow passport holds %v and renewed=%t", scopes, renewed)
	}
}

// An admin ending a colleague's passport is a stop, not the colleague's answer.
func TestAPassportAnAdminEndedIsNotRenewed(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	seller, _ := re.aSeller(t)
	var passport string
	if err := re.Owner.QueryRow(t.Context(), `SELECT passport_id::text FROM agent_standing_grant WHERE agent_spec='morning_brief'`).Scan(&passport); err != nil {
		t.Fatal(err)
	}
	if status := re.Call(t, http.MethodDelete, "/v1/passports/"+passport, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("the admin's revoke returned %d", status)
	}
	if status := seller.Call(t, http.MethodPost, "/v1/auth/login", integration.AnyMap{"email": "seller@fable.test", "password": apptest.AdminPassword}, nil, nil); status != http.StatusOK {
		t.Fatalf("signing in returned %d", status)
	}
	re.wantRunning(t, "after an admin ended the brief's passport", "overnight_at_risk_sweep", "home_review")
	if grant := seller.myGrants(t)["morning_brief"]; grant.State != agentsapi.MyAgentGrantStateGranted || grant.StoppedAt == nil {
		t.Errorf("the brief reads as %+v, want stopped", grant)
	}
}
