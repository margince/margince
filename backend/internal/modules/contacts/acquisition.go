// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Why a contact exists, recorded where the contact is created.
//
// contact.source already says where a record came from — "manual", "capture", an
// import — and that is routinely mistaken for permission. It answers who typed
// it in, not what the contact did. A contact a rep entered from a business card
// and a contact who filled in a form are both `manual` to that column, and
// nothing on either row says which of them asked to hear from us.
//
// These kinds record the ACT instead, and they are deliberately not lawful
// bases: each names something that happened, which a basis would later be
// argued from. Keeping the two apart is the whole point — "they filled in a
// form" is a fact, "we may market to them" is a conclusion, and a vocabulary
// that mixed them would let a creation surface assert the conclusion.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// The closed vocabulary of how a contact was obtained.
const (
	// AcquiredSubjectInitiated is the strongest: they wrote to us first.
	AcquiredSubjectInitiated = "subject_initiated"
	// AcquiredCustomerContract is a contact on a live customer relationship.
	AcquiredCustomerContract = "customer_contract"
	// AcquiredRequestedQuoteOrMeeting is somebody who asked for something.
	AcquiredRequestedQuoteOrMeeting = "requested_quote_or_meeting"
	// AcquiredInPersonPermission is a conversation somebody recorded by hand.
	AcquiredInPersonPermission = "in_person_permission"
	// AcquiredReferral is a third party naming them.
	AcquiredReferral = "referral"
	// AcquiredEventOrForm is a form, booking or event registration.
	AcquiredEventOrForm = "event_or_form"
	// AcquiredPublicOrBusinessSource is a directory, a website, a public profile.
	AcquiredPublicOrBusinessSource = "public_or_business_source"
	// AcquiredPurchasedOrImported is a list somebody brought in.
	AcquiredPurchasedOrImported = "purchased_or_imported"
	// AcquiredUnknownLegacy is the honest answer where the door cannot say.
	//
	// It exists so a creation path that does not know is not forced to guess.
	// Writing nothing would be worse: the absence of a row reads as "nobody has
	// looked", which is exactly what this one says out loud, and it keeps the
	// census over creation doors complete.
	AcquiredUnknownLegacy = "unknown_legacy"
	// AcquiredCRMMigration is a contact carried over from the CRM the
	// installation used before. That system held it under its own notice duty,
	// so the move opens none here. Recorded by every create stamped with the
	// reserved import namespace (provenance.ReservedSourceSystem), which only a
	// declared importer may write.
	AcquiredCRMMigration = "crm_migration"
	// AcquiredMailboxHistory is somebody a company mailbox already held mail
	// with before that mailbox was connected: a seat wrote to them, or a
	// received message named them on To or Cc. The correspondence was
	// the controller's before this system read it, so reading it opens no
	// notice duty: the crm_migration reasoning, for a mailbox.
	AcquiredMailboxHistory = "mailbox_history"
)

// Acquisition is what a creation door says about why this contact exists, and
// when.
//
// The table also carries columns for the source entity and the purpose a
// surface claimed. No door populates those yet, and a Go field with no writer
// is a shape callers can pass that nothing produces, so they arrive with the
// door that has something to put in them.
type Acquisition struct {
	// Kind is one of the constants above. Empty means the door did not say,
	// and recordAcquisition writes unknown_legacy rather than nothing.
	Kind string
	// OccurredAt records the acquisition or captured activity time when known.
	// An unknown source needs review; capture time only bounds a confirmed indirect duty.
	OccurredAt *time.Time
	// StatedSource is where the user creating the contact by hand said it
	// came from, and Note their own words beside it. Both reach the contact's
	// privacy page, and acquisitionForCreate derives Kind from the source.
	StatedSource string
	Note         string
}

// statedAcquisition checks what the create request says about its source.
// "other" says nothing on its own, so it needs the note.
func statedAcquisition(source *crmcontracts.ContactStatedSource, note *string) (Acquisition, error) {
	var out Acquisition
	if note != nil {
		out.Note = strings.TrimSpace(*note)
		if err := httperr.RequireWithin("acquisition_note", out.Note, 500); err != nil {
			return Acquisition{}, err
		}
	}
	if source == nil || *source == "" {
		return out, nil
	}
	if !source.Valid() {
		return Acquisition{}, httperr.Validation("acquisition_source", "invalid",
			"pick met in person, business card, referral, website or other")
	}
	if *source == crmcontracts.ContactStatedSourceOther && out.Note == "" {
		return Acquisition{}, httperr.Validation("acquisition_note", "required",
			"say where the contact came from when the source is other")
	}
	out.StatedSource = string(*source)
	return out, nil
}

// recordAcquisition writes one evidence row beside a contact that was just
// created, on the same transaction.
//
// Called from createContact, which every production creation door goes through,
// so a new door gets this without knowing it exists — and a door that says
// nothing still leaves a row saying nobody knows, rather than leaving the
// question unasked.
func recordAcquisition(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, in Acquisition, capturedBy string) error {
	in = normalizedAcquisition(in)
	var entity *ids.UUID
	if user := storekit.SenderOf(ctx); !user.IsZero() {
		resolved, err := storekit.LegalEntityOf(ctx, tx, user)
		if err != nil {
			return err
		}
		entity = &resolved
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO contact_acquisition_evidence (contact_id, kind, occurred_at, captured_by, legal_entity_id, stated_source, note)
		VALUES (@contact, @kind, @occurred, @actor, @entity, nullif(@stated, ''), nullif(@note, ''))`,
		pgx.StrictNamedArgs{
			contactKey: contactID, acquisitionKindField: in.Kind, "occurred": in.OccurredAt, actorKey: capturedBy,
			"entity": entity, "stated": in.StatedSource, "note": in.Note,
		}); err != nil {
		return fmt.Errorf("contacts: recording how this contact was acquired: %w", err)
	}
	return nil
}

// AcquisitionSource is the kind of record a piece of acquisition evidence cites.
// The schema CHECK on contact_acquisition_evidence.source_entity_type is held
// equal to this set. Only a mail is written today; consent reads evidence that
// cites a deal.
type AcquisitionSource string

// The kinds of record acquisition evidence cites.
const (
	AcquisitionSourceActivity AcquisitionSource = "activity"
	AcquisitionSourceDeal     AcquisitionSource = "deal"
)

const acquisitionActivityEntity = string(AcquisitionSourceActivity)

// The named arguments for the contact a write is about and the seat it records
// as its author.
const (
	contactKey = "contact"
	actorKey   = "actor"
)

// RecordSubjectWroteTx records, once, that an existing contact has written to
// us — evidence that arrived after the contact was created.
//
// A mailbox backfill can mint a contact from our own reply and capture their
// first mail minutes later, so the acquisition written at creation says the
// source was unknown when it was the contact themselves. This adds the
// subject_initiated row the creation would have written had the mails been read
// in order; the earlier row stays, because it is a true record of what was
// known then. A contact that already holds one gets no second.
//
// Its own statement rather than recordAcquisition, which belongs to creation
// alone: this row names the MAIL that evidences it (source_entity_type/id), so
// a later dispute can open the message the settled duty rests on. The existence
// check and the insert are one statement; the caller holds the contact's
// acquisition rows locked, which is what serializes two deliveries of it.
func RecordSubjectWroteTx(
	ctx context.Context, tx pgx.Tx, contactID ids.ContactID, mail ids.UUID, sent time.Time, capturedBy string,
) error {
	var proof ids.UUID
	err := tx.QueryRow(ctx, `
 INSERT INTO contact_acquisition_evidence
 (contact_id, kind, source_entity_type, source_entity_id, occurred_at, captured_by)
 SELECT @proof_contact, @kind, @proof_entity, @mail, @sent, @actor
 WHERE NOT EXISTS (SELECT 1 FROM contact_acquisition_evidence WHERE contact_id = @proof_contact AND kind = @kind)
 RETURNING id`, pgx.NamedArgs{"proof_contact": contactID, "proof_entity": acquisitionActivityEntity, acquisitionKindField: AcquiredSubjectInitiated, "mail": mail, "sent": sent, actorKey: capturedBy}).Scan(&proof)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("contacts: record direct sender evidence: %w", err)
	}
	// The event catalog has no source-proof event, and contact.updated would
	// describe a contact field that did not change.
	_, err = storekit.Audit(ctx, tx, "create", "contact_acquisition_evidence", proof, nil,
		map[string]any{acquisitionKindField: AcquiredSubjectInitiated, "source_entity_type": acquisitionActivityEntity, "source_entity_id": mail, "occurred_at": sent})
	return err
}

// statedSourceKinds is the kind each stated source records. A meeting and a
// card handed over are direct contact. "other" has no kind, so the contact
// opens a source review.
var statedSourceKinds = map[crmcontracts.ContactStatedSource]string{
	crmcontracts.ContactStatedSourceMetInPerson:  AcquiredInPersonPermission,
	crmcontracts.ContactStatedSourceBusinessCard: AcquiredInPersonPermission,
	crmcontracts.ContactStatedSourceReferral:     AcquiredReferral,
	crmcontracts.ContactStatedSourceWebsite:      AcquiredPublicOrBusinessSource,
}

// acquisitionForCreate is the acquisition a typed create records. A kind the
// caller declared wins. Next comes the reserved import namespace, which only a
// declared importer may write: a contact carried over from the CRM used before.
// Last, the source the creator stated sets it.
func acquisitionForCreate(ctx context.Context, in CreateContactInput) Acquisition {
	out := in.Acquisition
	switch {
	case out.Kind != "":
	case in.SourceSystem != nil && provenance.ReservedSourceSystem(*in.SourceSystem):
		out.Kind = AcquiredCRMMigration
	// Only a user can say they met a contact. An agent's or a bulk write's stated
	// source is kept for the review, which still opens.
	case claimedByHuman(ctx):
		out.Kind = statedSourceKinds[crmcontracts.ContactStatedSource(out.StatedSource)]
	}
	return out
}

func normalizedAcquisition(in Acquisition) Acquisition {
	if in.Kind == "" {
		in.Kind = AcquiredUnknownLegacy
	}
	return in
}
