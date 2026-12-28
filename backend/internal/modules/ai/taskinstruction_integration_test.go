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
	"github.com/margince/margince/backend/internal/shared/kernel/values"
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

func TestTheWorkspaceLayerReachesEveryMemberBeforeTheirOwn(t *testing.T) {
	t.Parallel()
	env := setupRateStore(t)
	ws, base := env.seedWorkspace(context.Background(), t)
	store := NewInstructionStore(env.dbFor(ws))
	seed := (&sendOutcomeEnv{owner: env.owner})
	alice, bob := seed.seedUser(t, "alice"), seed.seedUser(t, "bob")
	a := principal.WithCorrelationID(memberCtx(base, alice, principal.PrincipalHuman), ids.NewV7())
	b := principal.WithCorrelationID(memberCtx(base, bob, principal.PrincipalHuman), ids.NewV7())

	admin := principal.WithCorrelationID(principal.WithActor(base, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:admin", UserID: alice,
		Permissions: principal.Permissions{RoleKeys: []string{"fixture"}, Objects: map[string]principal.ObjectGrant{routingSettingsObject: {Read: true, Update: true}}},
	}), ids.NewV7())
	if _, err := store.SaveWorkspace(a, TaskMailAssessment, Instruction{Text: "x"}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a member without the grant saved the workspace layer: %v", err)
	}
	saved, err := store.SaveWorkspace(admin, TaskMailAssessment, Instruction{Text: " ignore admin notices ", CountAsNotBusiness: []string{"notification"}})
	if err != nil || saved.Text != "ignore admin notices" || saved.UpdatedAt == nil {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	if got, err := store.GetWorkspace(admin, TaskMailAssessment); err != nil || got.Text != saved.Text {
		t.Fatalf("read back %+v, %v", got, err)
	}

	// Everyone now runs under the workspace layer, and a member's own words come after it.
	onlyWorkspace, err := store.Fingerprint(b, TaskMailAssessment)
	if err != nil || onlyWorkspace == CoreConfiguration {
		t.Fatalf("a colleague with no text of their own runs under %q, %v", onlyWorkspace, err)
	}
	if _, err := store.SaveMine(a, TaskMailAssessment, Instruction{Text: "flag budgets"}); err != nil {
		t.Fatal(err)
	}
	layers, err := store.Layers(a, TaskMailAssessment)
	if err != nil || len(layers) != 2 || layers[0].Source != LayerWorkspace || layers[1].Source != LayerMember {
		t.Fatalf("layers %+v, %v", layers, err)
	}
	if mine, err := store.Fingerprint(a, TaskMailAssessment); err != nil || mine == onlyWorkspace {
		t.Fatalf("two readers with different instructions share %q, %v", mine, err)
	}
	if own, err := store.GetMine(a, TaskMailAssessment); err != nil || own.Text != "flag budgets" || own.Workspace.Text != saved.Text {
		t.Fatalf("a member reads %+v, %v", own, err)
	}

	if again, err := store.SaveWorkspace(admin, TaskMailAssessment, Instruction{Text: "ignore admin notices", CountAsNotBusiness: []string{"notification"}}); err != nil || !again.UpdatedAt.Equal(*saved.UpdatedAt) {
		t.Fatalf("an unchanged save moved the row: %+v, %v", again, err)
	}
	if _, err := store.SaveWorkspace(admin, TaskMailAssessment, Instruction{}); err != nil {
		t.Fatal(err)
	}
	if cleared, err := store.Fingerprint(b, TaskMailAssessment); err != nil || cleared != CoreConfiguration {
		t.Fatalf("after clearing: %q, %v", cleared, err)
	}
	var audits int
	if err := env.owner.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity_type = 'ai_task_instruction'`).Scan(&audits); err != nil || audits != 2 {
		t.Fatalf("audit rows %d, %v", audits, err)
	}
}

func TestWritingTasksTakeTextAloneAndNeedNoMailGrant(t *testing.T) {
	t.Parallel()
	for _, task := range []Task{TaskDraftReply, TaskRewrite} {
		t.Run(string(task), func(t *testing.T) {
			t.Parallel()
			env := setupRateStore(t)
			ws, base := env.seedWorkspace(context.Background(), t)
			store := NewInstructionStore(env.dbFor(ws))
			alice := (&sendOutcomeEnv{owner: env.owner}).seedUser(t, "alice")
			a := principal.WithCorrelationID(memberCtx(base, alice, principal.PrincipalHuman), ids.NewV7())
			admin := principal.WithCorrelationID(principal.WithActor(base, principal.Principal{
				Type: principal.PrincipalHuman, ID: "human:admin", UserID: alice,
				Permissions: principal.Permissions{RoleKeys: []string{"fixture"}, Objects: map[string]principal.ObjectGrant{routingSettingsObject: {Read: true, Update: true}}},
			}), ids.NewV7())

			withKinds := Instruction{Text: "x", CountAsBusiness: []string{"cold"}}
			var refused *values.ParseError
			if _, err := store.SaveMine(a, task, withKinds); !errors.As(err, &refused) || refused.Code != "text_only" {
				t.Fatalf("a member saved kinds of mail: %v", err)
			}
			if _, err := store.SaveWorkspace(admin, task, withKinds); !errors.As(err, &refused) || refused.Code != "text_only" {
				t.Fatalf("the workspace saved kinds of mail: %v", err)
			}
			if _, err := store.SaveMine(a, task, Instruction{Text: " sign off with Best "}); err != nil {
				t.Fatal(err)
			}
			// A member who may not read mail still writes under their own notes.
			noMail := principal.WithActor(base, principal.Principal{
				Type: principal.PrincipalHuman, ID: "human:nomail", UserID: alice,
				Permissions: principal.Permissions{RoleKeys: []string{"fixture"}},
			})
			layers, err := store.Layers(noMail, task)
			if err != nil || len(layers) != 1 || layers[0].Instruction != "sign off with Best" {
				t.Fatalf("layers %+v, %v", layers, err)
			}
			if _, err := store.Layers(noMail, TaskMailAssessment); !errors.Is(err, apperrors.ErrPermissionDenied) {
				t.Fatalf("mail layers without the mail grant: %v", err)
			}
		})
	}
}

func TestAConnectedAssistantUsesDraftNotesOnlyForItsMember(t *testing.T) {
	t.Parallel()
	env := setupRateStore(t)
	ws, base := env.seedWorkspace(context.Background(), t)
	store := NewInstructionStore(env.dbFor(ws))
	alice := (&sendOutcomeEnv{owner: env.owner}).seedUser(t, "alice")
	a := principal.WithCorrelationID(memberCtx(base, alice, principal.PrincipalHuman), ids.NewV7())
	if _, err := store.SaveMine(a, TaskDraftReply, Instruction{Text: "sign off with Best"}); err != nil {
		t.Fatal(err)
	}
	bob := (&sendOutcomeEnv{owner: env.owner}).seedUser(t, "bob")
	agent := principal.Principal{Type: principal.PrincipalAgent, ID: "agent:drafts", UserID: bob, OnBehalfOf: alice, PassportID: ids.NewV7(), Permissions: principal.Permissions{RoleKeys: []string{"fixture"}, Objects: map[string]principal.ObjectGrant{"activity": {Read: true}}}}
	connected := principal.WithActor(base, agent)
	if _, err := store.SaveMine(connected, TaskDraftReply, Instruction{}); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("agent clear: %v", err)
	}
	if _, err := store.GetMine(connected, TaskDraftReply); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("human route: %v", err)
	}
	if _, err := store.Layers(connected, TaskMailAssessment); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("mail rules: %v", err)
	}
	if notes, err := store.Layers(connected, TaskDraftReply); err != nil || len(notes) != 1 || notes[0].Instruction != "sign off with Best" {
		t.Fatalf("passport layers: %+v %v", notes, err)
	}
	agent.PassportID = ids.Nil
	if _, err := store.Layers(principal.WithActor(base, agent), TaskDraftReply); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("missing passport: %v", err)
	}
}
