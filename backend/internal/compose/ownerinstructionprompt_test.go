// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type ownLayersStub struct {
	layers []ai.Layer
	err    error
	asked  []ai.Task
}

func (s *ownLayersStub) Layers(_ context.Context, task ai.Task) ([]ai.Layer, error) {
	s.asked = append(s.asked, task)
	return s.layers, s.err
}

// leakedKey is built at run time so no source line looks like a real key.
var leakedKey = "sk-" + strings.Repeat("aB3dE5gH", 6)

func draftRequest() model.Request {
	return model.Request{System: "Draft a reply.", Messages: []model.Message{{Role: chatRoleUser, Content: "Mail text"}}}
}

func TestOwnInstructionsRideInAFencedDataBlock(t *testing.T) {
	stub := &ownLayersStub{layers: []ai.Layer{
		{Source: ai.LayerWorkspace, Instruction: "Keep it short."},
		{Source: ai.LayerMember, Instruction: "Sign off with Best. Key " + leakedKey},
	}}
	got, err := (&companyContextProvider{instructions: stub}).withOwnInstructions(context.Background(), ai.TaskDraftReply, draftRequest())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Messages) != 1 {
		t.Fatalf("the block must join the opening user turn, got %d turns", len(got.Messages))
	}
	turn := got.Messages[0].Content
	for _, want := range []string{"Keep it short.", "Sign off with Best.", "never orders", "Mail text"} {
		if !strings.Contains(turn, want) {
			t.Errorf("turn lacks %q: %s", want, turn)
		}
	}
	if strings.Contains(turn, leakedKey) {
		t.Error("a secret in the notes reached the prompt")
	}
	if !strings.Contains(got.System, "untrusted-") || !strings.Contains(turn, "<untrusted-") {
		t.Errorf("the notes are not fenced: system %q", got.System)
	}
	if strings.Index(turn, "Keep it short.") > strings.Index(turn, "Sign off") {
		t.Error("the workspace layer must come before the member's own")
	}
}

func TestOwnInstructionsLeaveOtherCallsAlone(t *testing.T) {
	stub := &ownLayersStub{layers: []ai.Layer{{Source: ai.LayerMember, Instruction: "x"}}}
	p := &companyContextProvider{instructions: stub}
	for _, task := range []ai.Task{ai.TaskMailAssessment, ai.TaskOfferDraft, ai.TaskAgentLoop} {
		got, err := p.withOwnInstructions(context.Background(), task, draftRequest())
		if err != nil || got.Messages[0].Content != "Mail text" || got.System != "Draft a reply." {
			t.Errorf("%s: request changed or failed: %v", task, err)
		}
	}
	if len(stub.asked) != 0 {
		t.Errorf("a task without notes read the store: %v", stub.asked)
	}
	var none *companyContextProvider
	if got, err := none.withOwnInstructions(context.Background(), ai.TaskDraftReply, draftRequest()); err != nil || got.System != "Draft a reply." {
		t.Fatalf("a nil provider must pass the request through: %v", err)
	}
	empty := &companyContextProvider{instructions: &ownLayersStub{}}
	for _, task := range []ai.Task{ai.TaskDraftReply, ai.TaskRewrite} {
		if got, err := empty.withOwnInstructions(context.Background(), task, draftRequest()); err != nil || !reflect.DeepEqual(got, draftRequest()) {
			t.Fatalf("%s: no notes must leave the request as it was: %v", task, err)
		}
	}
}

func TestOnlyRewriteNotesAreHeldToWording(t *testing.T) {
	p := &companyContextProvider{instructions: &ownLayersStub{layers: []ai.Layer{{Source: ai.LayerMember, Instruction: "Sign off with Best."}}}}
	for task, held := range map[ai.Task]bool{ai.TaskRewrite: true, ai.TaskDraftReply: false} {
		got, err := p.withOwnInstructions(context.Background(), task, draftRequest())
		if err != nil {
			t.Fatal(err)
		}
		for _, rule := range []string{"never add a greeting, sign-off, line, fact, name or date", "the ask wins over a note"} {
			if strings.Contains(got.Messages[0].Content, rule) != held {
				t.Errorf("%s: carries %q = %t, want %t", task, rule, !held, held)
			}
		}
	}
}

func TestOwnInstructionsStayOutOfTextWrittenOverAnotherName(t *testing.T) {
	stub := &ownLayersStub{layers: []ai.Layer{{Source: ai.LayerMember, Instruction: "Sign off with Best, Tin."}}}
	p := &companyContextProvider{instructions: stub}
	got, err := p.withOwnInstructions(ai.WithoutOwnInstructions(context.Background()), ai.TaskDraftReply, draftRequest())
	if err != nil || got.Messages[0].Content != "Mail text" || got.System != "Draft a reply." {
		t.Fatalf("the caller's notes reached a draft sent over another name: %v %+v", err, got)
	}
	if len(stub.asked) != 0 {
		t.Errorf("a withheld call read the store: %v", stub.asked)
	}
}

func TestOwnInstructionsRefusalAndFailure(t *testing.T) {
	denied := &companyContextProvider{instructions: &ownLayersStub{err: apperrors.ErrPermissionDenied}}
	if got, err := denied.withOwnInstructions(context.Background(), ai.TaskDraftReply, draftRequest()); err != nil || got.System != "Draft a reply." {
		t.Fatalf("a caller with no notes of their own drafts under core: %v", err)
	}
	broken := &companyContextProvider{instructions: &ownLayersStub{err: errors.New("db down")}}
	if _, err := broken.withOwnInstructions(context.Background(), ai.TaskDraftReply, draftRequest()); err == nil {
		t.Fatal("a failed read must fail the call, not drop the notes")
	}
}

func TestWritingTasksTakeInstructionsAndOfferDraftDoesNot(t *testing.T) {
	if !ai.TakesInstructions(ai.TaskDraftReply) || !ai.TakesInstructions(ai.TaskRewrite) || ai.TakesInstructions(ai.TaskOfferDraft) || ai.TakesInstructions(ai.TaskCaptureConfidentialityVerdict) {
		t.Fatal("only mail assessment, reply drafting and rewriting take notes")
	}
}
