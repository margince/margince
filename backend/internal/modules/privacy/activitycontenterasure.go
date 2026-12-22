// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

// Everything an activity's text leaves behind, destroyed in one place.
//
// Its own file rather than a helper beside one of its callers, and the reason
// is the census that reads this package. gates/piicoverage_test.go names the
// files the nightly sweep destroys through, and this belongs on that list: it
// IS the sweep's destructive vocabulary for an activity's content. The
// restriction LIFT does not belong there — it answers to a different contract,
// completing a suspended erasure rather than applying a retention window, and
// it destroys counterparty_email where the retention action deliberately keeps
// it. Two acts, two contracts, and a file each so the census can tell them
// apart.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/generatedsummary"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	extdecl "github.com/margince/margince/backend/pkg/extension/privacy"
)

// purgeContentDerivedFrom destroys everything an activity's text left behind:
// the verbatim provider original, the vectors, the field-level provenance of
// text that is now gone, the transcript readings, the proposals that quote it,
// the attachments, and the transmitted copy in the send log.
//
// ONE implementation, called by every arm that erases an activity's content —
// the nightly erase action, a statutory floor expiring, and a controller's
// release. The file already stated the invariant and enforced it with a second
// list: "a record must not be more thoroughly erased by the clock than by a
// controller's decision". Two lists is how it stopped being true. The lift arm
// destroyed the body and left the raw_capture row standing, joined on the
// (source_system, source_id) pair the lift deliberately keeps — so an Art. 15
// export served the original back, on a record whose floor had expired, with no
// erasure request anywhere in the chain. It also left the proposals quoting the
// body, which the transcript sweep never revisits: its selector requires a
// body, and the lift removed it.
//
// The act is the caller's, and only the act. What is destroyed is the same
// list for every arm — that is the whole point of there being one — but a
// tombstone says WHY, and a controller's decision is not a window ending. An
// audit read of a released record that reported "reached the end of its
// retention window" would describe an act nobody performed, on evidence a
// supervisory authority reads.
//
// A nil purger REFUSES rather than skipping. There is no second path that ages
// raw_capture out — the Art. 17 cascade's purge is scoped to a CONTACT where a
// retention window is scoped to time — so an unwired seam is not a degraded
// mode, it is an erasure that reports success over an intact original.
func (e *Eraser) purgeContentDerivedFrom(ctx context.Context, tx pgx.Tx, id ids.UUID, act erasureAct) error {
	if err := purgeActivityIndexes(ctx, tx, []ids.UUID{id}); err != nil {
		return err
	}
	// A deal's stored standing cites the activity by id and was computed from
	// its words, so it goes with them.
	if err := forgetStandings(ctx, tx, generatedsummary.StandingScope{Activities: []ids.UUID{id}}); err != nil {
		return err
	}
	if e.purgeRawCaptures == nil {
		return fmt.Errorf("%w: this eraser was built without a raw-capture purger, so it can destroy "+
			"an activity's text and not the provider original behind it", ErrRetentionSeamMissing)
	}
	// FIRST, because it is the copy an export reaches when everything else has
	// been done and this has not. Ordering buys nothing on the success path —
	// one transaction — and on the failure path it is the one that must not be
	// the step nobody got to.
	if err := e.purgeRawCaptures.PurgeRawCaptureTx(ctx, tx, []ids.UUID{id}); err != nil {
		return err
	}
	if err := e.purgeRawCaptures.PurgeTextCopiesTx(ctx, tx, []ids.UUID{id}); err != nil {
		return err
	}
	// What a classifier concluded the message MEANT, and every human correction
	// of that conclusion. It is derived from the text this act destroys, so it
	// goes with it: a verdict saying somebody replied negatively is a claim
	// about them that would otherwise outlive the words it was read from.
	//
	// Here rather than only beside the column write in the timeline redaction,
	// because this path is the one BOTH acts run. Erasure and anonymization
	// alike make the subject unfindable, and a history cleared by one of them
	// holds the subject's data after an operator was told it was gone.
	if _, err := tx.Exec(ctx, `
		DELETE FROM activity_reply_verdict_history WHERE activity_id = $1`, id); err != nil {
		return err
	}
	// Which tags the model read as the subject's interests, on the same ground.
	if _, err := tx.Exec(ctx, `
		DELETE FROM tag_interest_read WHERE activity_id = $1`, id); err != nil {
		return err
	}
	if err := e.eraseCommitmentDerivatives(ctx, tx, []ids.UUID{id}, act); err != nil {
		return err
	}
	if err := e.eraseRequestReminders(ctx, tx, id, act); err != nil {
		return err
	}
	// What was promised, asked or decided in the message — and, on every one of
	// these rows, a VERBATIM quotation of the words it was read from. The
	// writer refuses a claim that carries neither the activity nor the snippet,
	// so there is no such row without a copy of the text on it.
	//
	// The same argument as the verdict history above, one step stronger: a
	// verdict is a conclusion ABOUT the text, and this is the text. Clearing
	// the body and leaving the quotation erases nothing a reader would notice
	// the difference of.
	//
	// The contact foreign key cannot be left to do this. Art. 17 ANONYMIZES the
	// contact row in place rather than deleting it, so the cascade never fires
	// — the identical reason transcript_read is deleted by statement here.
	if _, err := tx.Exec(ctx, `
		DELETE FROM conversation_claim WHERE source_activity_id = $1`, id); err != nil {
		return err
	}
	// The external identities this message answered to, through the helper the
	// Art. 17 cascade also calls — see retireActivityIdentities for why they
	// cannot be left behind. The noise act keeps them as its tombstone.
	if !act.keepsMessageIdentity {
		if err := retireActivityIdentities(ctx, tx, []ids.UUID{id}); err != nil {
			return err
		}
	}
	if err := purgeTranscriptReadings(ctx, tx, []ids.UUID{id}); err != nil {
		return err
	}
	if err := redactApprovalsCitingActivities(ctx, tx, []ids.UUID{id}, act.approvalWithdrawal, act.cause); err != nil {
		return err
	}
	if err := redactEvidenceQuoting(ctx, tx, []ids.UUID{id}, act.collateralReason, act.cause); err != nil {
		return err
	}
	if err := eraseAttachments(ctx, tx, e.blob, act.collateralReason, act.cause, `entity_type = 'activity' AND entity_id = $1`, id); err != nil {
		return err
	}
	if err := clearExtensionRows(ctx, tx, e.extensions, act.collateralReason, act.cause,
		map[extdecl.RecordKind][]ids.UUID{extdecl.Activity: {id}}); err != nil {
		return err
	}
	return redactDeliveries(ctx, tx, []ids.UUID{id}, erasedActivitySubject)
}

// PurgeContentDerivedFromNoiseTx destroys everything the text of hidden noise
// mail left behind, on the caller's transaction. The capture sweep nulls the
// messages' own columns and calls this in the same transaction.
//
// Exported for that sweep because it lives in another module. It runs the same
// list as every arm here, so a table added to that list reaches noise mail too.
func (e *Eraser) PurgeContentDerivedFromNoiseTx(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) error {
	for _, id := range activityIDs {
		if err := e.purgeContentDerivedFrom(context.WithValue(ctx, messagePurgeKey{}, id), tx, id, aNoiseVerdictHid); err != nil {
			return err
		}
	}
	return nil
}

// erasureAct is what one arm records on everything it destroys collaterally:
// the reason a pending proposal was withdrawn, the reason an attachment was
// destroyed, and the cause stamped on the audit evidence.
// The attachment's reason also goes on each stage-evidence quotation it clears.
//
// The two acts are declared here rather than passed as three loose strings so
// that a third arm has to say which of them it is, and so that a reader
// comparing the tombstones on one record can see the whole vocabulary at once.
//
// The delivery subject is NOT part of this. It is the same word for both,
// because it names the state of the message — the text is gone — rather than
// the reason it went, and a reader of a mailbox is owed the first.
type erasureAct struct {
	approvalWithdrawal string
	collateralReason   string
	cause              string
	// keepsMessageIdentity keeps the Message-ID and reply links of the message.
	// Only the noise act sets it: they are the tombstone that tells a later
	// arrival of the same message it was already judged and destroyed.
	keepsMessageIdentity bool
}

var (
	aLegalHoldEnded = erasureAct{
		approvalWithdrawal: ErasedSourceWithdrawal,
		collateralReason:   "legal hold ended: the postponed content erasure was completed",
		cause:              "legal_hold_ended",
	}
	// theClockRanOut is the nightly retention pass and a statutory floor
	// expiring. Both are the same act by the same actor: time.
	theClockRanOut = erasureAct{
		approvalWithdrawal: AgedOutSourceWithdrawal,
		collateralReason:   "retention: the record's content was erased",
		cause:              causeRetention,
	}
	// aControllerDecided is a restriction released by hand. It completes the
	// Art. 17 request the restriction suspended, and the cause it stamps is the
	// same one ReleaseRestriction writes on its own audit row — one spelling,
	// because the collateral rows and the decision row describe one act.
	aControllerDecided = erasureAct{
		approvalWithdrawal: ReleasedSourceWithdrawal,
		collateralReason:   "controller release: the record's content was erased",
		cause:              causeControllerRelease,
	}
	// aControllerReviewedArchive is a controller deleting archived records
	// whose purpose has ended. Nothing reaches it on a schedule.
	aControllerReviewedArchive = erasureAct{
		approvalWithdrawal: ReleasedSourceWithdrawal,
		collateralReason:   "archive review: the controller deleted the record's content",
		cause:              causeArchiveReview,
	}
	// aNoiseVerdictHid is the capture sweep destroying mail a noise verdict hid
	// and nobody brought back within the undo window.
	aNoiseVerdictHid = erasureAct{
		approvalWithdrawal:   NoiseSourceWithdrawal,
		collateralReason:     "noise disposition: the content of the message was erased",
		cause:                causeNoiseDisposition,
		keepsMessageIdentity: true,
	}
)

func purgeActivityIndexes(ctx context.Context, tx pgx.Tx, activities []ids.UUID) error {
	if len(activities) == 0 {
		return nil
	}
	if err := redactReportingSource(ctx, tx, "activity", activities); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM embedding WHERE entity_type = 'activity' AND entity_id = ANY($1)`, activities); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `DELETE FROM field_provenance WHERE object_type = 'activity' AND object_id = ANY($1)`, activities)
	return err
}
