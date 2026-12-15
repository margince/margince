// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// A member's standing statement that they know a contact personally. It is the
// basis for that member's own one-to-one business mail to that contact, with no
// time window, until the member takes it back.
//
// It is a consent_qualifying_event row of kind known_personally, kept out of
// handRecordedKinds on purpose. That map feeds qualifyingRecordsSQL, which every
// reader of recorded evidence shares, and a row there would count for every
// colleague and expire with the reply window. Only correspondenceVerdict and the
// list batch read this kind, each through knownPersonallySQL, and only for the
// member sending. It also never reaches the follow-up validators: it says the
// member knows the contact, not that the contact asked to hear from them.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// KindKnownPersonally is the kind of a member's mark on a contact.
const KindKnownPersonally = storekit.KnownPersonallyKind

// markerOf is the captured_by value of a member's mark. An agent working for the
// member writes the member's id, so the member's own sends and their agent's
// read the same row (storekit.SenderOf).
func markerOf(member ids.UUID) string { return principal.HumanIDPrefix + member.String() }

// knownPersonallySQL is "row alias is this member's live mark on its contact,
// recorded for this sending entity". The caller adds the contact condition.
func knownPersonallySQL(alias, member, entity string) string {
	return alias + `.kind = '` + KindKnownPersonally + `' AND ` + alias + `.retracted_at IS NULL AND ` +
		alias + `.captured_by = ` + member + ` AND ` + recordedEntitiesSQL(alias+".recorded_for_entities", entity)
}

// knownPersonallyMark reads the mark the sending member holds on the contact.
//
// The member comes from the send (MarketingContext.Member), not from ctx: a
// queued delivery is decided again under a system principal, and it must give
// the answer staging gave. A send with no member, and a message that has any
// other addressee, sees none. A message frozen for an entity the member no
// longer sends for sees none either, because the mark was made for their seat.
func knownPersonallyMark(ctx context.Context, tx pgx.Tx, contactID string, address *string, marketing MarketingContext) (QualifyingEvent, bool, error) {
	member := marketing.Member
	if member.IsZero() || !marketing.OneToOne {
		return QualifyingEvent{}, false, nil
	}
	current, err := storekit.LegalEntityOf(ctx, tx, member)
	if err != nil {
		return QualifyingEvent{}, false, err
	}
	entity := marketing.SendingEntity
	if entity.IsZero() {
		entity = current
	}
	if entity != current {
		return QualifyingEvent{}, false, nil
	}
	var event QualifyingEvent
	var note string
	err = tx.QueryRow(ctx, `
		SELECT occurred_at, note FROM consent_qualifying_event q
		WHERE q.contact_id = $1 AND `+knownPersonallySQL("q", "$2", "$3")+`
		  AND ($4::text IS NULL OR `+requestCoversSQL("q.recorded_for_addresses", "$4")+`)
		ORDER BY occurred_at DESC
		LIMIT 1`, contactID, markerOf(member), entity, address).Scan(&event.OccurredAt, &note)
	if errors.Is(err, pgx.ErrNoRows) {
		return QualifyingEvent{}, false, nil
	}
	if err != nil {
		return QualifyingEvent{}, false, fmt.Errorf("read the known-personally mark: %w", err)
	}
	event.Kind, event.Note = KindKnownPersonally, note
	return event, true, nil
}

// MarkKnownPersonally records that the member acting knows the contact
// personally, with their reason. Marking again while a mark stands returns it
// unchanged and writes nothing more.
func (s *Store) MarkKnownPersonally(ctx context.Context, contactID ids.ContactID, reason string) (QualifyingEvent, error) {
	note := strings.TrimSpace(reason)
	if note == "" {
		return QualifyingEvent{}, &InvalidQualifyingEventError{
			Field: fieldNote, Reason: "say in your own words how you know them; that is the evidence",
		}
	}
	if len([]rune(note)) > noteMaxRunes {
		return QualifyingEvent{}, &InvalidQualifyingEventError{
			Field: fieldNote, Reason: fmt.Sprintf("keep it under %d characters", noteMaxRunes),
		}
	}
	member, err := requireMarkingMember(ctx)
	if err != nil {
		return QualifyingEvent{}, err
	}
	var out QualifyingEvent
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		out, err = s.writeKnownPersonallyTx(ctx, tx, contactID, member, note)
		return err
	})
	return out, err
}

// requireMarkingMember is the gate both verbs share: a human, or an agent on a
// human's passport, with update authority on contacts. It answers the member.
func requireMarkingMember(ctx context.Context) (ids.UUID, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return ids.Nil, err
	}
	if err := requireUpdateOnSubject(ctx, entityContact); err != nil {
		return ids.Nil, err
	}
	member := storekit.SenderOf(ctx)
	if member.IsZero() {
		return ids.Nil, apperrors.ErrPermissionDenied
	}
	return member, nil
}

func (s *Store) writeKnownPersonallyTx(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, member ids.UUID, note string) (QualifyingEvent, error) {
	if err := auth.HoldWritableLive(ctx, tx, entityContact, contactID.UUID); err != nil {
		return QualifyingEvent{}, err
	}
	entity, err := qualifyingWriterEntity(ctx, tx, nil)
	if err != nil {
		return QualifyingEvent{}, err
	}
	out := QualifyingEvent{Kind: KindKnownPersonally}
	err = tx.QueryRow(ctx, `
		SELECT id::text, occurred_at, note FROM consent_qualifying_event q
		WHERE q.contact_id = $1 AND `+knownPersonallySQL("q", "$2", "$3")+`
		ORDER BY occurred_at DESC LIMIT 1`, contactID, markerOf(member), entity).Scan(&out.ID, &out.OccurredAt, &out.Note)
	if err == nil {
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return QualifyingEvent{}, fmt.Errorf("consent: reading the mark already on file: %w", err)
	}
	out.OccurredAt, out.Note = s.now(), note
	if err := tx.QueryRow(ctx, `
		INSERT INTO consent_qualifying_event
		  (contact_id, kind, note, occurred_at, source, captured_by, recorded_for_entities)
		VALUES (@subject, @kind, @note, @occurred, @source, @actor, ARRAY[@legal_entity_id]::uuid[])
		RETURNING id::text`,
		pgx.StrictNamedArgs{
			fieldSubject: contactID, fieldKind: KindKnownPersonally, fieldNote: note, exchangeOccurredArg: out.OccurredAt,
			carrySourceArg: handRecordedSource(ctx), exchangeActorArg: markerOf(member), exchangeEntityField: entity,
		}).Scan(&out.ID); err != nil {
		return QualifyingEvent{}, fmt.Errorf("consent: recording that the member knows the contact: %w", err)
	}
	_, err = storekit.AuditEvent(ctx, tx, "update", entityContact, contactID.UUID, map[string]any{
		storekit.AuditKeyMarkSet:    KindKnownPersonally,
		exchangeEntityField:         entity,
		storekit.AuditKeyMemberNote: note,
	})
	return out, err
}

// UnmarkKnownPersonally takes back the mark the member acting holds on the
// contact. A colleague's mark is not theirs to remove, and answers not found.
func (s *Store) UnmarkKnownPersonally(ctx context.Context, contactID ids.ContactID) error {
	member, err := requireMarkingMember(ctx)
	if err != nil {
		return err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		return retractKnownPersonallyTx(ctx, tx, contactID, member, by)
	})
}

func retractKnownPersonallyTx(ctx context.Context, tx pgx.Tx, contactID ids.ContactID, member ids.UUID, by string) error {
	if err := auth.HoldWritableLive(ctx, tx, entityContact, contactID.UUID); err != nil {
		return err
	}
	var note string
	err := tx.QueryRow(ctx, `
		UPDATE consent_qualifying_event q SET retracted_at = now(), retracted_by = @actor
		WHERE q.contact_id = @subject AND q.kind = @kind AND q.retracted_at IS NULL AND q.captured_by = @marker
		RETURNING q.note`, pgx.StrictNamedArgs{
		exchangeActorArg: by, fieldSubject: contactID, fieldKind: KindKnownPersonally, "marker": markerOf(member),
	}).Scan(&note)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("consent: taking back the known-personally mark: %w", err)
	}
	_, err = storekit.AuditEvent(ctx, tx, "update", entityContact, contactID.UUID, map[string]any{
		storekit.AuditKeyMarkRetracted: KindKnownPersonally,
		storekit.AuditKeyMemberNote:    note,
	})
	return err
}
