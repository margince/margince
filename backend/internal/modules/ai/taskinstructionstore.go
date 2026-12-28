// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// InstructionStore keeps each member's own decision instructions. Every entry
// point reads the member off the signed-in principal: no argument names whose
// instructions are meant, so none can reach a colleague's.
type InstructionStore struct{ db *database.DB }

// NewInstructionStore binds the store to the installation's database.
func NewInstructionStore(db *database.DB) *InstructionStore { return &InstructionStore{db: db} }

// SavedInstruction is a stored instruction and when it last changed. For a
// member it also holds the workspace instruction in force beside it. That one
// only names the configuration the member runs under and is never shown.
type SavedInstruction struct {
	Instruction
	UpdatedAt *time.Time
	Workspace Instruction
}

// memberTasks are the tasks a member may add instructions to. A task joins only
// with its own prompt placement, where the text reaches the model as data.
// Mail assessment also takes kinds of mail. Reply drafting and rewriting take text
// alone, because words in the member's own voice decide no access or privacy.
var memberTasks = map[Task]bool{TaskMailAssessment: true, TaskDraftReply: true, TaskRewrite: true}

// TakesInstructions says whether a member may add instructions to a task.
func TakesInstructions(task Task) bool { return memberTasks[task] }

type ownInstructionsWithheld struct{}

// WithoutOwnInstructions marks a call whose text goes out under someone else's
// name. The caller's notes describe the caller's own voice, so they stay out.
func WithoutOwnInstructions(ctx context.Context) context.Context {
	return context.WithValue(ctx, ownInstructionsWithheld{}, true)
}

// OwnInstructionsWithheld reports whether WithoutOwnInstructions marked ctx.
func OwnInstructionsWithheld(ctx context.Context) bool {
	withheld, _ := ctx.Value(ownInstructionsWithheld{}).(bool)
	return withheld
}

type storedKinds struct {
	Business    []string `json:"business"`
	NotBusiness []string `json:"not_business"`
}

func checkMemberTask(task Task) error {
	if !memberTasks[task] {
		return &values.ParseError{Field: "task", Code: codeUnknown, Message: "this task takes no added instructions"}
	}
	return nil
}

// checkedFor is Checked for one task: only the mail decision knows kinds of mail.
func (i Instruction) checkedFor(task Task) (Instruction, error) {
	i, err := i.Checked()
	if err == nil && task != TaskMailAssessment && len(i.CountAsBusiness)+len(i.CountAsNotBusiness) > 0 {
		return Instruction{}, &values.ParseError{Field: "count_as_business", Code: "text_only", Message: "this task takes text only"}
	}
	return i, err
}

// ownReader is the member whose mail is being judged: a signed-in human, or the
// product's own job acting for that one colleague.
func ownReader(ctx context.Context) (ids.UUID, error) {
	a, ok := principal.Actor(ctx)
	if !ok || a.UserID.IsZero() || (a.Type != principal.PrincipalHuman && !a.ProductAgentForItsUser()) {
		return ids.Nil, apperrors.ErrPermissionDenied
	}
	return a.UserID, nil
}

// Layers answers the layers above core for the caller's own mail: the workspace
// layer, then the member's, so the member's words come last and win. For mail it
// needs the same standing the assessment itself needs, so no one reads it who
// may not read the mail.
func (s *InstructionStore) Layers(ctx context.Context, task Task) ([]Layer, error) {
	if task == TaskMailAssessment {
		if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
			return nil, err
		}
	}
	saved, err := s.read(ctx, task)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc([]Layer{saved.Workspace.WorkspaceLayer(), saved.Layer()}, func(l Layer) bool { return l.empty() }), nil
}

// GetMine answers the caller's own saved instruction, empty when they saved none.
func (s *InstructionStore) GetMine(ctx context.Context, task Task) (SavedInstruction, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return SavedInstruction{}, err
	}
	return s.read(ctx, task)
}

func (s *InstructionStore) read(ctx context.Context, task Task) (SavedInstruction, error) {
	if err := checkMemberTask(task); err != nil {
		return SavedInstruction{}, err
	}
	user, err := ownReader(ctx)
	if actor, ok := principal.Actor(ctx); ok && task == TaskDraftReply && actor.ActsAsItsUser() {
		user, err = actor.OnBehalfOf, nil
	}
	if err != nil {
		return SavedInstruction{}, err
	}
	var out SavedInstruction
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		out, err = readInstructionTx(ctx, tx, user, task)
		return err
	})
	if err != nil {
		return SavedInstruction{}, fmt.Errorf("ai: reading the caller's task instruction: %w", err)
	}
	return out, nil
}

func readInstructionTx(ctx context.Context, tx pgx.Tx, user ids.UUID, task Task) (SavedInstruction, error) {
	out, err := scanInstruction(tx.QueryRow(ctx, `SELECT instruction, kinds, updated_at FROM ai_task_instruction WHERE user_id = $1 AND task = $2`, user, string(task)))
	if err != nil {
		return SavedInstruction{}, err
	}
	workspace, err := readWorkspaceTx(ctx, tx, task)
	out.Workspace = workspace.Instruction
	return out, err
}

func readWorkspaceTx(ctx context.Context, tx pgx.Tx, task Task) (SavedInstruction, error) {
	return scanInstruction(tx.QueryRow(ctx, `SELECT instruction, kinds, updated_at FROM ai_workspace_instruction WHERE task = $1`, string(task)))
}

// scanInstruction reads one stored row, and answers an empty instruction when there is none.
func scanInstruction(row pgx.Row) (SavedInstruction, error) {
	var out SavedInstruction
	var raw []byte
	var at time.Time
	err := row.Scan(&out.Text, &raw, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return SavedInstruction{}, nil
	}
	if err != nil {
		return SavedInstruction{}, err
	}
	var kinds storedKinds
	if err := json.Unmarshal(raw, &kinds); err != nil {
		return SavedInstruction{}, fmt.Errorf("decode stored kinds: %w", err)
	}
	out.CountAsBusiness, out.CountAsNotBusiness, out.UpdatedAt = kinds.Business, kinds.NotBusiness, &at
	return out, nil
}

// SaveMine replaces the caller's own instruction, or clears it when it says
// nothing. Only a signed-in human may: an agent must not write the standing
// rules that judge its user's mail. A save that changes nothing writes nothing.
func (s *InstructionStore) SaveMine(ctx context.Context, task Task, in Instruction) (SavedInstruction, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return SavedInstruction{}, err
	}
	if err := checkMemberTask(task); err != nil {
		return SavedInstruction{}, err
	}
	in, err := in.checkedFor(task)
	if err != nil {
		return SavedInstruction{}, err
	}
	user, err := ownReader(ctx)
	if err != nil {
		return SavedInstruction{}, err
	}
	var out SavedInstruction
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		// One save per member and task at a time, so the no-op check and audit see the true previous state.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, user.String()+":"+string(task)); err != nil {
			return err
		}
		before, err := readInstructionTx(ctx, tx, user, task)
		if err != nil {
			return err
		}
		if sameInstruction(before.Instruction, in) {
			out = before
			return nil
		}
		if err := writeInstructionTx(ctx, tx, user, task, in); err != nil {
			return err
		}
		out, err = readInstructionTx(ctx, tx, user, task)
		if err != nil {
			return err
		}
		return auditInstruction(ctx, tx, user, task, before.Instruction, in)
	})
	if err != nil {
		return SavedInstruction{}, fmt.Errorf("ai: saving the caller's task instruction: %w", err)
	}
	return out, nil
}

func sameInstruction(a, b Instruction) bool {
	return NewGuidance(a.Layer()).Fingerprint() == NewGuidance(b.Layer()).Fingerprint()
}

func writeInstructionTx(ctx context.Context, tx pgx.Tx, user ids.UUID, task Task, in Instruction) error {
	if in.Empty() {
		_, err := tx.Exec(ctx, `DELETE FROM ai_task_instruction WHERE user_id = $1 AND task = $2`, user, string(task))
		return err
	}
	kinds, err := json.Marshal(storedKinds{Business: nonNil(in.CountAsBusiness), NotBusiness: nonNil(in.CountAsNotBusiness)})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO ai_task_instruction (user_id, task, instruction, kinds) VALUES ($1, $2, $3, $4)
 ON CONFLICT (user_id, task) DO UPDATE SET instruction = EXCLUDED.instruction, kinds = EXCLUDED.kinds, updated_at = now()`,
		user, string(task), in.Text, kinds)
	return err
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// auditInstruction records who changed what and when. The images hold the
// configuration fingerprint and never the text, which is the member's own words.
func auditInstruction(ctx context.Context, tx pgx.Tx, user ids.UUID, task Task, before, after Instruction) error {
	field := string(task) + "_configuration"
	auditID, err := storekit.Audit(ctx, tx, "update", "user", user,
		map[string]string{field: NewGuidance(before.Layer()).Fingerprint()},
		map[string]string{field: NewGuidance(after.Layer()).Fingerprint()})
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, auditID, user, eventsapi.PublicEventUserUpdated{By: openapi_types.UUID(user), UserId: openapi_types.UUID(user)})
}

// Fingerprint names the caller's configuration for a task. A reviewed re-run
// folds it into its review token. A review made under older instructions then
// cannot be activated under newer ones.
func (s *InstructionStore) Fingerprint(ctx context.Context, task Task) (string, error) {
	layers, err := s.Layers(ctx, task)
	if err != nil {
		return "", err
	}
	return NewGuidance(layers...).Fingerprint(), nil
}
