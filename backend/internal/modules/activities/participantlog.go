// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Participants for a HAND-LOGGED activity (ACT-DDL-3 / ADR-0078).
//
// Capture stamps participants for mail it ingests. A rep who logs a call or a
// meeting themselves goes through this path instead, and it has to record the
// same fact or the two halves of the timeline answer "who was in it"
// differently — which would show up as a colleague's relationship silently
// depending on HOW the conversation was recorded.
//
// Both ends are known here without inference. The human logging it is the
// authenticated principal, and the counterparty is whichever contact the caller
// linked — a link the store has already put through the row-scope gate.

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// The activity kinds and the link entity type this file names, as constants so
// a typo is a compile error rather than a participant row that silently never
// gets written.
const (
	linkEntityContact  = "contact"
	linkEntityCompany  = "company"
	linkEntityDeal     = "deal"
	linkEntityLead     = "lead"
	linkEntityActivity = "activity"
	linkEntityProject  = "project"
)

// stampLoggedParticipants records who was in a hand-logged interaction: the
// human who logged it, the colleagues named as attending, and the linked contacts.
//
// It is silent for a non-interaction kind and for an activity with no contact
// link — an unlinked note is a workspace-shared thought, not a conversation
// with anybody.
func stampLoggedParticipants(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, in LogActivityInput) error {
	if !relstrength.IsParticipantKind(in.Kind) {
		return nil
	}
	stamp := loggedStamp{direction: in.Direction, links: in.Links, envelope: suppliedEnvelope(in), sender: in.SenderContactID}
	ourSide := loggedOurSide(ctx, in)
	if err := stampLoggedCounterparties(ctx, tx, activityID, stamp, ourSide); err != nil {
		return err
	}
	return stampLoggedColleagues(ctx, tx, activityID, in.AttendeeUserIDs, ourSide)
}

// loggedOurSide is the seat a logged interaction names as our side, or ids.Nil
// for nobody.
//
// A row that names its source author was not logged by the caller: an import
// writes another system's history, and the caller is whoever ran the import.
// Our side is then the author's seat when the source names one, and nobody when
// it names only an author with no seat here (an inbound mail's external sender,
// a departed rep the source spelled by name). The backfill skips these rows for
// the same reason (participantbackfill.go, class 3).
func loggedOurSide(ctx context.Context, in LogActivityInput) ids.UUID {
	if in.Author.AuthorID != nil {
		return *in.Author.AuthorID
	}
	if in.Author.AuthorName != nil || isImportedActivity(in) {
		return ids.Nil
	}
	actor, ok := principal.Actor(ctx)
	if !ok {
		// A logging path with no human behind it (a system backfill) records no
		// our-side participant. The contact side still stands, so the timeline
		// keeps what it knows.
		return ids.Nil
	}
	return actor.UserID
}

func isImportedActivity(in LogActivityInput) bool {
	return in.SourceSystem != nil && provenance.ImporterNamespace(*in.SourceSystem)
}

// loggedStamp is what one logged interaction says about who was in it.
type loggedStamp struct {
	direction *string
	links     []ActivityLinkInput
	// envelope is the address headers a logged email stated; nil when it
	// stated none.
	envelope *mailParticipants
	// sender is the linked contact the caller named as the author; nil when
	// they named none.
	sender *ids.UUID
}

// namesAsSender reports whether contact wrote an inbound activity that states
// no headers. A group chat linked to several contacts has no author unless the
// caller names one. A request from one member is no request from the others.
func (s loggedStamp) namesAsSender(contact ids.UUID, linkedContacts int) bool {
	if s.sender != nil {
		return *s.sender == contact
	}
	return linkedContacts == 1
}

// suppliedEnvelope is the logged email's From/To/Cc, normalised, or nil for
// any other kind and for an email that names no address.
func suppliedEnvelope(in LogActivityInput) *mailParticipants {
	if in.Kind != string(crmcontracts.ActivityKindEmail) || (in.EmailFrom == "" && len(in.EmailTo) == 0 && len(in.EmailCc) == 0) {
		return nil
	}
	normalize := func(addrs []string) []string {
		out := make([]string, 0, len(addrs))
		for _, addr := range addrs {
			out = append(out, normalizeAddress(addr))
		}
		return out
	}
	return &mailParticipants{From: normalizeAddress(in.EmailFrom), To: normalize(in.EmailTo), Cc: normalize(in.EmailCc)}
}

// stampLoggedCounterparties writes the rows, with the roles the direction
// implies — our side sends on outbound and receives on inbound, mirroring
// exactly what capture stamps, so a logged call and a captured mail fold
// through the same arithmetic.
func stampLoggedCounterparties(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, stamp loggedStamp, userID ids.UUID) error {
	ourRole, _ := counterpartyRoles(stamp.direction)
	if userID != ids.Nil {
		if err := insertLoggedParticipant(ctx, tx, activityID, ourRole, &userID, nil); err != nil {
			return err
		}
	}
	roles, err := stampedContactRoles(ctx, tx, stamp)
	if err != nil {
		return err
	}
	for _, seat := range roles {
		if err := insertLoggedParticipant(ctx, tx, activityID, seat.role, nil, &seat.contact); err != nil {
			return err
		}
	}
	return nil
}

// contactRole is the role one linked contact holds on an interaction.
type contactRole struct {
	contact ids.UUID
	role    string
}

// stampedContactRoles is the role logging gives each contact the stamp links.
// A logged entry and an edit of its contacts both ask it, so they always agree.
func stampedContactRoles(ctx context.Context, tx pgx.Tx, stamp loggedStamp) ([]contactRole, error) {
	_, theirRole := counterpartyRoles(stamp.direction)
	contacts := linkedContactIDs(stamp.links)
	seats := make([]contactRole, 0, len(contacts))
	for _, contact := range contacts {
		role := theirRole
		switch {
		case stamp.envelope != nil:
			var err error
			if role, err = envelopeRole(ctx, tx, contact, *stamp.envelope); err != nil {
				return nil, err
			}
		case theirRole == "from" && !stamp.namesAsSender(contact, len(contacts)):
			role = ""
		}
		// The stated headers do not name this contact, or they are a group
		// member who did not write it. Keep the evidence, never as the sender.
		if role == "" {
			role = unstatedRecipientRole(theirRole)
		}
		seats = append(seats, contactRole{contact: contact, role: role})
	}
	return seats, nil
}

// counterpartyRoles are the roles our side and the contacts take for a
// direction. A logged meeting often carries no direction, since nobody "sends"
// a meeting. It defaults to the outbound roles, which is what a rep logging
// their own call means. The fold treats an undirected interaction as evidence
// of contact that says nothing about reciprocity.
func counterpartyRoles(direction *string) (ourRole, theirRole string) {
	if direction != nil && *direction == directionInbound {
		return "to", "from"
	}
	return "from", "to"
}

// linkedContactIDs is each contact the links name, once, in link order.
func linkedContactIDs(links []ActivityLinkInput) []ids.UUID {
	var contacts []ids.UUID
	for _, link := range links {
		if link.EntityType == linkEntityContact && !slices.Contains(contacts, link.EntityID) {
			contacts = append(contacts, link.EntityID)
		}
	}
	return contacts
}

// unstatedRecipientRole is the role a linked contact the stated headers do not
// name is filed under as evidence: their side's role, unless that would make
// them the sender. unstatedContactSQL keeps such a row out of every party list.
func unstatedRecipientRole(theirRole string) string {
	if theirRole == "from" {
		return "cc"
	}
	return theirRole
}

// envelopeRole is the header a contact's address appears on, with the
// precedence normalizeParticipants gives: From, then To, then Cc. "" when none.
func envelopeRole(ctx context.Context, tx pgx.Tx, contact ids.UUID, envelope mailParticipants) (string, error) {
	var role string
	if err := tx.QueryRow(ctx, `
		SELECT CASE WHEN bool_or(e.email = $2) THEN 'from'
		            WHEN bool_or(e.email = ANY($3)) THEN 'to'
		            WHEN bool_or(e.email = ANY($4)) THEN 'cc'
		            ELSE '' END
		  FROM contact_email e
		 WHERE e.contact_id = $1 AND e.archived_at IS NULL`,
		contact, envelope.From, envelope.To, envelope.Cc).Scan(&role); err != nil {
		return "", fmt.Errorf("activities: reading which header names a linked contact: %w", err)
	}
	return role, nil
}

// insertLoggedParticipant writes one row, idempotently against the ACT-DDL-3
// uniqueness index — the log path has its own replay guard, and this must not
// become a second place that can fail on a retry.
func insertLoggedParticipant(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, role string, userID, contactID *ids.UUID) error {
	return insertParticipantRow(ctx, tx, activityID, role, userID, contactID, "", nil)
}

// insertParticipantRow writes one row, idempotently against the ACT-DDL-3
// uniqueness index — the log path has its own replay guard, and this must not
// become a second place that can fail on a retry.
//
// A participant is identified by a user, a contact, or — for an imported
// message whose addresses match nobody here — the bare address off the header.
// The table's own CHECK requires exactly one of the three.
// name is the party's display name; nil leaves the column NULL, as the logged
// path has always written it.
func insertParticipantRow(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, role string, userID, contactID *ids.UUID, address string, name *string) error {
	address, domain := storedParticipantAddress(address)
	// The user arm is written through a SELECT over app_user rather than a
	// bare VALUES: a principal's UserID is not guaranteed to name a workspace
	// member. An agent or a service principal can carry an id that belongs to
	// no app_user row, and the composite FK rejects it — which would fail the
	// whole write for a participant row that is a nicety, not the point of the
	// operation. Guarding here rather than pre-checking also avoids a race
	// with a member being archived between the check and the insert.
	if err := storekit.LockMeetingAttendeeWrites(ctx, tx, activityID.UUID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO activity_participant (activity_id, user_id, contact_id, role, address, address_domain_folded, display_name)
		SELECT $1, $2, $3, $4, NULLIF($5, ''), $6, $7
		 WHERE $2::uuid IS NULL
		    OR EXISTS (SELECT 1 FROM app_user u WHERE u.id = $2)
		ON CONFLICT DO NOTHING`, activityID, userID, contactID, role, address, domain, name); err != nil {
		return fmt.Errorf("activities: recording who was in a logged interaction: %w", err)
	}
	return nil
}

// storedParticipantAddress is an address as a participant row stores it, and
// the folded domain the own-domain checks compare.
func storedParticipantAddress(raw string) (string, *string) {
	address := correspondence.Fold(raw)
	return address, owndomain.StoredOfAddress(address)
}

// stampSuppliedEmailParticipants records the address headers an importer
// stated, for every address on the message that matches no contact here yet.
//
// Capture writes these rows from the message it holds; an import has only the
// headers its source kept, so it hands them over and they land the same way.
// Without them an imported email names nobody at all — the contact-link rows
// above cover only addresses that already resolved to a contact here.
func stampSuppliedEmailParticipants(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID, in LogActivityInput) error {
	if in.Kind != string(crmcontracts.ActivityKindEmail) {
		return nil
	}
	for _, party := range []struct {
		role      string
		addresses []string
	}{
		{"from", []string{in.EmailFrom}},
		{"to", in.EmailTo},
		{"cc", in.EmailCc},
	} {
		for _, address := range party.addresses {
			if address == "" {
				continue
			}
			if err := insertParticipantRow(ctx, tx, activityID, party.role, nil, nil, address, nil); err != nil {
				return err
			}
		}
	}
	return nil
}
