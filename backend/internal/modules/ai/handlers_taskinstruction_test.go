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

func humanCtx(kind principal.PrincipalType) context.Context {
	user := ids.NewV7()
	return principal.WithActor(context.Background(), principal.Principal{Type: kind, ID: string(kind) + ":x", UserID: user})
}

func putInstruction(task, body string) *httptest.ResponseRecorder {
	h := Handlers{instructions: NewInstructionStore(nil)}
	r := httptest.NewRequest(http.MethodPut, "/me/ai-task-instructions/"+task, strings.NewReader(body)).WithContext(humanCtx(principal.PrincipalHuman))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.SaveMyAiTaskInstruction(w, r, task)
	return w
}

func TestSaveRefusesBeforeTouchingTheDatabase(t *testing.T) {
	for name, c := range map[string]struct{ task, body string }{
		"absent key":   {"mail_assessment", `{}`},
		"null text":    {"mail_assessment", `{"instruction":null}`},
		"unknown task": {"summarize", `{"instruction":"x"}`},
		"unknown kind": {"mail_assessment", `{"instruction":"x","count_as_business":["gossip"]}`},
		"too long":     {"mail_assessment", `{"instruction":"` + strings.Repeat("a", InstructionMaxRunes+1) + `"}`},
	} {
		if w := putInstruction(c.task, c.body); w.Code < 400 || w.Code >= 500 {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}
}

func TestReadRefusesWhoIsNotAHumanOrTheTaskIsUnknown(t *testing.T) {
	store := NewInstructionStore(nil)
	if _, err := store.GetMine(context.Background(), TaskMailAssessment); err == nil {
		t.Error("no actor read an instruction")
	}
	if _, err := store.GetMine(humanCtx(principal.PrincipalAgent), TaskMailAssessment); err == nil {
		t.Error("an agent read an instruction")
	}
	if _, err := store.GetMine(humanCtx(principal.PrincipalHuman), Task("summarize")); err == nil {
		t.Error("an unknown task was read")
	}
	if _, err := store.SaveMine(humanCtx(principal.PrincipalAgent), TaskMailAssessment, Instruction{Text: "x"}); err == nil {
		t.Error("an agent saved an instruction")
	}
	if _, err := store.Layers(context.Background(), TaskMailAssessment); err == nil {
		t.Error("layers were read without standing")
	}
	h := Handlers{instructions: store}
	w := httptest.NewRecorder()
	h.GetMyAiTaskInstruction(w, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(humanCtx(principal.PrincipalHuman)), "summarize")
	if w.Code < 400 || w.Code >= 500 {
		t.Errorf("status %d", w.Code)
	}
}

func TestTheWireNamesTheConfigurationInUse(t *testing.T) {
	core := instructionWire(TaskMailAssessment, SavedInstruction{})
	if core.Configuration != CoreConfiguration || len(core.CountAsBusiness) != 0 || core.CountAsBusiness == nil {
		t.Fatalf("core wire %+v", core)
	}
	var saved SavedInstruction
	saved.Instruction = Instruction{Text: "flag budgets", CountAsBusiness: []string{"cold"}}
	own := instructionWire(TaskMailAssessment, saved)
	if own.Configuration == CoreConfiguration || own.Instruction != "flag budgets" || len(own.Layers) != 2 {
		t.Fatalf("own wire %+v", own)
	}
	if sameInstruction(Instruction{}, Instruction{Text: "x"}) || !sameInstruction(Instruction{Text: "x"}, Instruction{Text: "x"}) {
		t.Fatal("sameInstruction follows the content")
	}
}
