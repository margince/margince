// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package consent

// The two channel answers a list of contacts needs, for all contacts in a
// fixed number of statements. The contact page's guard answers per contact and
// per purpose; a list cannot afford that.
//
// This reads the same tables with the same rules for what BLOCKS a channel: a
// withdrawn answer, a live suppression that binds the purpose, an unconfirmed
// double opt-in, and the phone purpose's own refusal. It does not read the
// timeline for a qualifying event, so a contact with no recorded answer is
// `unknown` here where the contact page may say `allowed` on a recent mail. Both
// keep the action; only the note differs. TestTheChannelGuardsAgreeWithTheContactGuardOnBlocks
// holds the blocks to the single read.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ChannelGuard is the verdict for one channel of one contact.
type ChannelGuard struct {
	// Verdict is allowed, blocked or unknown, as on the contact guard.
	Verdict string
	// ReasonCode is the guard's reason code for the verdict.
	ReasonCode string
}

// ChannelGuards holds a contact's two channels.
type ChannelGuards struct {
	Email, Phone ChannelGuard
}

// ContactChannelGuardsTx answers the email and phone channel for each contact
// the caller may read. A contact the caller may not read is absent. It issues
// four statements however many contacts it is asked about.
func ContactChannelGuardsTx(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID) (map[ids.UUID]ChannelGuards, error) {
	out := map[ids.UUID]ChannelGuards{}
	if len(contactIDs) == 0 {
		return out, nil
	}
	visible, err := auth.VisibleSubset(ctx, tx, "contact", contactIDs)
	if err != nil {
		return nil, err
	}
	var readable []ids.UUID
	for _, id := range contactIDs {
		if visible[id] {
			readable = append(readable, id)
		}
	}
	if len(readable) == 0 {
		return out, nil
	}
	purposes, err := PurposesForGuard(ctx, tx)
	if err != nil {
		return nil, err
	}
	answers, err := recordedAnswersOf(ctx, tx, readable)
	if err != nil {
		return nil, err
	}
	stops, err := liveStopsOfContacts(ctx, tx, readable)
	if err != nil {
		return nil, err
	}
	for _, id := range readable {
		guards := ChannelGuards{
			Email: ChannelGuard{Verdict: VerdictUnknown, ReasonCode: ReasonNoConnection},
			Phone: ChannelGuard{Verdict: VerdictBlocked, ReasonCode: ReasonNoCallPath},
		}
		sawEmail := false
		for _, purpose := range purposes {
			var slot *ChannelGuard
			switch purpose.Class {
			case ClassBusinessCorrespondence:
				slot = &guards.Email
			case ClassPhoneOutreach:
				slot = &guards.Phone
			default:
				continue
			}
			guard := channelGuardOf(purpose, answers[answerKey{id, purpose.ID}], stops[id])
			// The first email purpose answers, unless a later one blocks.
			if slot == &guards.Email && sawEmail && guard.Verdict != VerdictBlocked {
				continue
			}
			sawEmail = sawEmail || slot == &guards.Email
			*slot = guard
		}
		out[id] = guards
	}
	return out, nil
}

type answerKey struct {
	contact ids.UUID
	purpose string
}

type recordedAnswer struct {
	state     string
	confirmed bool
}

// recordedAnswersOf reads every recorded consent answer of these contacts.
func recordedAnswersOf(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID) (map[answerKey]recordedAnswer, error) {
	rows, err := tx.Query(ctx, `
		SELECT pc.contact_id, pc.purpose_id::text, pc.state,
		       pc.state = 'granted' AND (NOT cp.requires_double_opt_in OR EXISTS (
		         SELECT 1 FROM consent_event ce
		         WHERE ce.contact_id = pc.contact_id AND ce.purpose_id = pc.purpose_id
		           AND ce.new_state = 'granted' AND ce.double_opt_in_confirmed_at IS NOT NULL
		           AND ce.issuance_trigger IS NOT NULL))
		FROM contact_consent pc JOIN consent_purpose cp ON cp.id = pc.purpose_id
		WHERE pc.contact_id = ANY($1)`, contactIDs)
	if err != nil {
		return nil, fmt.Errorf("consent: read the recorded answers of a list of contacts: %w", err)
	}
	defer rows.Close()
	out := map[answerKey]recordedAnswer{}
	for rows.Next() {
		var key answerKey
		var answer recordedAnswer
		if err := rows.Scan(&key.contact, &key.purpose, &answer.state, &answer.confirmed); err != nil {
			return nil, err
		}
		out[key] = answer
	}
	return out, rows.Err()
}

// liveStopsOfContacts reads the live suppressions that stop these contacts: the
// ones held against the contact and the ones held against one of its live
// addresses, by plain address or hash. It is liveSuppression for a list, with
// the same address arm (storekit.StopOnAddressesSQL), in two statements.
func liveStopsOfContacts(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID) (map[ids.UUID][]liveStop, error) {
	addressRows, err := tx.Query(ctx, `
		SELECT contact_id, email FROM contact_email
		WHERE contact_id = ANY($1) AND archived_at IS NULL`, contactIDs)
	if err != nil {
		return nil, fmt.Errorf("consent: read the addresses of a list of contacts: %w", err)
	}
	type addressSet struct{ lowered, hashes map[string]bool }
	byContact := map[ids.UUID]*addressSet{}
	var every []string
	for addressRows.Next() {
		var contact ids.UUID
		var email string
		if err := addressRows.Scan(&contact, &email); err != nil {
			addressRows.Close()
			return nil, err
		}
		lowered, hashes := storekit.StopAddressArgs(ctx, email)
		set := byContact[contact]
		if set == nil {
			set = &addressSet{lowered: map[string]bool{}, hashes: map[string]bool{}}
			byContact[contact] = set
		}
		for _, l := range lowered {
			set.lowered[l] = true
		}
		for _, h := range hashes {
			set.hashes[h] = true
		}
		every = append(every, email)
	}
	addressRows.Close()
	if err := addressRows.Err(); err != nil {
		return nil, err
	}
	lowered, hashes := storekit.StopAddressArgs(ctx, every...)
	rows, err := tx.Query(ctx, `
		SELECT s.id::text, s.contact_id, s.address, s.address_hash, s.kind, s.purpose_id, s.recorded_at
		FROM communication_suppression s
		WHERE s.revoked_at IS NULL
		  AND (s.contact_id = ANY($1) OR `+storekit.StopOnAddressesSQL("s", "$2", "$3")+`)`,
		contactIDs, lowered, hashes)
	if err != nil {
		return nil, fmt.Errorf("consent: read the suppressions of a list of contacts: %w", err)
	}
	defer rows.Close()
	type stopKey struct {
		contact ids.UUID
		kind    string
		purpose ids.UUID
		has     bool
	}
	type grouped struct {
		revisions []string
		at        time.Time
	}
	groups := map[stopKey]*grouped{}
	var order []stopKey
	for rows.Next() {
		var id, kind string
		var contact *ids.UUID
		var address, hash *string
		var purposeID *ids.UUID
		var recordedAt time.Time
		if err := rows.Scan(&id, &contact, &address, &hash, &kind, &purposeID, &recordedAt); err != nil {
			return nil, err
		}
		for _, owner := range contactIDs {
			set := byContact[owner]
			held := contact != nil && *contact == owner
			if !held && set != nil {
				held = (address != nil && set.lowered[strings.ToLower(*address)]) || (hash != nil && set.hashes[*hash])
			}
			if !held {
				continue
			}
			key := stopKey{contact: owner, kind: kind}
			if purposeID != nil {
				key.purpose, key.has = *purposeID, true
			}
			g := groups[key]
			if g == nil {
				g = &grouped{}
				groups[key] = g
				order = append(order, key)
			}
			g.revisions = append(g.revisions, id)
			if recordedAt.After(g.at) {
				g.at = recordedAt
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[ids.UUID][]liveStop{}
	for _, key := range order {
		g := groups[key]
		slices.Sort(g.revisions)
		stop := liveStop{Revision: strings.Join(g.revisions, ","), Kind: reasonForSuppressionKind(key.kind), RecordedAt: g.at}
		if key.has {
			p := key.purpose
			stop.PurposeID = &p
		}
		out[key.contact] = append(out[key.contact], stop)
	}
	return out, nil
}

// channelGuardOf is the verdict of one purpose from the facts read in a batch.
func channelGuardOf(purpose PurposeRow, answer recordedAnswer, stops []liveStop) ChannelGuard {
	if answer.state == string(StateWithdrawn) {
		return ChannelGuard{Verdict: VerdictBlocked, ReasonCode: ReasonObjection}
	}
	if stop, binds, err := stopBindingPurpose(stops, purpose); err == nil && binds {
		return ChannelGuard{Verdict: VerdictBlocked, ReasonCode: suppressionReasonCode(stop.Kind)}
	}
	switch purpose.Class {
	case ClassPhoneOutreach:
		return ChannelGuard{Verdict: VerdictBlocked, ReasonCode: ReasonNoCallPath}
	case ClassBusinessCorrespondence:
		switch {
		case answer.confirmed:
			return ChannelGuard{Verdict: VerdictAllowed, ReasonCode: ReasonSaidWeMayWrite}
		case answer.state == string(StateGranted) && purpose.RequiresDOI:
			return ChannelGuard{Verdict: VerdictBlocked, ReasonCode: ReasonUnconfirmedDOI}
		}
	}
	return ChannelGuard{Verdict: VerdictUnknown, ReasonCode: ReasonNoConnection}
}
