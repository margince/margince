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
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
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

// liveStopsOfContacts reads the live suppressions held against these contacts, the
// contact arm of liveSuppression for a list.
func liveStopsOfContacts(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID) (map[ids.UUID][]liveStop, error) {
	rows, err := tx.Query(ctx, `
		SELECT contact_id, kind, purpose_id, max(recorded_at), string_agg(id::text, ',' ORDER BY id)
		FROM communication_suppression
		WHERE revoked_at IS NULL AND contact_id = ANY($1)
		GROUP BY contact_id, kind, purpose_id`, contactIDs)
	if err != nil {
		return nil, fmt.Errorf("consent: read the suppressions of a list of contacts: %w", err)
	}
	defer rows.Close()
	out := map[ids.UUID][]liveStop{}
	for rows.Next() {
		var contact ids.UUID
		var kind, revision string
		var purposeID *ids.UUID
		var recordedAt time.Time
		if err := rows.Scan(&contact, &kind, &purposeID, &recordedAt, &revision); err != nil {
			return nil, err
		}
		out[contact] = append(out[contact], liveStop{
			Revision: revision, Kind: reasonForSuppressionKind(kind), PurposeID: purposeID, RecordedAt: recordedAt,
		})
	}
	return out, rows.Err()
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
