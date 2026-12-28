// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const claimBodyArg = "body"

// A withheld promise remains history without appearing as current work.
// unplacedPromiseSQL holds a promise the scan could not place. Its admission
// records no current work: no task was written, and the finding waits under
// Commitment review. The promise itself is open and still owed.
//
// A colleague taking it over is the one route it has to a task. So the claim
// reads as current here, while the admission keeps its own answer.
const unplacedPromiseSQL = `EXISTS (SELECT 1 FROM activity_commitment_admission unplaced
 WHERE unplaced.source_activity_id = c.source_activity_id
   AND unplaced.locator = c.evidence_fingerprint
   AND unplaced.outcome = 'promiser_not_assignable')`

// writtenForAMember holds a claim a user wrote, or their agent on its passport.
var writtenForAMember = storekit.StampForAUserSQL("c.captured_by")

func currentCommitmentAdmission(asOf time.Time, arg func(any) int) string {
	current := provenance.CurrentCommitmentClause("c.source_activity_id", "c.evidence_fingerprint", "c.due_at", asOf, arg)
	return `(` + unplacedPromiseSQL + ` OR c.corrected_at IS NOT NULL OR (` + writtenForAMember + ` AND NOT EXISTS (
 SELECT 1 FROM audit_log imported WHERE imported.entity_type='contact' AND imported.entity_id=c.contact_id
 AND imported.after->>'claim_id'=c.id::text AND NOT ` + storekit.AuditNotFromAnImport("imported") + `)) OR ` + current + `
 OR EXISTS (SELECT 1 FROM activity adopted_task WHERE adopted_task.id=c.task_activity_id
 AND adopted_task.archived_at IS NULL AND NOT adopted_task.is_done AND (` + storekit.HumanWroteActivityClause("adopted_task") + `
 OR (adopted_task.assignee_id, adopted_task.id::text) IN (SELECT reader_id,row_id FROM ` + auth.EffectiveWorklistPinsSQL(arg) + ` pins WHERE pins.source='task'))))`
}

func ourPromiseNotYetATask(asOf time.Time, arg func(any) int) string {
	return ourPromiseWithNoTask + ` AND c.status = 'open' AND ` + currentCommitmentAdmission(asOf, arg)
}

// ourPromiseWithNoTask is ourPromiseNotYetATask whatever its status: the
// claims a Worklist promise row names, open or settled since.
const ourPromiseWithNoTask = `c.kind = 'commitment_ours' AND c.task_activity_id IS NULL`

// RecordConversationClaimTx files an extracted claim inside the caller's
// transaction, so the claim commits with whatever the extraction did about it.
//
// A claim already filed for the same evidence is returned rather than written
// again, with created false. Its status is the memory the caller acts on: a
// claim a human dismissed stays dismissed however often the conversation is
// read.
func (s *Store) RecordConversationClaimTx(
	ctx context.Context, tx pgx.Tx, in ClaimInput,
) (contactsapi.ConversationClaim, bool, error) {
	if err := validateClaim(in); err != nil {
		return contactsapi.ConversationClaim{}, false, err
	}
	// Admits a user, their agent, and the product's own passes. An extractor
	// runs as one of those, for no one or for the colleague who asked.
	if err := auth.RequireHumanOrAgentFor(ctx); err != nil {
		return contactsapi.ConversationClaim{}, false, err
	}
	if err := auth.Require(ctx, "contact", principal.ActionUpdate); err != nil {
		return contactsapi.ConversationClaim{}, false, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return contactsapi.ConversationClaim{}, false, err
	}
	return recordClaimInTx(ctx, tx, in, by)
}

// validateClaim names a malformed claim before any authority question, so a
// caller's own omission is not reported as a permission problem.
func validateClaim(in ClaimInput) error {
	if !values.HasVisibleText(in.Body) {
		return httperr.Validation(claimBodyArg, "required",
			"a claim says something; an empty one is not a claim")
	}
	// An omitted id decodes to the zero UUID with no error, so without this
	// probe it would reach the visibility check and answer not-found for a
	// message nobody named.
	if err := httperr.RequireBodyID("source_activity_id", in.ActivityID); err != nil {
		return err
	}
	if !values.HasVisibleText(in.Quote) {
		return httperr.Validation("source_quote", "required",
			"a claim carries the words it was read from — an ungrounded claim is dropped, never stored")
	}
	return nil
}

// recordClaimInTx is the one insert both writers share.
func recordClaimInTx(
	ctx context.Context, tx pgx.Tx, in ClaimInput, by string,
) (contactsapi.ConversationClaim, bool, error) {
	// HELD, not merely probed: an Art. 17 erasure committing between a probe
	// and the insert would put the verbatim sentence back against a contact
	// the operator has just been told is gone.
	if err := auth.HoldWritableLive(ctx, tx, "contact", in.ContactID.UUID); err != nil {
		return contactsapi.ConversationClaim{}, false, err
	}
	// Live, not merely visible: a claim must not quote an archived message.
	if err := auth.EnsureActivityContentVisibleLive(ctx, tx, in.ActivityID); err != nil {
		return contactsapi.ConversationClaim{}, false, err
	}
	if err := requireQuoteInActivity(ctx, tx, in); err != nil {
		return contactsapi.ConversationClaim{}, false, err
	}
	fingerprint := claimFingerprint(in)
	var id ids.UUID
	// DO NOTHING names no target: the evidence key is the one unique index a new
	// claim can collide with.
	err := tx.QueryRow(ctx, `
		INSERT INTO conversation_claim
			(contact_id, kind, body, source_activity_id, source_quote,
			 due_at, evidence_fingerprint, source, captured_by,invitees)
		VALUES (@contact,@kind,@body,@activity,@quote,@due,@fingerprint,@source,@by,@invitees)
		ON CONFLICT DO NOTHING
		RETURNING id`,
		pgx.StrictNamedArgs{
			contactKey: in.ContactID, acquisitionKindField: in.Kind, claimBodyArg: in.Body,
			string(AcquisitionSourceActivity): in.ActivityID, "quote": in.Quote, "due": in.DueAt, "fingerprint": fingerprint,
			auditKeySource: in.Source, "by": by, "invitees": in.Invitees,
		}).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		existing, err := filedClaim(ctx, tx, in, fingerprint)
		if err == nil && in.Renewal {
			existing, err = renewClaimDeadline(ctx, tx, in, existing, by)
		}
		return existing, false, err
	}
	if err != nil {
		return contactsapi.ConversationClaim{}, false, fmt.Errorf("write the conversation claim: %w", err)
	}
	auditID, err := storekit.Audit(ctx, tx, "create", "contact", in.ContactID.UUID, nil,
		map[string]any{"claim_kind": in.Kind, claimIDKey: id.String()})
	if err != nil {
		return contactsapi.ConversationClaim{}, false, fmt.Errorf("audit the conversation claim: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, in.ContactID.UUID,
		eventsapi.PublicEventConversationClaimCaptured{
			ClaimId: openapi_types.UUID(id),
			Kind:    in.Kind,
		}); err != nil {
		return contactsapi.ConversationClaim{}, false, fmt.Errorf("emit conversation_claim.captured: %w", err)
	}
	return contactsapi.ConversationClaim{
		Id:               openapi_types.UUID(id),
		Kind:             contactsapi.ConversationClaimKind(in.Kind),
		Body:             in.Body,
		SourceActivityId: openapi_types.UUID(in.ActivityID),
		SourceQuote:      in.Quote,
		// No source time is read on the write, and a claim without one says instant.
		OccurredPrecision: commonapi.OccurredPrecisionOccurredPrecisionInstant,
		Status:            contactsapi.ConversationClaimStatusOpen,
		DueAt:             in.DueAt,
	}, true, nil
}

// requireQuoteInActivity refuses a claim whose quote is not in what the sender
// of the cited message wrote. A quote nobody can find there grounds nothing,
// and one found only in the quoted reply is somebody else's words.
func requireQuoteInActivity(ctx context.Context, tx pgx.Tx, in ClaimInput) error {
	var subject, body string
	if err := tx.QueryRow(ctx, `SELECT COALESCE(subject, ''), COALESCE(body, '') FROM activity WHERE id = $1`,
		in.ActivityID).Scan(&subject, &body); err != nil {
		return fmt.Errorf("read the message a claim cites: %w", err)
	}
	if values.Quoted(textlang.SenderText(body), in.Quote) || values.Quoted(subject, in.Quote) {
		return nil
	}
	return httperr.Validation("source_quote", codeQuoteNotInSource,
		"source_quote is not in the message the claim cites; quote its words as written")
}

const codeQuoteNotInSource = "not_in_source"

// QuoteNotInSource reports a claim refused because its message does not hold
// the quote. An extractor asks it to tell a bad reading from a failed write.
func QuoteNotInSource(err error) bool {
	var refused *httperr.DetailedError
	return errors.As(err, &refused) && slices.ContainsFunc(refused.Fields, func(f httperr.FieldError) bool {
		return f.Code == codeQuoteNotInSource
	})
}

// filedClaim reads back the claim an earlier reading filed for this evidence.
func filedClaim(
	ctx context.Context, tx pgx.Tx, in ClaimInput, fingerprint string,
) (contactsapi.ConversationClaim, error) {
	var claim contactsapi.ConversationClaim
	var id, activityID ids.UUID
	var taskID *ids.UUID
	err := tx.QueryRow(ctx, `
		SELECT id, kind, body, source_activity_id, source_quote, status, due_at,
		       corrected_at, task_activity_id
		  FROM conversation_claim
		 WHERE contact_id = $1 AND source_activity_id = $2 AND evidence_fingerprint = $3
		   FOR UPDATE`,
		in.ContactID, in.ActivityID, fingerprint).Scan(&id, &claim.Kind, &claim.Body,
		&activityID, &claim.SourceQuote, &claim.Status, &claim.DueAt,
		&claim.CorrectedAt, &taskID)
	if err != nil {
		return contactsapi.ConversationClaim{}, fmt.Errorf("read the claim already filed for this evidence: %w", err)
	}
	if err := ensureClaimContentVisible(ctx, tx, id); err != nil {
		return contactsapi.ConversationClaim{}, err
	}
	claim.Id = openapi_types.UUID(id)
	claim.SourceActivityId = openapi_types.UUID(activityID)
	claim.OccurredPrecision = commonapi.OccurredPrecisionOccurredPrecisionInstant
	if taskID != nil {
		task := openapi_types.UUID(*taskID)
		claim.TaskActivityId = &task
	}
	return claim, nil
}

// SetClaimTaskTx records the task a commitment became, so a reader holding
// the claim can open the task and an aggregate reader counts the promise once.
// A claim that already names a task keeps it: the first task written for a
// promise is the one its history points at.
func (s *Store) SetClaimTaskTx(ctx context.Context, tx pgx.Tx, claimID, taskID ids.UUID) error {
	if err := auth.Require(ctx, "contact", principal.ActionUpdate); err != nil {
		return err
	}
	if err := auth.Require(ctx, string(AcquisitionSourceActivity), principal.ActionRead); err != nil {
		return err
	}
	if err := auth.EnsureActivityContentVisibleLive(ctx, tx, taskID); err != nil {
		return err
	}
	if _, err := storekit.LockRow(ctx, tx, "activity", taskID, storekit.LiveOnly); err != nil {
		return err
	}
	if err := auth.EnsureActivityContentVisibleLive(ctx, tx, taskID); err != nil {
		return err
	}
	if _, err := storekit.LockRow(ctx, tx, "conversation_claim", claimID, storekit.NoArchiveColumn); err != nil {
		return err
	}
	var contactID ids.UUID
	var currentTask *ids.UUID
	var status string
	if err := tx.QueryRow(ctx, `SELECT contact_id, task_activity_id, status FROM conversation_claim WHERE id = $1`, claimID).Scan(&contactID, &currentTask, &status); err != nil {
		return fmt.Errorf("read claim task relation: %w", err)
	}
	if err := auth.EnsureWritableLive(ctx, tx, "contact", contactID); err != nil {
		return err
	}
	if err := ensureClaimContentVisible(ctx, tx, claimID); err != nil {
		return err
	}
	if currentTask != nil {
		return nil
	}
	var done bool
	err := tx.QueryRow(ctx, `SELECT is_done FROM activity WHERE id = $1 AND kind = 'task'`, taskID).Scan(&done)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read recipient task status: %w", err)
	}
	// Open work and an open promise move together. Accepting a proposal must
	// not reopen a promise settled or dismissed since. An open promise is not
	// filed under finished work either.
	if done == (status == claimStatusOpen) {
		return apperrors.ErrConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE conversation_claim SET task_activity_id = $2 WHERE id = $1`, claimID, taskID); err != nil {
		return fmt.Errorf("link the claim to its task: %w", err)
	}
	auditID, err := storekit.Audit(ctx, tx, "update", "contact", contactID,
		map[string]any{claimIDKey: claimID.String(), claimTaskKey: nil},
		map[string]any{claimIDKey: claimID.String(), claimTaskKey: taskID.String()})
	if err != nil {
		return fmt.Errorf("audit the claim's task: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, contactID,
		eventsapi.PublicEventConversationClaimChanged{ClaimId: openapi_types.UUID(claimID), Status: status}); err != nil {
		return fmt.Errorf("emit conversation_claim.changed: %w", err)
	}
	return nil
}

// ContactNamedAmong finds the one contact among the named ones whose full name
// is this one, compared without case. A meeting names its speakers rather than
// addressing them, so the name is how a promise is tied to the customer who
// made it; two contacts of that name tie it to nobody.
func (s *Store) ContactNamedAmong(
	ctx context.Context, tx pgx.Tx, among []ids.UUID, name string,
) (ids.ContactID, bool, error) {
	if len(among) == 0 || name == "" {
		return ids.ContactID{}, false, nil
	}
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return ids.ContactID{}, false, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	amongPos, namePos := arg(among), arg(name)
	scope, err := auth.ScopeClauseFor(ctx, "contact", "c", arg)
	if err != nil {
		return ids.ContactID{}, false, err
	}
	if scope == "" {
		scope = sqlAlwaysVisible
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT c.id FROM contact c
		 WHERE c.id = ANY($%d) AND lower(c.full_name) = lower($%d)
		   AND c.archived_at IS NULL AND (%s)
		 LIMIT 2`, amongPos, namePos, scope), args...)
	if err != nil {
		return ids.ContactID{}, false, fmt.Errorf("find the contact a meeting names: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return ids.ContactID{}, false, fmt.Errorf("find the contact a meeting names: %w", err)
	}
	if len(found) != 1 {
		return ids.ContactID{}, false, nil
	}
	return ids.From[ids.ContactKind](found[0]), true, nil
}
