// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	mailUnresolved = "unresolved"
	mailHeld       = "held"
	mailOwner      = "owner"
	mailWork       = "work"

	mailMachine      = "machine"
	mailUnknown      = "unknown"
	mailUncertain    = "uncertain"
	mailCleared      = "cleared"
	mailDecision     = "decision"
	mailReaderKey    = "reader"
	mailNoFiles      = "none"
	mailUnread       = "unread"
	mailDirect       = "direct"
	mailAuthor       = "author"
	mailTaskFactKind = "task"
	mailComplete     = "complete"
	mailRequest      = "request"
	mailOpen         = "open"
	mailCounterparty = "counterparty"
)

const (
	mailWorkPolicy   = "owner-attention-v3"
	mailWorkContract = "usefulness-and-act-v2"
)

// MailAssessment describes attention for one reader and grants no access.
type MailAssessment struct {
	Work, Origin, Reason string
	Confidence           int
	Suggestions          MailSuggestions
	Fresh                bool
	// Layers names what the model read, and Configuration what was in force for the mail.
	// Neither holds text. Both are empty for a human choice, a local decision or an older one.
	Configuration string
	Layers        []string
	// InstructionsChanged marks a machine decision made under other instructions than the
	// present ones. It stays in force, and only the next queued pass judges the mail again.
	InstructionsChanged bool
}

// UpToDate reports a decision about the present evidence under the present instructions.
func (a MailAssessment) UpToDate() bool { return a.Fresh && !a.InstructionsChanged }

func readMailDecisionTx(ctx context.Context, tx pgx.Tx, args pgx.StrictNamedArgs, s *MailSnapshot) error {
	d := &s.Decision
	var digest, policy, contract string
	var configuration *string
	err := tx.QueryRow(ctx, `SELECT version,evidence_digest,policy,model_contract,work,work_origin,reason,round(confidence*100)::int,requests,promises,unresolved,configuration,layers
 FROM activity_mail_assessment WHERE activity_id=@id AND reader_id=@reader`, args).Scan(
		&s.Version, &digest, &policy, &contract, &d.Work, &d.Origin, &d.Reason, &d.Confidence, &d.Suggestions.Requests, &d.Suggestions.Promises, &d.Suggestions.Unresolved, &configuration, &d.Layers)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read private mail assessment: %w", err)
	}
	if configuration != nil {
		d.Configuration = *configuration
	}
	d.Fresh = digest == s.Evidence.Digest && policy == mailWorkPolicy && contract == mailWorkContract
	if !d.Fresh && d.Origin == mailMachine {
		*d = MailAssessment{Origin: mailMachine, Work: mailUnresolved, Reason: mailUncertain}
	}
	if s.suggestionsPaused || !d.Fresh || !s.ProposalsAllowed() {
		d.Suggestions = MailSuggestions{}
	}
	return nil
}

// MailSnapshot requires current content access even for the importing seat.
func (s *Store) MailSnapshot(ctx context.Context, id ids.UUID) (MailSnapshot, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return MailSnapshot{}, err
	}
	reader, err := mailAssessmentReader(ctx)
	if err != nil {
		return MailSnapshot{}, err
	}
	var out MailSnapshot
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		var readErr error
		out, readErr = s.assessedMailTx(ctx, tx, id, reader, false)
		return readErr
	})
	if err != nil {
		return MailSnapshot{}, err
	}
	return out, nil
}

// MailDecisionKey protects against both a source edit and a competing correction.
type MailDecisionKey struct {
	Digest  string
	Version int64
}

// CorrectMailWork preserves an explicit clear against subsequent predictions.
func (s *Store) CorrectMailWork(ctx context.Context, id ids.UUID, key MailDecisionKey, work *string) error {
	actor, ok := principal.Actor(ctx)
	if !ok || !actor.HumanOrItsAgent() {
		return apperrors.ErrPermissionDenied
	}
	next := MailAssessment{Work: mailUnresolved, Reason: mailCleared, Origin: OriginHuman}
	if actor.Type != principal.PrincipalHuman {
		next.Origin = "delegate"
	}
	if work != nil {
		if !activitiesapi.SetMailAttentionRequestCategory(*work).Valid() || *work == "clear" {
			return apperrors.ErrInvalidArgument
		}
		next.Work = *work
		next.Reason = "corrected"
	}
	return s.storeMailWork(ctx, id, key, next)
}

// SaveMailPrediction admits only current evidence and never overrides a correction.
func (s *Store) SaveMailPrediction(ctx context.Context, id ids.UUID, key MailDecisionKey, p MailAssessment) error {
	if p.Origin != mailMachine || !activitiesapi.MailAttentionCategory(p.Work).Valid() || p.Confidence < 0 || p.Confidence > 100 {
		return apperrors.ErrInvalidArgument
	}
	switch p.Reason {
	case "notice", "acknowledgment", mailDecision, mailUncertain:
	default:
		return apperrors.ErrInvalidArgument
	}
	return s.storeMailWork(ctx, id, key, p)
}

func (s *Store) storeMailWork(ctx context.Context, id ids.UUID, key MailDecisionKey, next MailAssessment) error {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return err
	}
	reader, err := mailAssessmentReader(ctx)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := lockActivityForWrite(ctx, tx, id); err != nil {
			return err
		}
		current, err := s.assessedMailTx(ctx, tx, id, reader, true)
		if err != nil {
			return err
		}
		apply, err := current.admit(key, next)
		if err != nil || !apply {
			return err
		}
		if !current.ProposalsAllowed() {
			next.Suggestions = MailSuggestions{}
		}
		return writeMailWorkTx(ctx, tx, id, reader, current, next)
	})
}

func (s MailSnapshot) admit(key MailDecisionKey, next MailAssessment) (bool, error) {
	if key.Digest == "" || key.Digest != s.Evidence.Digest {
		return false, apperrors.ErrConflict
	}
	if next.Origin == "delegate" && s.Decision.Origin == OriginHuman {
		return false, apperrors.ErrConflict
	}
	if next.Origin == mailMachine && s.Version != 0 {
		if s.Decision.Origin != mailMachine {
			return false, apperrors.ErrConflict
		}
		if s.Decision.UpToDate() {
			return false, nil
		}
	}
	if key.Version != s.Version {
		return false, apperrors.ErrConflict
	}
	return true, nil
}

func writeMailWorkTx(ctx context.Context, tx pgx.Tx, id, reader ids.UUID, current MailSnapshot, next MailAssessment) error {
	values := pgx.StrictNamedArgs{
		"id": id, mailReaderKey: reader, "digest": current.Evidence.Digest, "policy": mailWorkPolicy,
		"modelContract": mailWorkContract, mailWork: next.Work, "origin": next.Origin, "confidence": next.Confidence, evidenceReasonKey: next.Reason,
		"configuration": optional.NonEmpty(next.Configuration), "layers": next.Layers,
		"requests": next.Suggestions.Requests, "promises": next.Suggestions.Promises, mailUnresolved: next.Suggestions.Unresolved, fieldVersion: current.Version,
	}
	tag, err := tx.Exec(ctx, `INSERT INTO activity_mail_assessment AS saved
 (activity_id,reader_id,evidence_digest,policy,model_contract,work,work_origin,confidence,reason,requests,promises,unresolved,configuration,layers)
 VALUES (@id,@reader,@digest,@policy,@modelContract,@work,@origin,@confidence::numeric/100,@reason,@requests,@promises,@unresolved,@configuration,@layers)
 ON CONFLICT (activity_id,reader_id) DO UPDATE SET version=saved.version+1,updated_at=now(),
 evidence_digest=excluded.evidence_digest,policy=excluded.policy,model_contract=excluded.model_contract,
 work=excluded.work,work_origin=excluded.work_origin,confidence=excluded.confidence,reason=excluded.reason,
 requests=excluded.requests,promises=excluded.promises,unresolved=excluded.unresolved,
 configuration=excluded.configuration,layers=excluded.layers
 WHERE saved.version=@version AND (excluded.work_origin='human' OR saved.work_origin='machine' OR (excluded.work_origin='delegate' AND saved.work_origin='delegate'))`, values)
	if err != nil {
		return fmt.Errorf("save private mail decision: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperrors.ErrConflict
	}
	type stamp struct {
		Version int64  `json:"version"`
		Origin  string `json:"origin"`
	}
	audit, err := storekit.Audit(ctx, tx, "update", "activity_mail_assessment", current.ImportID, stamp{current.Version, current.Decision.Origin}, stamp{current.Version + 1, next.Origin})
	if err != nil {
		return err
	}
	return storekit.EmitPipelinePayload(ctx, tx, audit, eventsapi.InternalEventMailAttentionChanged{})
}

func mailAssessmentReader(ctx context.Context) (ids.UUID, error) {
	if a, ok := principal.Actor(ctx); ok && a.ProductAgentForItsUser() {
		return a.UserID, nil
	}
	return pinReader(ctx)
}
