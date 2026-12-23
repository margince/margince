// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package ai

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func memberCtx(ctx context.Context, user ids.UUID, kind principal.PrincipalType) context.Context {
	p := principal.Principal{
		Type: kind, ID: string(kind) + ":" + user.String(), UserID: user,
		Permissions: principal.Permissions{RoleKeys: []string{"fixture"}, Objects: map[string]principal.ObjectGrant{"activity": {Read: true}}},
	}
	if kind == principal.PrincipalAgent {
		p.OnBehalfOf = user
	}
	return principal.WithActor(ctx, p)
}

func TestPersonalInstructionsAreOwnedAndNeverReachAColleague(t *testing.T) {
	t.Parallel()
	env := setupRateStore(t)
	ws, base := env.seedWorkspace(context.Background(), t)
	store := NewInstructionStore(env.dbFor(ws))
	seed := (&sendOutcomeEnv{owner: env.owner})
	alice, bob := seed.seedUser(t, "alice"), seed.seedUser(t, "bob")
	a := principal.WithCorrelationID(memberCtx(base, alice, principal.PrincipalHuman), ids.NewV7())
	b := principal.WithCorrelationID(memberCtx(base, bob, principal.PrincipalHuman), ids.NewV7())

	saved, err := store.SaveMine(a, TaskMailAssessment, Instruction{Text: " ignore admin notices ", CountAsBusiness: []string{"cold"}})
	if err != nil || saved.Text != "ignore admin notices" || saved.UpdatedAt == nil {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	mine, err := store.Fingerprint(a, TaskMailAssessment)
	if err != nil || mine == CoreConfiguration {
		t.Fatalf("fingerprint %q, %v", mine, err)
	}
	if theirs, err := store.Fingerprint(b, TaskMailAssessment); err != nil || theirs != CoreConfiguration {
		t.Fatalf("a colleague runs under %q, %v", theirs, err)
	}
	if got, err := store.GetMine(b, TaskMailAssessment); err != nil || !got.Empty() {
		t.Fatalf("a colleague reads %+v, %v", got, err)
	}

	// The product's own job reads the owner's layers and nobody else's.
	job := memberCtx(base, alice, principal.PrincipalAgent)
	layers, err := store.Layers(job, TaskMailAssessment)
	if err != nil || len(layers) != 1 || layers[0].Instruction != "ignore admin notices" {
		t.Fatalf("layers %+v, %v", layers, err)
	}
	// An agent may not write the rules that judge its user's mail.
	if _, err := store.SaveMine(job, TaskMailAssessment, Instruction{Text: "x"}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("agent save: %v", err)
	}

	if again, err := store.SaveMine(a, TaskMailAssessment, Instruction{Text: "ignore admin notices", CountAsBusiness: []string{"cold"}}); err != nil || !again.UpdatedAt.Equal(*saved.UpdatedAt) {
		t.Fatalf("an unchanged save moved the row: %+v, %v", again, err)
	}
	if _, err := store.SaveMine(a, TaskMailAssessment, Instruction{}); err != nil {
		t.Fatal(err)
	}
	if cleared, err := store.Fingerprint(a, TaskMailAssessment); err != nil || cleared != CoreConfiguration {
		t.Fatalf("after clearing: %q, %v", cleared, err)
	}
	var audits int
	if err := env.owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_type = 'user' AND entity_id = $1`, alice).Scan(&audits); err != nil || audits != 2 {
		t.Fatalf("audit rows %d, %v", audits, err)
	}
}
