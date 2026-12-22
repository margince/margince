// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"net/http"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// GetMyAiTaskInstruction implements GET /me/ai-task-instructions/{task}.
func (h Handlers) GetMyAiTaskInstruction(w http.ResponseWriter, r *http.Request, task string) {
	saved, err := h.instructions.GetMine(r.Context(), Task(task))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, instructionWire(Task(task), saved))
}

// SaveMyAiTaskInstruction implements PUT /me/ai-task-instructions/{task}.
func (h Handlers) SaveMyAiTaskInstruction(w http.ResponseWriter, r *http.Request, task string) {
	var body crmcontracts.SaveMyAiTaskInstructionRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	if err := httperr.RequireSent(r, "instruction", "send the notes, empty to clear them"); err != nil {
		httperr.Write(w, r, err)
		return
	}
	if raw, _ := httperr.PresentField(r, "instruction"); raw == nil {
		httperr.Write(w, r, httperr.Validation("instruction", "required", "send the notes, empty to clear them"))
		return
	}
	in := Instruction{Text: body.Instruction}
	if body.CountAsBusiness != nil {
		in.CountAsBusiness = *body.CountAsBusiness
	}
	if body.CountAsNotBusiness != nil {
		in.CountAsNotBusiness = *body.CountAsNotBusiness
	}
	saved, err := h.instructions.SaveMine(r.Context(), Task(task), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, instructionWire(Task(task), saved))
}

func instructionWire(task Task, s SavedInstruction) crmcontracts.MyAiTaskInstruction {
	g := NewGuidance(s.Layer())
	return crmcontracts.MyAiTaskInstruction{
		Task: string(task), Instruction: s.Text,
		CountAsBusiness: nonNil(s.CountAsBusiness), CountAsNotBusiness: nonNil(s.CountAsNotBusiness),
		Configuration: g.Fingerprint(), Layers: g.Sources(), UpdatedAt: s.UpdatedAt,
	}
}
