// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Who was on a message, and which one of them the row names.
//
// Recipients are stored as activity_participant rows with a role, so nothing
// here parses a provider payload: the question "who was this with" is answered
// from the product's own records, under the caller's own row scope.

import (
	"context"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/contactaddress"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// emptyParties is an empty list rather than a nil one: a viewer that sees no
// `to` array cannot tell "nobody" from "the field was not sent", and the
// difference decides whether it renders a recipient row at all.
func emptyParties() []crmcontracts.EmailParty {
	return []crmcontracts.EmailParty{}
}

type emailParties struct {
	from, to, cc, bcc     []crmcontracts.EmailParty
	organizers, attendees []crmcontracts.EmailParty
}

// readEmailParties reads the message's normalised recipients. They are stored
// as activity_participant rows with a role, which is why the viewer never has
// to parse a provider payload to learn who was on a message.
func readEmailParties(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (emailParties, error) {
	byMessage, err := readEmailPartiesOf(ctx, tx, []ids.UUID{id.UUID})
	if err != nil {
		return emailParties{}, err
	}
	return byMessage[id.UUID], nil
}

// readEmailPartiesOf is readEmailParties for a page of messages in one read.
// Every message asked about has an entry, empty when nobody is on it.
//
// A contact's name is resolved only through the caller's own row scope: an
// address the caller may not see a contact for stays an address, which is the
// truth rather than a blank.
func readEmailPartiesOf(ctx context.Context, tx pgx.Tx, messages []ids.UUID) (map[ids.UUID]emailParties, error) {
	args := []any{messages}
	arg := func(v any) int { args = append(args, v); return len(args) }
	// Row scope assumes the object grant. A reader without contact read keeps
	// the header's own address and name, and learns no contact behind them.
	contactJoin := `LEFT JOIN contact p ON false`
	if auth.ReadGranted(ctx, "contact") {
		scope, err := auth.ScopeClauseFor(ctx, "contact", "p", arg)
		if err != nil {
			return nil, err
		}
		contactJoin = `LEFT JOIN contact p ON p.id = ap.contact_id AND p.archived_at IS NULL`
		if scope != "" {
			contactJoin += ` AND (` + scope + `)`
		}
	}
	// Three sources for one name, in the order of how much this installation
	// knows the contact. The contact record first — it is ours and it is
	// maintained. Then the SEAT, for a colleague. Then the name the sender typed
	// into the header, which capture keeps and nothing here read: it is the
	// weakest, because it is whatever the other side wrote, but it beats
	// printing a bare address at a reader.
	//
	// A colleague's SEAT is named from app_user, not from contact. A message to
	// somebody in this workspace records their user_id and, for a seat capture
	// resolved rather than read off a header, no address at all — so a party
	// joined only against `contact` came back with an empty address and no name,
	// and the reader saw a bare comma where a colleague should be. That reader
	// is usually the very contact it stood for: this is how a rep could not tell
	// why a message had reached them.
	//
	// A seat is not row-scoped the way a contact is. The workspace roster is
	// readable to every member — it is who a reader shares an installation with
	// — so naming one discloses nothing the roster does not already.
	//
	// And NO liveness filter on that join. Who a message went to in August is a
	// fact about August: a colleague who has since left was still on it, and
	// dropping their name would leave a gap in a header that is otherwise
	// complete — the very defect this join fixes, reappearing for anybody who
	// resigns. This is the case livemember_test names as outside its rule: a row
	// resolved by id to render a name does not ask whether the contact still
	// works here.
	// The contact's own address, for a row capture resolved to a contact
	// without keeping an address — the logged path writes those. The address
	// the MESSAGE stated wins over the contact's primary one, so the fold
	// below recognises the bare header row it duplicates even when the sender
	// wrote from a secondary address. It rides the SCOPED contact join, so an
	// address surfaces only where the contact itself may be named.
	rows, err := tx.Query(ctx, `
		SELECT activity_id, role, address, contact_id, name, user_id, seat_email, contact_email FROM (
		SELECT ap.activity_id, ap.role, coalesce(ap.address, '') AS address, p.id AS contact_id,
		       coalesce(p.full_name, u.display_name, ap.display_name) AS name, ap.user_id,
		       coalesce(mailbox.account_label, u.email, '') AS seat_email, coalesce(stated_pe.email, own_pe.email, '') AS contact_email,
		       ap.created_at, ap.id
		  FROM activity_participant ap
		  JOIN activity act ON act.id = ap.activity_id
		  `+contactJoin+`
		  LEFT JOIN app_user u ON u.id = ap.user_id
		  LEFT JOIN LATERAL (
		       SELECT nullif(btrim(coalesce(substring(c.account_label FROM '<([^>]*)>'), c.account_label)), '') AS account_label FROM capture_connection c
		        WHERE c.user_id = ap.user_id AND `+storekit.CapturingMailboxSQL("c", "act")+`
		          AND nullif(btrim(c.account_label), '') IS NOT NULL
		        ORDER BY c.created_at, c.id LIMIT 1) mailbox ON ap.user_id IS NOT NULL AND ap.address IS NULL
		  LEFT JOIN LATERAL (
		       SELECT e.email FROM contact_email e
		        WHERE e.contact_id = p.id AND e.archived_at IS NULL
		          AND EXISTS (
		           SELECT 1 FROM activity_participant stated
		            WHERE stated.activity_id = ap.activity_id AND stated.role = ap.role
		              AND lower(stated.address) = e.email)`+
		contactaddress.ReachableOrder+` LIMIT 1) stated_pe ON p.id IS NOT NULL
		  LEFT JOIN LATERAL (
		       SELECT e.email FROM contact_email e
		        WHERE e.contact_id = p.id AND e.archived_at IS NULL`+
		contactaddress.ReachableOrder+` LIMIT 1) own_pe ON p.id IS NOT NULL
		 WHERE ap.activity_id = ANY($1)
		   AND ap.role IN ('from', 'to', 'cc', 'bcc', 'organizer', 'attendee')
		   AND NOT `+auth.ParticipantUnstatedSQL("ap")+`
		   -- A seat row the legacy backfill guessed for bare mail is no party.
		   AND `+auth.ParticipantStandsSQL("ap", "act")+`
		UNION ALL
		`+receivedFromSQL()+`) parties
		 ORDER BY CASE role
		            WHEN 'from' THEN 1 WHEN 'to' THEN 2 WHEN 'cc' THEN 3 ELSE 4
		          END, created_at, id`, args...)
	if err != nil {
		return nil, err
	}
	out, err := collectEmailParties(rows, messages)
	if err != nil {
		return nil, err
	}
	for id, parties := range out {
		// The logged path keeps a stated header address beside the contact or
		// seat it resolved to. Unfolded, one sender reads as two parties.
		parties.from = foldStatedDuplicates(parties.from)
		parties.to = foldStatedDuplicates(parties.to)
		parties.cc = foldStatedDuplicates(parties.cc)
		parties.bcc = foldStatedDuplicates(parties.bcc)
		out[id] = parties
	}
	return out, nil
}

// receivedFromSQL is the sender of each received message whose capture
// recorded no sender participant, as older captures did. On a received
// message the counterparty is the sender. It rides the party read as one more
// arm, so a page pays no statement of its own for it.
func receivedFromSQL() string {
	return `
		SELECT a.id, 'from', a.counterparty_email, NULL::uuid, NULL::text, NULL::uuid, '', '',
		       a.created_at, a.id
		  FROM activity a
		 WHERE a.id = ANY($1) AND ` + receivedFromArmSQL("a")
}

// receivedFromArmSQL admits a received row whose sender the mail named only
// as its counterparty: no From party was stated.
func receivedFromArmSQL(alias string) string {
	return `(` + alias + `.archived_at IS NULL AND ` + alias + `.direction = 'inbound'
		AND coalesce(` + alias + `.counterparty_email, '') <> ''
		AND NOT EXISTS (SELECT 1 FROM activity_participant ap
		      WHERE ap.activity_id = ` + alias + `.id AND ap.role = 'from' AND NOT ` + auth.ParticipantUnstatedSQL("ap") + `))`
}

// MembersOnlyMailTx names the mail and chat messages of page that only members
// of the team took part in, by membersOnlyMailSQL. The audience is no test,
// since sharing the thread lifts its hold. A withheld row is never named,
// because who it was with is content.
func MembersOnlyMailTx(ctx context.Context, tx pgx.Tx, page []crmcontracts.Activity) (map[ids.UUID]bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var wanted []ids.UUID
	for _, a := range page {
		if (a.Kind == crmcontracts.ActivityKindEmail || a.Kind == crmcontracts.ActivityKindMessage) && contentReadable(a) {
			wanted = append(wanted, ids.UUID(a.Id))
		}
	}
	membersOnly := map[ids.UUID]bool{}
	if len(wanted) == 0 {
		return membersOnly, nil
	}
	rows, err := tx.Query(ctx, `SELECT a.id FROM activity a WHERE a.id = ANY($1) AND a.restricted_at IS NULL AND `+membersOnlyMailSQL("a"), wanted)
	if err != nil {
		return nil, err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, err
	}
	for _, id := range found {
		membersOnly[id] = true
	}
	return membersOnly, nil
}

// membersOnlyMailSQL holds for the message aliased row when a seat sent it to
// someone, and every stated, standing party to it is a seat. A bare address is
// nobody's seat. One that repeats a login or mailbox of a seat in its role is
// that seat, as the party read folds it. Mail logged with no sender is no one's.
func membersOnlyMailSQL(row string) string {
	party := func(roles string) string {
		return `SELECT 1 FROM activity_participant mp WHERE mp.activity_id = ` + row + `.id AND mp.role IN (` + roles + `)
		   AND NOT ` + auth.ParticipantUnstatedSQL("mp") + ` AND ` + auth.ParticipantStandsSQL("mp", row)
	}
	mailbox := `lower(btrim(coalesce(substring(c.account_label FROM '<([^>]*)>'), c.account_label)))`
	seatsAddress := `(mp.contact_id IS NULL AND EXISTS (
	     SELECT 1 FROM activity_participant seat JOIN app_user u ON u.id = seat.user_id
	      WHERE seat.activity_id = mp.activity_id AND seat.role = mp.role
	        AND (lower(seat.address) = lower(mp.address)
	          OR ` + storekit.SeatLoginIsSQL("u", "lower(mp.address)", "mp.address_domain_folded") + `
	          OR EXISTS (SELECT 1 FROM capture_connection c WHERE c.user_id = u.id AND ` + mailbox + ` = lower(mp.address)))))`
	return `(` + row + `.kind IN (` + conversationKinds + `)
	   AND EXISTS (` + party(`'from'`) + `)
	   AND EXISTS (` + party(`'to', 'cc', 'bcc'`) + `)
	   AND NOT EXISTS (` + party(`'from', 'to', 'cc', 'bcc'`) + ` AND mp.user_id IS NULL AND NOT ` + seatsAddress + `))`
}

// rowCounterparty is whom a message row was with: the far side of the
// exchange. That is the sender of a received message, and the recipients of a
// sent one. The viewer's summary and every list's summary name it here alone.
func rowCounterparty(
	direction *crmcontracts.ActivityDirection, parties emailParties,
) (*string, *openapi_types.UUID) {
	far := parties.to
	if direction != nil && *direction == crmcontracts.ActivityDirectionInbound {
		far = parties.from
	}
	return counterpartyOf(far)
}

// counterpartyOf names the other side for a row: the first party the caller
// can name, how many more there were, and WHICH CONTACT supplied the name.
//
// The id travels beside the phrase because the phrase cannot be turned back
// into a record. A client keying a face on the words alone has to guess which
// contact they mean, and guesses wrong in both directions: a contact renamed
// since capture stops matching and draws a second colour, and two contacts
// sharing a name cannot be told apart at all. It is the id of the party the
// name came FROM, not of the row — a message names one far side and the ` +N`
// counts the rest.
//
// A message whose participants all resolve to nothing gets no counterparty
// rather than an invented stranger, and an unresolved address names no contact.
func counterpartyOf(parties []crmcontracts.EmailParty) (*string, *openapi_types.UUID) {
	if len(parties) == 0 {
		return nil, nil
	}
	var named string
	var namedBy *openapi_types.UUID
	for _, p := range parties {
		if p.DisplayName != nil && strings.TrimSpace(*p.DisplayName) != "" {
			named, namedBy = *p.DisplayName, p.ContactId
			break
		}
		if named == "" && p.Address != "" {
			named, namedBy = p.Address, p.ContactId
		}
	}
	if named == "" {
		return nil, nil
	}
	if extra := len(parties) - 1; extra > 0 {
		named += " +" + strconv.Itoa(extra)
	}
	return &named, namedBy
}

// foldStatedDuplicates drops an address-only party whose address an
// identified party on the same header already carries: the header's
// statement and capture's resolution both describe that human, and the
// envelope draws them as one line. A bare address nobody resolved stays —
// it is the only record of that party.
func foldStatedDuplicates(parties []crmcontracts.EmailParty) []crmcontracts.EmailParty {
	identified := make(map[string]bool, len(parties))
	for _, p := range parties {
		if (p.ContactId != nil || p.UserId != nil) && p.Address != "" {
			identified[strings.ToLower(p.Address)] = true
		}
	}
	if len(identified) == 0 {
		return parties
	}
	kept := parties[:0]
	for _, p := range parties {
		if p.ContactId == nil && p.UserId == nil && identified[strings.ToLower(p.Address)] {
			continue
		}
		kept = append(kept, p)
	}
	return kept
}

// collectEmailParties reads the participant rows into the four header lists
// of each message.
func collectEmailParties(rows pgx.Rows, messages []ids.UUID) (map[ids.UUID]emailParties, error) {
	defer rows.Close()
	// Empty, not nil. Every one of these four is `required` in the contract, and
	// a nil slice marshals to `null` rather than `[]` — so a message with
	// nobody in copy served a null the viewer is entitled to treat as a list.
	// It read `.length` off it and the drawer died where the message should be.
	byMessage := make(map[ids.UUID]emailParties, len(messages))
	for _, id := range messages {
		byMessage[id] = emailParties{from: emptyParties(), to: emptyParties(), cc: emptyParties(), bcc: emptyParties()}
	}
	for rows.Next() {
		var message ids.UUID
		var role, address, seatEmail, contactEmail string
		var contactID, userID *ids.UUID
		var fullName *string
		if err := rows.Scan(&message, &role, &address, &contactID, &fullName, &userID, &seatEmail, &contactEmail); err != nil {
			return nil, err
		}
		out := byMessage[message]
		// The seat's address, when the participant row carries none: the mailbox
		// that captured the message, else the seat's login. A seat with several
		// mailboxes must not read as its login on mail that came in elsewhere. A
		// contact resolved without an address gets their own the same way.
		if address == "" {
			address = seatEmail
		}
		if address == "" {
			address = contactEmail
		}
		party := crmcontracts.EmailParty{Address: address, DisplayName: fullName}
		if contactID != nil {
			pid := openapi_types.UUID(*contactID)
			party.ContactId = &pid
		}
		if userID != nil {
			uid := openapi_types.UUID(*userID)
			party.UserId = &uid
		}
		switch role {
		case roleFrom:
			out.from = append(out.from, party)
		case roleTo:
			out.to = append(out.to, party)
		case roleCc:
			out.cc = append(out.cc, party)
		case roleBcc:
			out.bcc = append(out.bcc, party)
		case "organizer":
			out.organizers = append(out.organizers, party)
		case "attendee":
			out.attendees = append(out.attendees, party)
		}
		byMessage[message] = out
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return byMessage, nil
}
