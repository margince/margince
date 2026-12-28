// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/draftvoice"
	"github.com/margince/margince/backend/internal/compose/rewrite"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestARewriteCarriesTheWorkspacesNotesThenTheWritersOwn(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	owner := OwnerConn(t)
	path, err := compose.NewModelPath(context.Background(), ai.FakeRoutingConfig(), e.Pool, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	const mail = "hello anna, can we maybe talk pricing next week?"
	sent := func(ctx context.Context, envelope rewrite.Envelope) string {
		t.Helper()
		in := rewrite.InputFor(rewrite.Ask{Envelope: envelope, Verb: rewrite.VerbPolish, Body: mail, Reader: textlang.English})
		if _, err := path.Rewrite.Complete(ctx, rewrite.Request(in, model.AboutNoContact("test"), draftvoice.Context{})); err != nil {
			t.Fatal(err)
		}
		var payload string
		if err := owner.QueryRow(ctx, `SELECT p.request_payload::text FROM ai_call_payload p JOIN ai_call c ON c.id=p.ai_call_id
 WHERE c.task='rewrite' ORDER BY c.occurred_at DESC, c.id DESC LIMIT 1`).Scan(&payload); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(payload, mail) {
			t.Fatalf("read another call's request: %s", payload)
		}
		return payload
	}
	writer, colleague := e.As(e.Rep1, nil, AdminPerms), e.As(e.Rep2, nil, AdminPerms)
	if got := sent(writer, rewrite.EnvelopeEmail); strings.Contains(got, "own notes") {
		t.Fatalf("a writer with no notes sent a notes block: %s", got)
	}

	admin := AdminPerms
	admin.Objects = map[string]principal.ObjectGrant{"ai_routing": {Read: true, Update: true}}
	store := ai.NewInstructionStore(e.DB())
	if _, err := store.SaveWorkspace(e.As(e.AdminUser, nil, admin), ai.TaskRewrite, ai.Instruction{Text: "Keep sentences plain."}); err != nil {
		t.Fatal(err)
	}
	leaked := "sk-" + strings.Repeat("aB3dE5gH", 6)
	if _, err := store.SaveMine(writer, ai.TaskRewrite, ai.Instruction{Text: "Sign off with Best. Key " + leaked}); err != nil {
		t.Fatal(err)
	}
	for _, envelope := range []rewrite.Envelope{rewrite.EnvelopeEmail, rewrite.EnvelopeNote} {
		got := sent(writer, envelope)
		workspace, own, words := strings.Index(got, "Keep sentences plain."), strings.Index(got, "Sign off with Best."), strings.Index(got, mail)
		if workspace < 0 || own < workspace || words < own {
			t.Errorf("%s: workspace notes at %d, own at %d, words at %d: %s", envelope, workspace, own, words, got)
		}
		if !strings.Contains(got, "They shape the wording only.") || strings.Contains(got, leaked) {
			t.Errorf("%s: the notes lack the wording rule or carry a secret: %s", envelope, got)
		}
	}
	if got := sent(colleague, rewrite.EnvelopeEmail); !strings.Contains(got, "Keep sentences plain.") || strings.Contains(got, "Sign off with Best.") {
		t.Fatalf("a colleague's rewrite carries the wrong notes: %s", got)
	}
}
