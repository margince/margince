// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The handover of a member's work: each owned record moves through its own
// owner-change write, with its audit row and events. Deactivating moves nothing.

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/memberhandoff"
	bulkapi "github.com/margince/margince/backend/internal/contracts/bulk"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/assignments"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/collections"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/modules/webhooks"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	handoverHandoffTable    = "sdr_handoff"
	handoverAssignmentTable = "record_assignment"
)

// handoverRecordKinds are the record types the bulk reassignment moves, in the
// order a handover takes them.
var handoverRecordKinds = []bulkapi.BulkRecordType{
	bulkapi.BulkRecordTypeLead,
	bulkapi.BulkRecordTypeContact,
	bulkapi.BulkRecordTypeCompany,
	bulkapi.BulkRecordTypeDeal,
}

// handoverSameUserError refuses a handover to the member themselves.
type handoverSameUserError struct{}

func (e *handoverSameUserError) Error() string {
	return "to_user_id names the member whose work is being handed over"
}

// FieldFault names the receiving colleague as the field refused.
func (e *handoverSameUserError) FieldFault() (field, code, message string) {
	return "to_user_id", "same_owner", e.Error()
}

// handoverReceiverError is auth.AssigneeNotAllowedError on the field this
// request sends.
type handoverReceiverError struct{ auth.AssigneeNotAllowedError }

// FieldFault names the receiving colleague as the field refused.
func (e *handoverReceiverError) FieldFault() (field, code, message string) {
	_, code, message = e.AssigneeNotAllowedError.FieldFault()
	return "to_user_id", code, message
}

// handoverSeam reuses the bulk engine's record targets, so a handover writes
// each record as a bulk reassignment of it would.
type handoverSeam struct {
	db      *database.DB
	targets map[bulkapi.BulkRecordType]bulkTarget
	tasks   *activities.Store
}

func newHandoverSeam(engine *bulkEngine) handoverSeam {
	return handoverSeam{db: engine.db, targets: engine.targets, tasks: engine.tasks}
}

// admit gates the count and the move: a human the member verbs let act on this
// member, or their agent. Each moved record still passes its own write check.
func admit(ctx context.Context, tx pgx.Tx, member ids.UUID) error {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return err
	}
	return admitMemberHandover(ctx, tx, ids.From[ids.UserKind](member))
}

// admitMemberHandover is identity.AdmitMemberHandover under the installed RBAC
// vocabulary, in the shape a webhook owner admission takes.
func admitMemberHandover(ctx context.Context, tx pgx.Tx, member ids.UserID) error {
	return identity.AdmitMemberHandover(ctx, tx, installedRbacObjects(), member)
}

// Owned counts the live records member owns that the caller can see.
func (s handoverSeam) Owned(ctx context.Context, member ids.UUID) (identityapi.HandoverCounts, error) {
	var counts identityapi.HandoverCounts
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := admit(ctx, tx, member); err != nil {
			return err
		}
		var err error
		if counts, err = s.countOwned(ctx, tx, member); err != nil {
			return err
		}
		counts.HeldMail, err = capture.StandInHeldConversationsTx(ctx, tx, member)
		return err
	})
	return counts, err
}

func (s handoverSeam) countOwned(ctx context.Context, tx pgx.Tx, member ids.UUID) (identityapi.HandoverCounts, error) {
	var counts identityapi.HandoverCounts
	var err error
	if counts.Task, err = s.tasks.OpenTasksAssignedTo(ctx, tx, ids.From[ids.UserKind](member)); err != nil {
		return identityapi.HandoverCounts{}, err
	}
	if counts.Webhook, err = webhooks.OwnedLiveSubscriptionsTx(ctx, tx, ids.From[ids.UserKind](member)); err != nil {
		return identityapi.HandoverCounts{}, err
	}
	if counts.SdrHandoff, err = contacts.OwnedPendingHandoffsTx(ctx, tx, member); err != nil {
		return identityapi.HandoverCounts{}, err
	}
	if counts.RecordAssignment, err = assignments.OwnedMemberAssignmentsTx(ctx, tx, member); err != nil {
		return identityapi.HandoverCounts{}, err
	}
	if counts.MailDraft, err = s.tasks.MailDraftsWrittenBy(ctx, tx, ids.From[ids.UserKind](member)); err != nil {
		return identityapi.HandoverCounts{}, err
	}
	for table, count := range handoverTally(&counts) {
		if table == string(recordTypeList) || table == handoverHandoffTable || table == handoverAssignmentTable {
			continue
		}
		owned, err := visibleOwnedIDs(ctx, tx, table, member)
		if err != nil {
			return identityapi.HandoverCounts{}, err
		}
		*count = len(owned)
	}
	if counts.List, err = collections.MemberListsCountTx(ctx, tx, ids.From[ids.UserKind](member)); err != nil {
		return identityapi.HandoverCounts{}, err
	}
	if !privateUnseen(ctx, member) {
		return counts, nil
	}
	private, err := contacts.OwnerPrivateCountsTx(ctx, tx, ids.From[ids.UserKind](member))
	counts.Contact += private.Contacts
	counts.Company += private.Companies
	return counts, err
}

// privateUnseen reports whether member's owner-private rows are hidden from the
// caller: from everyone but the member, whose visible count already holds them.
func privateUnseen(ctx context.Context, member ids.UUID) bool {
	caller, ok := principal.Actor(ctx)
	return !ok || caller.UserID != member
}

// visibleOwnedIDs is auth.VisibleOwnedIDs where a record type the caller may
// not read at all owns nothing they can count or move.
func visibleOwnedIDs(ctx context.Context, tx pgx.Tx, table string, member ids.UUID) ([]ids.UUID, error) {
	owned, err := auth.VisibleOwnedIDs(ctx, tx, table, member)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return nil, nil
	}
	return owned, err
}

// handoverTally names each counted table and the field its count lands in.
func handoverTally(counts *identityapi.HandoverCounts) map[string]*int {
	return map[string]*int{
		tableLead: &counts.Lead, tableContact: &counts.Contact, tableCompany: &counts.Company,
		tableDeal: &counts.Deal, tableProject: &counts.Project,
		string(recordTypeList):  &counts.List,
		handoverHandoffTable:    &counts.SdrHandoff,
		handoverAssignmentTable: &counts.RecordAssignment,
	}
}

// HandOver moves every live record member owns that the caller may change to
// receiver, and answers what moved and what member still owns. One
// transaction: the handover lands whole or not at all.
func (s handoverSeam) HandOver(ctx context.Context, member, receiver ids.UUID) (identityapi.UserHandoverResult, error) {
	var out identityapi.UserHandoverResult
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		if err := admit(ctx, tx, member); err != nil {
			return err
		}
		if member == receiver {
			return &handoverSameUserError{}
		}
		if err := identity.RefuseAgentOwnReceiver(ctx, receiver); err != nil {
			return err
		}
		if err := auth.EnsureAssignee(ctx, tx, receiver); err != nil {
			if errors.As(err, new(*auth.AssigneeNotAllowedError)) {
				return &handoverReceiverError{}
			}
			return err
		}
		var err error
		out, err = s.handOverInTx(ctx, tx, member, ids.From[ids.UserKind](receiver))
		return err
	})
	if err != nil {
		return out, err
	}
	named, err := nameStayedRecords(ctx, newAttentionNames(s.db), out.LeftRecords)
	if err != nil {
		return out, err
	}
	out.LeftRecords, out.LeftRecordsMore = capStayedRecords(named)
	return out, nil
}

func (s handoverSeam) handOverInTx(
	ctx context.Context, tx pgx.Tx, member ids.UUID, receiver ids.UserID,
) (identityapi.UserHandoverResult, error) {
	if err := assignments.ArchiveRetiredMemberAssignmentsTx(ctx, tx, member); err != nil {
		return identityapi.UserHandoverResult{}, err
	}
	if err := assignments.EndAutomaticMemberAssignmentsTx(ctx, tx, member); err != nil {
		return identityapi.UserHandoverResult{}, err
	}
	var moved identityapi.HandoverCounts
	var stayed []identityapi.UserHandoverStayed
	tally := handoverTally(&moved)
	for _, kind := range handoverRecordKinds {
		n, kept, err := s.handOverKind(ctx, tx, kind, member, receiver)
		if err != nil {
			return identityapi.UserHandoverResult{}, err
		}
		*tally[string(kind)] = n
		stayed = append(stayed, kept...)
	}
	if privateUnseen(ctx, member) {
		private, err := contacts.HandOverOwnerPrivateTx(ctx, tx, ids.From[ids.UserKind](member), receiver)
		if err != nil {
			return identityapi.UserHandoverResult{}, err
		}
		moved.Contact += private.Contacts
		moved.Company += private.Companies
	}
	projectsMoved, err := projects.TransferProjectOwnershipTx(ctx, tx, projects.TransferProjectOwnershipInput{
		FromOwnerID: ids.From[ids.UserKind](member), ToOwnerID: receiver,
	})
	if err != nil && !errors.Is(err, apperrors.ErrPermissionDenied) {
		return identityapi.UserHandoverResult{}, err
	}
	moved.Project = projectsMoved
	// A webhook runs under its owner and stops when they leave; it moves with
	// the rest of their work so the integration keeps delivering. A receiver
	// the caller could not name as owner by an edit leaves it with the member.
	webhooksMoved, err := webhooks.TransferSubscriptionOwnershipTx(ctx, tx, ids.From[ids.UserKind](member), receiver, admitMemberHandover)
	if err != nil && !errors.Is(err, apperrors.ErrPermissionDenied) {
		return identityapi.UserHandoverResult{}, err
	}
	moved.Webhook = webhooksMoved
	if moved.List, err = collections.TransferMemberListsTx(ctx, tx, ids.From[ids.UserKind](member), receiver); err != nil {
		return identityapi.UserHandoverResult{}, err
	}
	// Whoever now owns the contacts decides who may see them. A share request
	// put to the member who handed them over is withdrawn with the handover.
	if _, err := approvals.WithdrawSharesDecidedByInTx(ctx, tx, member); err != nil {
		return identityapi.UserHandoverResult{}, err
	}
	staffing, assignmentsStayed, err := transferMemberStaffingTx(ctx, tx, member, receiver.UUID)
	if err != nil {
		return identityapi.UserHandoverResult{}, err
	}
	stayed = append(stayed, assignmentsStayed...)
	moved.SdrHandoff, moved.RecordAssignment = staffing.SdrHandoff, staffing.RecordAssignment
	drafts, err := s.tasks.HandOverMailDraftsTx(ctx, tx, ids.From[ids.UserKind](member), receiver)
	if err != nil {
		return identityapi.UserHandoverResult{}, err
	}
	moved.MailDraft = drafts.Moved
	// The receiver stands in for a deactivated member's held mail, and for the
	// mail of a stand-in this member was. A repeat of the handover grants again
	// and writes nothing, which is why it needs no record to move.
	if err := identity.NameMailStandInTx(ctx, tx, ids.From[ids.UserKind](member), receiver); err != nil {
		return identityapi.UserHandoverResult{}, err
	}
	if moved.HeldMail, err = capture.StandInHeldConversationsTx(ctx, tx, member); err != nil {
		return identityapi.UserHandoverResult{}, err
	}
	// Either failure aborts the transaction, so both are reported together.
	var taskErr error
	moved.Task, taskErr = s.tasks.HandOverOpenTasksTx(ctx, tx, ids.From[ids.UserKind](member), receiver)
	left, countErr := s.countOwned(ctx, tx, member)
	if stayed == nil {
		stayed = []identityapi.UserHandoverStayed{}
	}
	return identityapi.UserHandoverResult{
		Moved: moved, Left: left, MailDraftDiscarded: drafts.Discarded, LeftRecords: stayed,
	}, errors.Join(taskErr, countErr)
}

// handOverKind moves one record type, each row in its own savepoint. A row its
// own write refuses stays with the member. An error that is no refusal aborts
// the handover.
func (s handoverSeam) handOverKind(
	ctx context.Context, tx pgx.Tx, kind bulkapi.BulkRecordType, member ids.UUID, receiver ids.UserID,
) (int, []identityapi.UserHandoverStayed, error) {
	target := s.targets[kind]
	reassigner, err := reassignerOf(target)
	if err != nil {
		return 0, nil, err
	}
	owned, err := visibleOwnedIDs(ctx, tx, string(kind), member)
	if err != nil {
		return 0, nil, err
	}
	moved := 0
	var stayed []identityapi.UserHandoverStayed
	for _, id := range owned {
		ok, skip, err := handOverRow(ctx, tx, target, reassigner, id, member, receiver)
		if err != nil {
			return 0, nil, err
		}
		if ok {
			moved++
		}
		if skip != nil {
			reason, message := stayedReasonOf(*skip)
			stayed = append(stayed, identityapi.UserHandoverStayed{
				RecordType: identityapi.UserHandoverStayedRecordType(kind), RecordId: openapi_types.UUID(id), Reason: reason, Message: message,
			})
		}
	}
	return moved, stayed, nil
}

// handOverRow re-reads the row under its lock, so a row another writer
// re-owned since the scan keeps that writer's owner. A refusal comes back as
// the skip that says why the row stayed.
func handOverRow(
	ctx context.Context, tx pgx.Tx, target bulkTarget, reassigner bulkReassigner,
	id, member ids.UUID, receiver ids.UserID,
) (bool, *bulkapi.BulkSkip, error) {
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		return false, nil, fmt.Errorf("open a savepoint for %s: %w", id, err)
	}
	row, err := target.lock(ctx, savepoint, id)
	if err == nil && (row.ownerID == nil || *row.ownerID != member) {
		return false, nil, savepoint.Commit(ctx)
	}
	if err == nil {
		err = reassigner.reassign(ctx, savepoint, id, receiver, row.version)
	}
	if err == nil {
		return true, nil, savepoint.Commit(ctx)
	}
	if rollbackErr := savepoint.Rollback(ctx); rollbackErr != nil {
		return false, nil, fmt.Errorf("roll back the savepoint for %s: %w", id, rollbackErr)
	}
	skip, hard := bulkSkipFor(err)
	if hard != nil {
		return false, nil, hard
	}
	return false, &skip, nil
}

// handoverReceiver refuses an omitted to_user_id by name: it decodes to the
// zero UUID, which would otherwise read as a colleague who may not own records.
func handoverReceiver(body identityapi.HandOverUserWorkRequest) (ids.UUID, error) {
	receiver := ids.UUID(body.ToUserId)
	return receiver, httperr.RequireBodyID("to_user_id", receiver)
}

// handoverHandlers is the REST door onto the handover.
type handoverHandlers struct {
	seam handoverSeam
}

func (s *Server) wireHandoverSurface() {
	s.handoffHandlers = memberhandoff.NewHandlers(s.bulkHandlers.engine.db, installedRbacObjects())
	s.authHandlers = s.WithMemberWork(memberWork{newHandoverSeam(s.bulkHandlers.engine)})
	s.handoverHandlers = handoverHandlers{
		seam: newHandoverSeam(s.bulkHandlers.engine),
	}
}

func (h handoverHandlers) GetUserHandover(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	owned, err := h.seam.Owned(r.Context(), ids.UUID(id))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, identityapi.UserHandover{Owned: owned})
}

// HandOverUserWork needs nothing of Idempotency-Key itself: the middleware
// claims the key and replays the first answer to a retry.
func (h handoverHandlers) HandOverUserWork(
	w http.ResponseWriter, r *http.Request, id commonapi.Id, _ identityapi.HandOverUserWorkParams,
) {
	var body identityapi.HandOverUserWorkRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	receiver, err := handoverReceiver(body)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out, err := h.seam.HandOver(r.Context(), ids.UUID(id), receiver)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

func transferMemberStaffingTx(ctx context.Context, tx pgx.Tx, member, to ids.UUID) (identityapi.HandoverCounts, []identityapi.UserHandoverStayed, error) {
	var moved identityapi.HandoverCounts
	if err := auth.EnsureHandOverRecipient(ctx, tx, to); err != nil {
		return moved, nil, err
	}
	receiver, present, err := memberWorkReceiverTx(ctx, tx, &to)
	if err != nil {
		return moved, nil, err
	}
	if !present {
		return moved, nil, nil
	}
	moved.SdrHandoff, err = contacts.TransferPendingHandoffsTx(ctx, tx, member, receiver)
	if err != nil {
		return identityapi.HandoverCounts{}, nil, err
	}
	var stayed []identityapi.UserHandoverStayed
	moved.RecordAssignment, stayed, err = assignments.TransferMemberAssignmentsTx(ctx, tx, member, receiver)
	return moved, stayed, err
}

func handoverWorkCount(counts identityapi.HandoverCounts) int {
	return identity.MemberWorkCount(counts)
}
