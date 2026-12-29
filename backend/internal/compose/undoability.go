// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Whether one audited change can be put back is COMPUTED, never stored. A
// stored flag is a second copy of a question the spine already answers, and it
// goes stale the moment anyone else writes.
//
// The evaluator runs twice. Advisory, on the history read, so the button is
// honest before anyone presses it. Binding, inside the module's own write
// transaction after the row lock, so the write cannot act on a snapshot taken
// before it. The two must agree on the SET of reasons they can return; they may
// differ on timing, and three reasons are only best-effort on the read because
// they depend on state the write path owns.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/auditverb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Reason names why one audited change cannot be put back. Every reason is a
// sentence the product says to a contact, so each is separately named, separately
// reachable and separately tested — a greyed button with no reason is the shape
// this feature exists to avoid.
//
// undoreasoncensus_test.go holds this set equal to the crm.yaml enum and the
// frontend's strings. One refusal set, three spellings.
type Reason string

const (
	// ReasonNoBeforeImage — the FILTERED image is absent, empty, or has no key
	// the update path could write. Judged after the filter, never before —
	// an image whose only keys are non-writable filters to nothing, and an
	// entry that says "restore" over nothing is a button that does nothing.
	ReasonNoBeforeImage Reason = "no_before_image"
	// ReasonNotAReplayableVerb — no undo exists for this action on this record
	// type. update and restore replay an image; a create, an archive and a
	// promotion are undone by the module's own verb where one exists
	// (recordinverse.go). Merge, a send and the rest have none. Neither has a
	// replay that would close a lead (closesALead).
	ReasonNotAReplayableVerb Reason = "not_a_replayable_verb"
	// ReasonUnsupportedRecordType — the type is outside what this path serves:
	// the six record types, and the link rows that appear on their histories.
	// Anything else is honestly unsupported here rather than silently absent.
	ReasonUnsupportedRecordType Reason = "unsupported_record_type"
	// ReasonSuperseded — a later audit row wrote one of these fields. The
	// product refuses; it never clobbers. Where another contact edited in
	// between, the result is ambiguous and saying so IS the behaviour.
	ReasonSuperseded Reason = "superseded"
	// ReasonBehindErasureBoundary — a scrub tombstone is newer than this row, so
	// its images are past an Art. 17 erasure. Restoring from them would write
	// back what an erasure removed.
	ReasonBehindErasureBoundary Reason = "behind_erasure_boundary"
	// ReasonAlreadyUndone — a live restore already reverses this row. It is not
	// terminal — reversing that restore reopens this entry, which is what makes
	// the trail navigable in both directions.
	ReasonAlreadyUndone Reason = "already_undone"
	// ReasonNotRestorableByThisPath — the reversal path cannot put this entry
	// back. Three things reach it: a custom field retired since the change, an
	// image holding keys the record's update shape cannot spell, and a record
	// whose system of record is external.
	//
	// It does NOT cover every value that a module would refuse today — a stage
	// since retired, a close date now in the past, an owner since deactivated.
	// Those still surface as the module's own error, and closing that gap means
	// asking each module what it would accept, which is its own change.
	ReasonNotRestorableByThisPath Reason = "not_restorable_by_this_path"
	// ReasonRecordArchived — the record is archived. Its update path refuses on
	// its own terms; naming it here makes the refusal legible rather than a
	// surprise.
	ReasonRecordArchived Reason = "record_archived"
	// ReasonNullUnwritableByModule — the image puts a field back to NULL, and no
	// update path here can write one. Every field on every update request is an
	// optional pointer, so a JSON null decodes to "not supplied" and is
	// indistinguishable from omitting the field; activity's columns are
	// additionally coalesce-guarded in SQL, which would swallow a null even if
	// one arrived. The write would report success and change nothing, which is
	// worse than a refusal — the reader reads the confirmation and stops
	// looking.
	ReasonNullUnwritableByModule Reason = "null_unwritable_by_module"
	// ReasonEdgeRelinkUnsupported — the entry REMOVED a link between two records.
	// Putting one back is an un-archive, and no write path here performs one, so
	// the refusal names itself rather than hiding behind a generic reason: the
	// reader CAN make the link again from the record's own screen, and a refusal
	// that does not say so is a dead end where an instruction belongs.
	ReasonEdgeRelinkUnsupported Reason = "edge_relink_unsupported"
	// ReasonNotWritableByCaller — the caller may read this history but not
	// change the record, so the button is honest rather than a 403 waiting to
	// happen.
	ReasonNotWritableByCaller Reason = "not_writable_by_caller"
	// ReasonRestoreArchiverRequired means the caller may edit the record but
	// holds no delete, and someone else archived it. Only they or a manager
	// may bring it back.
	ReasonRestoreArchiverRequired Reason = "restore_archiver_required"
	// ReasonLaterCompanyChange means a technical lookup's company or facts were
	// written after it, a same-value refresh included. Its snapshot no longer
	// describes the rows, so putting it back would overwrite that later work.
	ReasonLaterCompanyChange Reason = "later_company_change"
	// ReasonNoRestoreSnapshot means a technical lookup recorded before receipts
	// kept the rows it replaced. No earlier value is invented for it.
	ReasonNoRestoreSnapshot Reason = "no_restore_snapshot"
	// ReasonCredentialNotKept means the text the entry replaced held a
	// credential, which the trail keeps only masked. Putting the masked text
	// back would overwrite what the member typed with the marker.
	ReasonCredentialNotKept Reason = "credential_not_kept" //nolint:gosec // G101: the name of a refusal reason, not a credential
)

// Reasons lists the refusals in the order the branches are asked. It is the
// corpus the contract, the frontend copy and the branch walk are all held
// against, so a reason missing from it is a refusal nothing checks.
//
// Held by: TestEveryReasonABranchReturnsIsListed and
// TestTheContractAdmitsExactlyTheReasonsTheEvaluatorCanReturn
// (backend/undoreasoncensus_test.go)
var Reasons = []Reason{
	ReasonNotAReplayableVerb,
	ReasonUnsupportedRecordType,
	ReasonNoBeforeImage,
	ReasonRecordArchived,
	ReasonNotWritableByCaller,
	ReasonRestoreArchiverRequired,
	ReasonAlreadyUndone,
	ReasonEdgeRelinkUnsupported,
	ReasonSuperseded,
	ReasonCredentialNotKept,
	ReasonBehindErasureBoundary,
	ReasonNotRestorableByThisPath,
	ReasonNullUnwritableByModule,
	ReasonNoRestoreSnapshot,
	ReasonLaterCompanyChange,
}

// Undoability is the answer for one audit row.
type Undoability struct {
	Undoable bool
	// Reason is empty exactly when Undoable.
	Reason Reason
	// Detail is the module's own explanation where that is the better one — the
	// field a refusal names, or the write path's own message. It is never the
	// only thing a caller reads: Reason is what the product renders.
	Detail string
}

func undoable() Undoability { return Undoability{Undoable: true} }

func refuse(reason Reason, detail string) Undoability {
	return Undoability{Reason: reason, Detail: detail}
}

// AuditRow is one history entry, as the evaluator needs it.
type AuditRow struct {
	ID         ids.UUID
	EntityType string
	EntityID   ids.UUID
	Action     string
	Before     json.RawMessage
	// After is what this entry left the fields at. Supersession compares it
	// with what the record holds now, which is what lets several changes be
	// undone in a row.
	After json.RawMessage
	// Evidence is the entry's own account of why it happened: which pass
	// wrote a fill, and what it read.
	Evidence   json.RawMessage
	OccurredAt time.Time
}

// Mode says which of the two evaluations this is. Advisory answers three of the
// reasons best-effort, because they depend on state only the write path holds
// under a lock; Binding answers all of them after taking it.
type Mode int

// Advisory is the read's evaluation and Binding the write's. Named rather than
// a bool so a call site says which it is.
const (
	Advisory Mode = iota
	Binding
)

// undoableRecordTypes are the six the history screens serve. A link's rows
// appear on those screens too and are reversed by their own branch, so they are
// not here: this list is what a field-image replay can be sent to.
//
//nolint:goconst // the six this path serves, listed once
var undoableRecordTypes = []string{
	"contact", "company", "deal", "lead", "project", "activity",
}

// replayableVerbs are the two an image replay can reverse.
func replayableVerb(action string) bool {
	return auditverb.Verb(action).Valid()
}

func servesRecordType(entityType string) bool {
	return slices.Contains(undoableRecordTypes, entityType)
}

// Evaluator answers undoability for one audit row. Its dependencies are the
// live-state readers the refusals need; each is a port so the advisory read and
// the binding write share ONE set of branches rather than two that drift.
type Evaluator struct {
	// Archived reports whether the record is archived.
	Archived func(ctx context.Context, tx pgx.Tx, entityType string, id ids.UUID) (bool, error)
	// Writable reports whether the caller may change the record. It returns the
	// row-scope error unchanged so a caller that wants to surface it can.
	Writable func(ctx context.Context, tx pgx.Tx, entityType string, id ids.UUID) error
	// BehindErasure reports whether a scrub tombstone is newer than this row.
	BehindErasure func(ctx context.Context, tx pgx.Tx, row AuditRow) (bool, error)
	// AlreadyUndone reports whether a live restore already reverses this row.
	AlreadyUndone func(ctx context.Context, tx pgx.Tx, row AuditRow) (bool, error)
	// Unwritable names values in the patch the update path could not write
	// today — a retired enum member, a deleted custom field, a departed owner.
	// It is best-effort on the read and authoritative inside the write.
	Unwritable func(ctx context.Context, tx pgx.Tx, entityType string, id ids.UUID, patch map[string]json.RawMessage) ([]string, error)
	// EdgeFacts reads the live state of the edge one audit row was about: what
	// the row cannot say, because it was written before whatever happened next.
	// Nil where no edge is served, which answers every edge row as unjudged
	// rather than as undoable.
	EdgeFacts func(ctx context.Context, tx pgx.Tx, edgeID ids.UUID) (contacts.EdgeFacts, error)
	// EdgeWritable answers the authority the inverse of one edge change asks for
	// — the edge's own grant, and its ANCHOR's, which is not either endpoint the
	// history page was read from. It returns the refusal unchanged so a caller
	// that wants to surface it can.
	//
	// entryAction is what the audited entry DID, because the inverse's verb
	// follows it: reversing a create archives the link and asks the delete grant,
	// where reversing an update asks update.
	EdgeWritable func(ctx context.Context, tx pgx.Tx, facts contacts.EdgeFacts, entryAction string) error
	// MaskedText names the patch keys whose value the trail keeps masked. The
	// record keeps that text as typed, so the patch would write the marker.
	MaskedText func(ctx context.Context, tx pgx.Tx, row AuditRow, patch map[string]json.RawMessage) ([]string, error)
}

// Evaluate answers whether this row can be put back.
//
// The branch order is cheapest and most certain first, so a row failing several
// reports the most useful one. The image is judged AFTER the filter: the raw
// image can be present and still reduce to nothing a restore could send.
func (e Evaluator) Evaluate(ctx context.Context, tx pgx.Tx, row AuditRow, mode Mode) (Undoability, error) {
	// The audit row's own entity_type decides the mechanism, and an edge row's is
	// not the record's. Asked first because the branches below read the RECORD's
	// update shape: an edge has none, so every one of them would answer about a
	// table this row is not on.
	if row.EntityType == edgeEntityType {
		return e.evaluateEdge(ctx, tx, row)
	}
	if isTechnicalReceipt(row) {
		return e.evaluateTechnical(ctx, tx, row)
	}
	// A create, an archive, a promotion and a machine fill are undone by the
	// module's own verb, not by replaying an image.
	if kind := inverseOf(row); kind != inverseNone {
		return e.evaluateInverse(ctx, tx, row, kind)
	}
	if !replayableVerb(row.Action) {
		return refuse(ReasonNotAReplayableVerb, row.Action), nil
	}
	if !servesRecordType(row.EntityType) {
		return refuse(ReasonUnsupportedRecordType, row.EntityType), nil
	}
	patch, unspellable, err := filterImage(row.EntityType, row.Before, row.After)
	if err != nil {
		return Undoability{}, err
	}
	if len(patch) == 0 && len(unspellable) == 0 {
		return refuse(ReasonNoBeforeImage, ""), nil
	}
	// An entry that changed nothing has nothing to put back. Both images are
	// normalised jsonb by the time they are written, so this compares what the
	// store actually recorded rather than the Go values it recorded them from —
	// which is why the store could not tell and this can.
	if changed, err := recordsAChange(row.Before, row.After); err != nil {
		return Undoability{}, err
	} else if !changed {
		return refuse(ReasonNoBeforeImage, "this change left every field as it was"), nil
	}
	// Judged before the patch is: an entry that can only be put back in part
	// must refuse, not put back the part it can.
	if len(unspellable) > 0 {
		return refuse(ReasonNotRestorableByThisPath, strings.Join(unspellable, ", ")), nil
	}
	if closes, err := closesALead(row.EntityType, patch); err != nil {
		return Undoability{}, err
	} else if closes {
		return refuse(ReasonNotAReplayableVerb, leadStatusField), nil
	}
	if answer, decided, err := e.liveState(ctx, tx, row, patch); err != nil || decided {
		return answer, err
	}
	return e.trailState(ctx, tx, row, patch, mode)
}

const leadStatusField = "status"

// closesALead reports whether a patch would set a lead's terminal status, which
// only qualifying or disqualifying the lead may do.
func closesALead(entityType string, patch map[string]json.RawMessage) (bool, error) {
	raw, writes := patch[leadStatusField]
	if entityType != entityTypeLead || !writes {
		return false, nil
	}
	var status *contacts.LeadStatus
	if err := json.Unmarshal(raw, &status); err != nil {
		return false, fmt.Errorf("compose: read the lead status an entry would put back: %w", err)
	}
	return status != nil && !status.Open(), nil
}

// liveState asks the refusals that read the record itself. A record that is
// archived or not the caller's to change is refused before the trail is read at
// all, because neither answer can be improved by reading it.
func (e Evaluator) liveState(ctx context.Context, tx pgx.Tx, row AuditRow, patch map[string]json.RawMessage) (Undoability, bool, error) {
	if e.Archived != nil {
		archived, err := e.Archived(ctx, tx, row.EntityType, row.EntityID)
		if err != nil {
			return Undoability{}, false, err
		}
		if archived {
			return refuse(ReasonRecordArchived, ""), true, nil
		}
	}
	if e.Writable != nil {
		// A replay is an update, so the update grant comes before row scope,
		// which alone admits a seat that may read every record and write none.
		err := requireUpdateGrant(ctx, row.EntityType)
		if err == nil {
			err = e.Writable(ctx, tx, row.EntityType, row.EntityID)
		}
		if err != nil {
			if !isWriteScopeRefusal(err) {
				// The port queries, so it can also fail. Reporting a database
				// fault as a permission decision tells the contact a retry is
				// pointless when a retry is the whole answer.
				return Undoability{}, false, err
			}
			// The refusal itself is not surfaced: it distinguishes "not yours"
			// from "does not exist", and that distinction is what the row-scope
			// gate keeps hidden.
			return refuse(ReasonNotWritableByCaller, ""), true, nil
		}
	}
	if _, _, unclearable := splitNulls(row.EntityType, patch); len(unclearable) > 0 {
		return refuse(ReasonNullUnwritableByModule, strings.Join(unclearable, ", ")), true, nil
	}
	return Undoability{}, false, nil
}

// isWriteScopeRefusal reports whether the writability port answered "no" rather
// than failing. Both sentinels count: the row-scope gate answers a scope miss
// with ErrNotFound so existence stays hidden, and an object denial with
// ErrPermissionDenied. errRecordNotWritable is the page's own stand-in, which
// carries neither so that the two can never be told apart from a log line.
func isWriteScopeRefusal(err error) bool {
	return errors.Is(err, apperrors.ErrNotFound) ||
		errors.Is(err, apperrors.ErrPermissionDenied) ||
		errors.Is(err, errRecordNotWritable)
}

// trailState asks the refusals that read the audit trail, then the value check
// the write path owns.
func (e Evaluator) trailState(ctx context.Context, tx pgx.Tx, row AuditRow, patch map[string]json.RawMessage, mode Mode) (Undoability, error) {
	// Asked before supersession: an entry that has been put back should say so.
	// Its own reversal moved the fields away from what it left them at, so
	// supersession would otherwise answer first and less usefully.
	if e.AlreadyUndone != nil {
		undone, err := e.AlreadyUndone(ctx, tx, row)
		if err != nil {
			return Undoability{}, err
		}
		if undone {
			return refuse(ReasonAlreadyUndone, ""), nil
		}
	}
	moved, err := fieldsThatMovedSince(ctx, tx, row)
	if err != nil {
		return Undoability{}, err
	}
	if len(moved) > 0 {
		return refuse(ReasonSuperseded, strings.Join(moved, ", ")), nil
	}
	if e.MaskedText != nil {
		masked, err := e.MaskedText(ctx, tx, row, patch)
		if err != nil {
			return Undoability{}, err
		}
		if len(masked) > 0 {
			return refuse(ReasonCredentialNotKept, strings.Join(masked, ", ")), nil
		}
	}
	if e.BehindErasure != nil {
		behind, err := e.BehindErasure(ctx, tx, row)
		if err != nil {
			return Undoability{}, err
		}
		if behind {
			return refuse(ReasonBehindErasureBoundary, ""), nil
		}
	}
	if e.Unwritable != nil {
		unwritable, err := e.Unwritable(ctx, tx, row.EntityType, row.EntityID, patch)
		if err != nil {
			// Advisory mode answers this one best-effort: the button is as
			// honest as a read can make it, and the write is what binds. A read
			// that failed here must not hide the whole page.
			if mode == Advisory {
				slog.ErrorContext(ctx, "compose: a restore's value check could not run; the entry is "+
					"offered as undoable and the write will decide",
					"entity_type", row.EntityType, "entity_id", row.EntityID, "error", err)
				return undoable(), nil
			}
			return Undoability{}, err
		}
		if len(unwritable) > 0 {
			return refuse(ReasonNotRestorableByThisPath, strings.Join(unwritable, ", ")), nil
		}
	}
	return undoable(), nil
}
