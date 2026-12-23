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
	in, ok := decodeInstruction(w, r)
	if !ok {
		return
	}
	saved, err := h.instructions.SaveMine(r.Context(), Task(task), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, instructionWire(Task(task), saved))
}

// GetAiTaskInstruction implements GET /ai/task-instructions/{task}.
func (h Handlers) GetAiTaskInstruction(w http.ResponseWriter, r *http.Request, task string) {
	saved, err := h.instructions.GetWorkspace(r.Context(), Task(task))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, workspaceWire(Task(task), saved))
}

// SaveAiTaskInstruction implements PUT /ai/task-instructions/{task}.
func (h Handlers) SaveAiTaskInstruction(w http.ResponseWriter, r *http.Request, task string) {
	in, ok := decodeInstruction(w, r)
	if !ok {
		return
	}
	saved, err := h.instructions.SaveWorkspace(r.Context(), Task(task), in)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, workspaceWire(Task(task), saved))
}

// decodeInstruction reads the one body both save routes take, and refuses a
// body that does not send the text, so a clear is always spelled out.
func decodeInstruction(w http.ResponseWriter, r *http.Request) (Instruction, bool) {
	var body crmcontracts.SaveMyAiTaskInstructionRequest
	if !httperr.Decode(w, r, &body) {
		return Instruction{}, false
	}
	if err := httperr.RequireSent(r, "instruction", "send the notes, empty to clear them"); err != nil {
		httperr.Write(w, r, err)
		return Instruction{}, false
	}
	if raw, _ := httperr.PresentField(r, "instruction"); raw == nil {
		httperr.Write(w, r, httperr.Validation("instruction", "required", "send the notes, empty to clear them"))
		return Instruction{}, false
	}
	in := Instruction{Text: body.Instruction}
	if body.CountAsBusiness != nil {
		in.CountAsBusiness = *body.CountAsBusiness
	}
	if body.CountAsNotBusiness != nil {
		in.CountAsNotBusiness = *body.CountAsNotBusiness
	}
	return in, true
}

// instructionWire is what a member sees: their own text and the configuration
// they run under, which the workspace layer changes without being shown.
func instructionWire(task Task, s SavedInstruction) crmcontracts.MyAiTaskInstruction {
	return wireOf(task, s, NewGuidance(s.Workspace.WorkspaceLayer(), s.Layer()))
}

// workspaceWire is what an admin sees: the workspace's text and the
// configuration it makes on its own.
func workspaceWire(task Task, s SavedInstruction) crmcontracts.MyAiTaskInstruction {
	return wireOf(task, s, NewGuidance(s.Instruction.WorkspaceLayer()))
}

func wireOf(task Task, s SavedInstruction, g *Guidance) crmcontracts.MyAiTaskInstruction {
	return crmcontracts.MyAiTaskInstruction{
		Task: string(task), Instruction: s.Text,
		CountAsBusiness: nonNil(s.CountAsBusiness), CountAsNotBusiness: nonNil(s.CountAsNotBusiness),
		Configuration: g.Fingerprint(), Layers: g.Sources(), UpdatedAt: s.UpdatedAt,
	}
}
