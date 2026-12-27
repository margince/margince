// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

// Destroying named records on a contact's own authority, rather than on a
// policy's.
//
// Retention destroys what a POLICY says is too old. This destroys what an
// OWNER says was never the business's to hold: the mail their own mailbox
// brought in from a doctor, a school, a family member. The two arrive at the
// same place — the message text, its provider original, its vectors, its
// attachments, everything derived from it — and they must arrive there by the
// same code, because a second destruction path is how one of them quietly stops
// destroying something.
//
// So this reuses the retention executors verbatim and differs in exactly two
// ways: WHO decided (an owner, not a policy) and WHICH records (a list the
// caller computed, not a query over an age). Both differences ride the audit
// row, so a governance read can tell them apart.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/corefeatures"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/retentionscope"
)

// PurgeReason names why an owner is destroying records, recorded on every audit
// row the purge writes. A closed set: an audit trail whose reason is free text
// cannot be read by anything but a human.
type PurgeReason string

const (
	// PurgeOwnerRule is an owner acting on their own exclusion rule — "keep
	// this sender out for good".
	PurgeOwnerRule PurgeReason = "owner_rule"
	// PurgePersonalVerdict is the automatic path: a sender the classifier
	// judged personal, after the undo window closed.
	PurgePersonalVerdict PurgeReason = "personal_verdict"
	// PurgeWorkspaceRule is an ADMIN acting on a rule that belongs to the
	// workspace, destroying every seat's matching mail rather than their own.
	// Its own reason because the audit row is the only surviving record of a
	// destruction that reached across colleagues' mailboxes, and "owner_rule"
	// would tell an auditor one seat destroyed mail of their own.
	PurgeWorkspaceRule PurgeReason = "workspace_rule"
	// PurgeMailboxDeletion is the owner deleting the message at the provider:
	// the copy in Gmail or Outlook is gone, and the connector reported it. Its
	// own reason because the act happened OUTSIDE this product — an auditor
	// reading "owner_rule" would look for a rule that was never written, and
	// the trail would name the wrong decision.
	PurgeMailboxDeletion PurgeReason = "mailbox_deletion"
	// PurgeForwardExpired is a held forward nobody filed within its window.
	PurgeForwardExpired PurgeReason = "forward_expired"
)

// requireActivityPurge is the authority to destroy captured mail: a contact's
// own act or a named system pass carrying out a decision a contact already made,
// never an agent, which has no standing to destroy correspondence. RequireHuman
// reads no grant at all, so on its own it would let a read-only seat destroy
// mail; the object grant is what the sibling that erases a contact takes too.
func requireActivityPurge(ctx context.Context) error {
	if err := auth.RequireHuman(ctx); err != nil {
		return err
	}
	return auth.Require(ctx, "activity", principal.ActionDelete)
}

// requireContactAnonymise is the same grant the subject-request eraser takes for
// the same act.
func requireContactAnonymise(ctx context.Context) error {
	if err := auth.RequireHuman(ctx); err != nil {
		return err
	}
	return auth.Require(corefeatures.RetainedDataContext(ctx), "contact", principal.ActionDelete)
}

// CheckPurgeAuthority asks what a purge will ask when it runs: the mail grant
// always, and the contact grant when it will anonymise contacts. A preview takes
// it too, so it refuses where the confirm would instead of promising a
// destruction the caller then cannot make.
func (s *RetentionService) CheckPurgeAuthority(ctx context.Context, anonymising bool) error {
	if err := requireActivityPurge(ctx); err != nil {
		return err
	}
	if anonymising {
		return requireContactAnonymise(ctx)
	}
	return nil
}

// PurgeActivities uses retention's executor so statutory holds and derived
// content receive the same checks as other erasure paths.
func (s *RetentionService) PurgeActivities(ctx context.Context, ids []ids.UUID, reason PurgeReason) (int, error) {
	return s.PurgeActivitiesIf(ctx, ids, reason, nil)
}

// ActivityStillPurgeable rechecks an external claim while the activity is locked.
type ActivityStillPurgeable func(context.Context, pgx.Tx, ids.UUID) (bool, error)

// PurgeActivitiesIf shares the erase transaction with the caller's final check.
func (s *RetentionService) PurgeActivitiesIf(ctx context.Context, ids []ids.UUID, reason PurgeReason, check ActivityStillPurgeable) (int, error) {
	// Gated here, not only at the seam that assembles the purge: this is
	// exported, so a second caller can reach it.
	if err := requireActivityPurge(ctx); err != nil {
		return 0, err
	}
	destroyed := 0
	for _, id := range ids {
		kept, err := s.purgeOneActivity(ctx, id, reason, check)
		if err != nil {
			return destroyed, fmt.Errorf("privacy: purging a captured message: %w", err)
		}
		if !kept {
			destroyed++
		}
	}
	return destroyed, nil
}

// purgeOneActivity runs the retention module's own activity/erase executor and
// audits it as an owner's act. kept reports a message a hold or the floor now in
// force shields, or a row already gone. Both leave nothing to erase.
func (s *RetentionService) purgeOneActivity(ctx context.Context, id ids.UUID, reason PurgeReason, check ActivityStillPurgeable) (kept bool, err error) {
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		// Links before the activity, the order the archive deletion locks in.
		if _, err := tx.Exec(ctx, retentionscope.LockHeldLinks("$1"), id); err != nil {
			return err
		}
		var locked ids.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM activity
 WHERE id = @id AND restricted_at IS NULL FOR UPDATE`, pgx.NamedArgs{"id": id}).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			kept = true
			return nil
		}
		if err != nil {
			return err
		}
		if check != nil {
			allowed, err := check(ctx, tx, id)
			if err != nil {
				return err
			}
			if !allowed {
				kept = true
				return nil
			}
		}
		// The SAME executor retention runs. It nulls the text, then calls
		// purgeContentDerivedFrom for the provider original, the vectors, the
		// attachments, the delivery copies and the field provenance — the list
		// that used to exist twice and was missing two entries in one copy.
		ctx = context.WithValue(ctx, messagePurgeKey{}, id)
		if err := s.eraseActivityContent(ctx, tx, id); err != nil {
			if errors.Is(err, errKeptByFloor) {
				kept = true
				return nil
			}
			return err
		}
		// Audited under `erase`, the same closed verb retention uses, so the
		// governance read and the field-history scrub boundary treat the two
		// identically. What distinguishes them is the evidence: no policy, and
		// a reason naming the owner's decision.
		//
		// No addresses and no subject in the evidence. The audit row outlives
		// the message on purpose, and a purge that recorded who was written to
		// would leave the very fact the owner was destroying.
		// Spelled as a literal for the audit gate; see anonymiseOneContact.
		evidence := map[string]any{
			evidenceKeyRetentionAction: actionErase, "purge_reason": string(reason),
		}
		bindMessagePurge(ctx, evidence)
		auditID, err := storekit.AuditWithEvidence(ctx, tx, "erase", "activity", id, nil, nil, evidence)
		if err != nil {
			return err
		}
		if err := storekit.RedactAuditHistory(ctx, tx, auditID); err != nil {
			return err
		}
		return storekit.EmitEventForEntity(ctx, tx, auditID, "activity", id,
			retentionAppliedPayload(eventsapi.RetentionAppliedErase, nil, nil))
	})
	return kept, err
}

// AnonymiseContacts strips the identifying columns from the named contacts, on an
// owner's authority.
//
// Anonymised, never deleted. A contact row is referenced by activities, links
// and aggregates that a colleague may legitimately still hold, and deleting it
// would either cascade into their work or leave it pointing at nothing. What
// goes is what identifies the human: the name, the addresses, the profile
// fields. What stays is a tombstone the rest of the graph can keep referring
// to.
//
// The SAME executor retention's contact/anonymize action runs, for the same
// reason PurgeActivities shares its own: two ways to anonymise a contact is one
// way too many, and the one that gets less use is the one that quietly stops
// covering a column.
//
// The caller chose the contacts in an earlier transaction, and somebody may
// have worked on one since. stillPurgeable asks again inside each contact's own
// transaction, under its row lock, and a contact it refuses is skipped. The
// count is the contacts actually anonymised.
func (s *RetentionService) AnonymiseContacts(
	ctx context.Context, contacts []ids.UUID, reason PurgeReason, stillPurgeable ContactStillPurgeable,
) (int, error) {
	if err := requireContactAnonymise(ctx); err != nil {
		return 0, err
	}
	done := 0
	for _, id := range contacts {
		anonymised, err := s.anonymiseOneContact(ctx, id, reason, stillPurgeable)
		if err != nil {
			return done, fmt.Errorf("privacy: anonymising a purged contact: %w", err)
		}
		if anonymised {
			done++
		}
	}
	return done, nil
}

// ContactStillPurgeable answers, inside the anonymisation's transaction, whether
// a contact chosen earlier may still be anonymised.
type ContactStillPurgeable func(ctx context.Context, tx pgx.Tx, id ids.UUID) (bool, error)

func (s *RetentionService) anonymiseOneContact(
	ctx context.Context, id ids.UUID, reason PurgeReason, stillPurgeable ContactStillPurgeable,
) (bool, error) {
	anonymised := false
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		// The stop lock before the row lock, the order a stop writer takes them
		// in. A stop recorded meanwhile is pinned here, or written after.
		if err := storekit.LockStopKey(ctx, tx, id.String()); err != nil {
			return err
		}
		if err := storekit.LockSubjectsStopAddresses(ctx, tx, id); err != nil {
			return err
		}
		// The row lock next, so an edit cannot land between the answer and the
		// scrub. A tag, list membership or note waits on it too: each writer
		// holds the contact FOR SHARE, or through activity_link's foreign key.
		var held bool
		if err := tx.QueryRow(ctx, `SELECT legal_hold FROM contact WHERE id = $1 FOR UPDATE`, id).Scan(&held); errors.Is(err, pgx.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		if held {
			return nil
		}
		ok, err := stillPurgeable(ctx, tx, id)
		if err != nil || !ok {
			return err
		}
		anonymised = true
		if err := anonymizeContactRecord(ctx, tx, id, s.eraser); err != nil {
			return err
		}
		// The verb spelled as a literal, not through the constant: the audit
		// gate reads call sites to tell an `update` (which must carry a
		// before-image) from a scrub verb (which must not), and a constant is
		// something it cannot resolve.
		auditID, err := storekit.AuditWithEvidence(ctx, tx, "anonymize", "contact", id, nil, nil, map[string]any{
			evidenceKeyRetentionAction: actionAnonymize, "purge_reason": string(reason),
		})
		if err != nil {
			return err
		}
		if err := storekit.RedactAuditHistory(ctx, tx, auditID); err != nil {
			return err
		}
		return storekit.EmitEventForEntity(ctx, tx, auditID, "contact", id,
			retentionAppliedPayload(eventsapi.RetentionAppliedAnonymize, nil, nil))
	})
	return anonymised && err == nil, err
}

// StatutoryFloorClause is the shield every destructive activity path applies,
// handed out so a selection assembled OUTSIDE this module applies the same one.
//
// The predicate lives in retention_floor.go, and its comment says what happens
// when a path skips it: correspondence the nightly evaluator
// refuses to touch for six years gets destroyed anyway — a GoBD floor bypass.
// The capture purge is such a path, and it cannot import this module, so the
// clause travels to it rather than being written a second time.
//
// Held by: TestTheStatutoryFloorIsSpelledOnce (backend/gates/statutoryfloorsingle_test.go),
// which fails when a second file spells the window comparison.
//
// The returned fragment is the POSITIVE form: it is TRUE for an activity
// aliased `a` that the law still requires this installation to keep. A caller
// deciding what it may destroy negates it; a caller deciding what to withhold
// uses it as it stands. It expects the floor policy as the next two positional
// arguments, in that order; FloorPolicy.ShieldArgs supplies them.
func StatutoryFloorShield(currentArg, carriedArg int) string {
	return handelsbriefShielded(currentArg, carriedArg)
}
