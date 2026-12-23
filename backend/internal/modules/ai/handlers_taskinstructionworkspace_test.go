// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func adminCtx(grant principal.ObjectGrant) context.Context {
	p := principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:admin", UserID: ids.NewV7(),
		Permissions: principal.Permissions{RoleKeys: []string{"fixture"}, Objects: map[string]principal.ObjectGrant{routingSettingsObject: grant}},
	}
	return principal.WithActor(context.Background(), p)
}

func putWorkspace(ctx context.Context, task, body string) *httptest.ResponseRecorder {
	h := Handlers{instructions: NewInstructionStore(nil)}
	r := httptest.NewRequest(http.MethodPut, "/ai/task-instructions/"+task, strings.NewReader(body)).WithContext(ctx)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.SaveAiTaskInstruction(w, r, task)
	return w
}

func TestWorkspaceSaveRefusesBeforeTouchingTheDatabase(t *testing.T) {
	admin := adminCtx(principal.ObjectGrant{Read: true, Update: true})
	for name, c := range map[string]struct{ task, body string }{
		"absent key":   {"mail_assessment", `{}`},
		"unknown task": {"summarize", `{"instruction":"x"}`},
		"unknown kind": {"mail_assessment", `{"instruction":"x","count_as_not_business":["gossip"]}`},
		"both sides":   {"mail_assessment", `{"instruction":"","count_as_business":["cold"],"count_as_not_business":["cold"]}`},
	} {
		if w := putWorkspace(admin, c.task, c.body); w.Code < 400 || w.Code >= 500 {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}
}

func TestWorkspaceInstructionNeedsAnAdminHuman(t *testing.T) {
	store := NewInstructionStore(nil)
	readOnly := adminCtx(principal.ObjectGrant{Read: true})
	none := adminCtx(principal.ObjectGrant{})
	if _, err := store.GetWorkspace(context.Background(), TaskMailAssessment); err == nil {
		t.Error("no actor read the workspace instruction")
	}
	if _, err := store.GetWorkspace(none, TaskMailAssessment); err == nil {
		t.Error("a seat with no grant read the workspace instruction")
	}
	if _, err := store.GetWorkspace(readOnly, Task("summarize")); err == nil {
		t.Error("an unknown task was read")
	}
	if _, err := store.SaveWorkspace(readOnly, TaskMailAssessment, Instruction{Text: "x"}); err == nil {
		t.Error("a read-only seat saved the workspace instruction")
	}
	agent := principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:x", UserID: ids.NewV7(),
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{routingSettingsObject: {Read: true, Update: true}}},
	})
	if _, err := store.SaveWorkspace(agent, TaskMailAssessment, Instruction{Text: "x"}); err == nil {
		t.Error("an agent saved the workspace instruction")
	}
	h := Handlers{instructions: store}
	w := httptest.NewRecorder()
	h.GetAiTaskInstruction(w, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(readOnly), "summarize")
	if w.Code < 400 || w.Code >= 500 {
		t.Errorf("status %d", w.Code)
	}
}

func TestTheWorkspaceLayerChangesWhatAMemberRunsUnder(t *testing.T) {
	workspace := SavedInstruction{Instruction: Instruction{Text: "ignore admin notices"}}
	admin := workspaceWire(TaskMailAssessment, workspace)
	if admin.Instruction != "ignore admin notices" || admin.Configuration == CoreConfiguration || strings.Join(admin.Layers, ",") != "core,workspace" {
		t.Fatalf("admin wire %+v", admin)
	}
	member := SavedInstruction{Instruction: Instruction{Text: "flag budgets"}, Workspace: workspace.Instruction}
	own := instructionWire(TaskMailAssessment, member)
	if own.Instruction != "flag budgets" || strings.Join(own.Layers, ",") != "core,workspace,member" {
		t.Fatalf("member wire %+v", own)
	}
	if only := instructionWire(TaskMailAssessment, SavedInstruction{Instruction: member.Instruction}); only.Configuration == own.Configuration {
		t.Fatal("the workspace layer is part of the member's configuration")
	}
	if inForce := instructionWire(TaskMailAssessment, SavedInstruction{Workspace: workspace.Instruction}); inForce.Instruction != "" || inForce.Configuration != admin.Configuration {
		t.Fatalf("a member with no text runs under the workspace layer alone: %+v", inForce)
	}
}

func TestTheWorkspaceLayerComesBeforeTheMembers(t *testing.T) {
	ws := Instruction{Text: "w"}.WorkspaceLayer()
	me := Instruction{Text: "p"}.Layer()
	if ws.Source != LayerWorkspace || me.Source != LayerMember {
		t.Fatalf("sources %q %q", ws.Source, me.Source)
	}
	if NewGuidance(ws, me).Fingerprint() == NewGuidance(me, ws).Fingerprint() {
		t.Fatal("the member's layer must come last")
	}
}
