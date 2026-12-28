// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// GetWorkspace answers the workspace's own instruction for a task, empty when
// none is saved. Only a signed-in admin of the AI settings reads it. The layer
// reaches the model for every member, so its writer decides how mail is judged.
func (s *InstructionStore) GetWorkspace(ctx context.Context, task Task) (SavedInstruction, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return SavedInstruction{}, err
	}
	if err := auth.Require(ctx, routingSettingsObject, principal.ActionRead); err != nil {
		return SavedInstruction{}, err
	}
	if err := checkMemberTask(task); err != nil {
		return SavedInstruction{}, err
	}
	var out SavedInstruction
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = readWorkspaceTx(ctx, tx, task)
		return err
	})
	if err != nil {
		return SavedInstruction{}, fmt.Errorf("ai: reading the workspace task instruction: %w", err)
	}
	return out, nil
}

// SaveWorkspace replaces the workspace's instruction for a task, or clears it
// when it says nothing. Only a signed-in admin may: an agent must not write the
// standing rules that judge every member's mail. A save that changes nothing
// writes nothing.
func (s *InstructionStore) SaveWorkspace(ctx context.Context, task Task, in Instruction) (SavedInstruction, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return SavedInstruction{}, err
	}
	if err := auth.Require(ctx, routingSettingsObject, principal.ActionUpdate); err != nil {
		return SavedInstruction{}, err
	}
	if err := checkMemberTask(task); err != nil {
		return SavedInstruction{}, err
	}
	in, err := in.checkedFor(task)
	if err != nil {
		return SavedInstruction{}, err
	}
	var out SavedInstruction
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "workspace:"+string(task)); err != nil {
			return err
		}
		before, err := readWorkspaceTx(ctx, tx, task)
		if err != nil {
			return err
		}
		if sameInstruction(before.Instruction, in) {
			out = before
			return nil
		}
		if err := writeWorkspaceTx(ctx, tx, task, in); err != nil {
			return err
		}
		if out, err = readWorkspaceTx(ctx, tx, task); err != nil {
			return err
		}
		return auditWorkspaceInstruction(ctx, tx, task, before.Instruction, in)
	})
	if err != nil {
		return SavedInstruction{}, fmt.Errorf("ai: saving the workspace task instruction: %w", err)
	}
	return out, nil
}

func writeWorkspaceTx(ctx context.Context, tx pgx.Tx, task Task, in Instruction) error {
	if in.Empty() {
		_, err := tx.Exec(ctx, `DELETE FROM ai_workspace_instruction WHERE task = $1`, string(task))
		return err
	}
	kinds, err := json.Marshal(storedKinds{Business: nonNil(in.CountAsBusiness), NotBusiness: nonNil(in.CountAsNotBusiness)})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO ai_workspace_instruction (task, instruction, kinds) VALUES ($1, $2, $3)
 ON CONFLICT (task) DO UPDATE SET instruction = EXCLUDED.instruction, kinds = EXCLUDED.kinds, updated_at = now()`,
		string(task), in.Text, kinds)
	return err
}

// auditWorkspaceInstruction records who changed what and when, against the
// installation. The images hold the configuration fingerprint and never the text.
func auditWorkspaceInstruction(ctx context.Context, tx pgx.Tx, task Task, before, after Instruction) error {
	installation, err := storekit.Workspace(ctx, tx)
	if err != nil {
		return err
	}
	field := string(task) + "_workspace_configuration"
	_, err = storekit.Audit(ctx, tx, "update", "ai_task_instruction", installation,
		map[string]string{field: NewGuidance(before.WorkspaceLayer()).Fingerprint()},
		map[string]string{field: NewGuidance(after.WorkspaceLayer()).Fingerprint()})
	return err
}
