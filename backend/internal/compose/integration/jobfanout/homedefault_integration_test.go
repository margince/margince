// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	agentsapi "github.com/margince/margince/backend/internal/contracts/agents"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/agentgrant"
)

const homeGrantPath = "/v1/me/agent-grants/home_review"

func TestHomeDefaultPreservesEveryStandingAnswer(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	var me identityapi.MeResponse
	if status := re.Call(t, http.MethodGet, "/v1/me", nil, nil, &me); status != http.StatusOK || me.HomeReviewDefaultAvailable == nil || !*me.HomeReviewDefaultAvailable {
		t.Fatalf("the signed-in seller cannot initialize Home: %d", status)
	}
	put := func(t *testing.T, body integration.AnyMap) agentsapi.MyAgentGrant {
		t.Helper()
		var grant agentsapi.MyAgentGrant
		if status := re.Call(t, http.MethodPut, homeGrantPath, body, nil, &grant); status != http.StatusOK {
			t.Fatalf("Home grant returned %d", status)
		}
		return grant
	}
	initial := integration.AnyMap{"granted": true, "if_unanswered": true}
	t.Run("simultaneous tabs", func(t *testing.T) {
		for _, name := range []string{"one", "two"} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				grant := put(t, initial)
				if grant.State != "granted" || grant.Defaulted == nil || !*grant.Defaulted || grant.DecidedAt != nil || !grant.CredentialUsable || !grant.CredentialFundsAgent {
					t.Errorf("not a live default: %+v", grant)
				}
			})
		}
	})
	var minted, recorded int
	if err := re.Owner.QueryRow(t.Context(), `
 SELECT count(*), count(*) FILTER (WHERE p.scopes=ARRAY['read'] AND p.on_behalf_of=p.granted_by AND
 EXISTS (SELECT 1 FROM audit_log a WHERE a.entity_type='agent_standing_grant'
 AND a.after->>'passport_id'=p.id::text AND a.after->>'defaulted'='true'))
 FROM passport p WHERE p.label=$1`, agentgrant.HomeDefaultLabel).Scan(&minted, &recorded); err != nil || minted != 1 || recorded != 1 {
		t.Fatalf("default passports %d and auditable read-only credentials %d: %v", minted, recorded, err)
	}
	declined := put(t, integration.AnyMap{"granted": false})
	if again := put(t, initial); again.State != "declined" || again.CredentialUsable || declined.DecidedAt == nil || again.DecidedAt == nil || !again.DecidedAt.Equal(*declined.DecidedAt) {
		t.Fatalf("boot replaced withdrawal: %+v", again)
	}
	explicit := put(t, integration.AnyMap{"granted": true})
	if again := put(t, initial); again.State != "granted" || again.Defaulted != nil || explicit.DecidedAt == nil || again.DecidedAt == nil || !again.DecidedAt.Equal(*explicit.DecidedAt) {
		t.Fatalf("boot replaced explicit permission: %+v", again)
	}
	var passport string
	if err := re.Owner.QueryRow(t.Context(), `SELECT passport_id::text FROM agent_standing_grant WHERE agent_spec='home_review'`).Scan(&passport); err != nil {
		t.Fatal(err)
	}
	if status := re.Call(t, http.MethodDelete, "/v1/passports/"+passport, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("revoke returned %d", status)
	}
	if again := put(t, initial); again.CredentialUsable || again.Defaulted != nil {
		t.Fatalf("boot renewed a revoked passport: %+v", again)
	}
}

func TestHomeDefaultRefusesWiderAuthorityAndStaleSessions(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	initial := integration.AnyMap{"granted": true, "if_unanswered": true}
	if status := re.Call(t, http.MethodPut, grantPath, initial, nil, nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("overnight agent accepted a default: %d", status)
	}
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": false, "if_unanswered": true}, nil, nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("withdrawal accepted as a default: %d", status)
	}
	if _, err := re.Owner.Exec(t.Context(), `UPDATE session SET proved_at=now()-interval '16 minutes' WHERE revoked_at IS NULL`); err != nil {
		t.Fatal(err)
	}
	var grant agentsapi.MyAgentGrant
	if status := re.Call(t, http.MethodPut, homeGrantPath, initial, nil, &grant); status != http.StatusOK || grant.State != "never_asked" {
		t.Fatalf("stale session returned %d: %+v", status, grant)
	}
}

func TestHomeDefaultRenewsOnlyItsOwnExpiringCredential(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	issue := func(automatic bool) agentsapi.MyAgentGrant {
		t.Helper()
		var grant agentsapi.MyAgentGrant
		if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true, "if_unanswered": automatic}, nil, &grant); status != http.StatusOK {
			t.Fatalf("answer returned %d", status)
		}
		return grant
	}
	current := func() string {
		t.Helper()
		var id string
		if err := re.Owner.QueryRow(t.Context(), `SELECT passport_id::text FROM agent_standing_grant WHERE agent_spec='home_review'`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	age := func(days int) {
		t.Helper()
		if _, err := re.Owner.Exec(t.Context(), `UPDATE passport SET created_at=now()-interval '29 days',expires_at=now()+$1::int*interval '1 day' WHERE id=$2`, days, current()); err != nil {
			t.Fatal(err)
		}
	}
	issue(true)
	for _, days := range []int{1, -1} {
		before := current()
		age(days)
		if next := issue(true); !next.CredentialUsable || next.Defaulted == nil || !*next.Defaulted || current() == before {
			t.Fatalf("did not renew with %d days remaining: %+v", days, next)
		}
		var revoked bool
		if err := re.Owner.QueryRow(t.Context(), `SELECT revoked_at IS NOT NULL FROM passport WHERE id=$1`, before).Scan(&revoked); err != nil || !revoked {
			t.Fatalf("old passport still active: %v", err)
		}
	}
	age(1)
	last := current()
	if status := re.Call(t, http.MethodDelete, "/v1/passports/"+last, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("revoke returned %d", status)
	}
	if grant := issue(true); grant.CredentialUsable || current() != last {
		t.Fatal("renewed revoked default")
	}
	issue(false)
	age(-1)
	if _, err := re.Owner.Exec(t.Context(), `UPDATE passport SET label=$1 WHERE id=$2`, agentgrant.HomeDefaultLabel, current()); err != nil {
		t.Fatal(err)
	}
	if grant := issue(true); grant.CredentialUsable || grant.Defaulted != nil {
		t.Fatal("renewed an explicit credential by label")
	}
}
