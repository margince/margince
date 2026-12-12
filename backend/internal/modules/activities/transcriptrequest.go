// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A request the buyer made in a call or meeting is kept the way a request in
// mail is kept. The source activity carries the owed verdict and the ask.
// The deal owner holds one email_request reminder that cites the source.
// The reminder carries the stated window. Every reader of requests then reads it.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// TranscriptRequestRuleset stamps the owed verdict of a call or meeting. The
// mail classifier never reads those kinds, so it never judges them again.
const TranscriptRequestRuleset = "transcript_propose"

// maxTranscriptAsk bounds the buyer's sentence kept as the ask.
const maxTranscriptAsk = 500

// TranscriptRequest is one ask a buyer made in a transcript, as the reading found it.
type TranscriptRequest struct {
	// Buyer is the contact who said it, verified against the cited line.
	Buyer ids.ContactID
	// Source is the call or meeting the transcript belongs to.
	Source ids.ActivityID
	// Party is who asked, as the transcript names them.
	Party string
	// Ask is the buyer's own words, quoted from the transcript.
	Ask string
	// AsOf is the instant of the reading.
	AsOf time.Time
}

// FileTranscriptRequestTx records one buyer request read out of a call or
// meeting, and returns whether a reminder was filed. It files nothing for
// another kind of source, or when no open deal with an owner holds it.
// A request nobody holds is left to review.
// One source holds one reminder, so a second reading files nothing new.
// The window comes from the ask alone, read by the parser of a mail request.
func (s *Store) FileTranscriptRequestTx(ctx context.Context, tx pgx.Tx, in TranscriptRequest) (bool, error) {
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return false, err
	}
	source, err := readActivity(ctx, tx, in.Source, storekit.LiveOnly)
	if err != nil {
		return false, err
	}
	if source.Kind != crmcontracts.ActivityKindCall && source.Kind != crmcontracts.ActivityKindMeeting {
		return false, nil
	}
	ask := strings.TrimSpace(in.Ask)
	if ask == "" {
		return false, nil
	}
	ask = textcut.Runes(ask, maxTranscriptAsk)
	deal, owner, err := requestedDeal(ctx, tx, in.Source.UUID, in.Buyer.UUID)
	if err != nil || owner.IsZero() {
		return false, err
	}
	seat, err := auth.SeatPrincipal(ctx, tx, owner)
	if err != nil {
		return false, err
	}
	request, err := emailRequestTask(ctx, tx, source, seat, in.AsOf)
	if errors.Is(err, errSeatMayNotHoldPrivateMail) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	request.Links = requestLinks(request.Links, deal, in.Buyer.UUID)
	if err := s.describeTranscriptRequest(ctx, tx, &request, source, seat, ask, in.Party); err != nil {
		return false, err
	}
	// A verdict that was not written leaves the call to its reviewer or to a
	// newer verdict, so no reminder is filed for it.
	written, err := setOwedVerdictTx(ctx, tx, in.Source.UUID, OwedVerdictAsksUs, TranscriptRequestRuleset, in.AsOf, nil, ask)
	if err != nil || !written {
		return false, err
	}
	if _, _, err := s.LogActivityTx(ctx, tx, request); err != nil {
		return false, err
	}
	return true, nil
}

// describeTranscriptRequest says on the reminder who asked for what, and sets
// the due date the ask states, read in the seat's own zone.
func (s *Store) describeTranscriptRequest(ctx context.Context, tx pgx.Tx, request *LogActivityInput, source crmcontracts.Activity, seat principal.Principal, ask, party string) error {
	why := systemtext.Sentence("request.asked_unnamed", systemtext.Text(ask))
	if party := strings.TrimSpace(party); party != "" {
		why = systemtext.Sentence("request.asked", systemtext.Text(party), systemtext.Text(ask))
	}
	if err := request.SayWhy(why, textlang.English); err != nil {
		return err
	}
	due, stated, err := s.statedDueIn(ctx, tx, ask, source.OccurredAt, ids.From[ids.UserKind](seat.UserID))
	if err != nil {
		return err
	}
	if stated {
		request.DueAt, request.DueHasTime = &due.at, due.timed
	}
	return nil
}

// requestedDeal is the deal a buyer's ask belongs to and the seat that owns it.
// A call filed on one open deal is about that deal. A call filed on several is
// about the one the buyer is a stakeholder of. When that does not settle it, no
// deal is chosen and nothing is filed: guessing would hand the ask to a stranger.
func requestedDeal(ctx context.Context, tx pgx.Tx, activity, buyer ids.UUID) (deal, owner ids.UUID, err error) {
	rows, err := tx.Query(ctx, `SELECT d.id, d.owner_id,
		EXISTS (SELECT 1 FROM relationship r WHERE r.deal_id = d.id AND r.contact_id = $2 AND r.archived_at IS NULL)
		FROM activity_link l JOIN deal d ON d.id = l.deal_id
		WHERE l.activity_id = $1 AND d.archived_at IS NULL AND d.status = 'open' AND d.owner_id IS NOT NULL
		ORDER BY d.id`, activity, buyer)
	if err != nil {
		return ids.UUID{}, ids.UUID{}, fmt.Errorf("activities: reading the deals a request is filed on: %w", err)
	}
	defer rows.Close()
	type candidate struct {
		deal, owner ids.UUID
		stakeholder bool
	}
	var all, stakeholders []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.deal, &c.owner, &c.stakeholder); err != nil {
			return ids.UUID{}, ids.UUID{}, err
		}
		all = append(all, c)
		if c.stakeholder {
			stakeholders = append(stakeholders, c)
		}
	}
	if err := rows.Err(); err != nil {
		return ids.UUID{}, ids.UUID{}, err
	}
	switch {
	case len(all) == 1:
		return all[0].deal, all[0].owner, nil
	case len(stakeholders) == 1:
		return stakeholders[0].deal, stakeholders[0].owner, nil
	}
	return ids.UUID{}, ids.UUID{}, nil
}

// requestLinks files the reminder on the one deal and the one buyer who asked.
// Records that are neither a deal nor a contact, such as the company, stay.
func requestLinks(links []ActivityLinkInput, deal, buyer ids.UUID) []ActivityLinkInput {
	out := []ActivityLinkInput{{EntityType: linkEntityDeal, EntityID: deal}, {EntityType: linkEntityContact, EntityID: buyer}}
	for _, link := range links {
		if link.EntityType != linkEntityDeal && link.EntityType != linkEntityContact {
			out = append(out, link)
		}
	}
	return out
}

// RequestSource is what a reader needs of the activity a request rests on,
// whatever channel it came by.
type RequestSource struct {
	Kind string
	// Correspondent is the address of the buyer who asked, when it is known.
	Correspondent string
	// At is when the buyer made the request.
	At time.Time
	// Words are the buyer's own words for the ask. That is the quoted ask
	// when one was kept, else the subject and the current message of a mail.
	// It is never the whole transcript of a call.
	Words string
}

// RequestSourcesTx reads the sources of requests the reader may open. A source
// the reader may not read is left out.
func RequestSourcesTx(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) (map[ids.UUID]RequestSource, error) {
	out := map[ids.UUID]RequestSource{}
	if len(activityIDs) == 0 {
		return out, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where := []string{fmt.Sprintf("a.id = ANY($%d)", arg(activityIDs)), activityLive}
	scope, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	if scope != "" {
		where = append(where, scope)
	}
	rows, err := tx.Query(ctx, `SELECT a.id, a.kind, a.occurred_at, coalesce(a.owed_ask, ''), lower(coalesce(a.counterparty_email, '')),
		coalesce(a.subject, ''), coalesce(left(a.body, `+fmt.Sprint(storedBodyReadRunes)+`), '')
		FROM activity a WHERE `+joinAnd(where), args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the sources of requests: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var source RequestSource
		var ask, subject, body string
		if err := rows.Scan(&id, &source.Kind, &source.At, &ask, &source.Correspondent, &subject, &body); err != nil {
			return nil, err
		}
		source.Words = strings.TrimSpace(ask)
		if source.Words == "" && (source.Kind == string(crmcontracts.ActivityKindEmail) || source.Kind == string(crmcontracts.ActivityKindMessage)) {
			source.Words = strings.TrimSpace(subject + "\n" + textlang.CurrentMessage(body))
		}
		out[id] = source
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, spokenCorrespondentsTx(ctx, tx, out)
}

// spokenCorrespondentsTx names, on each call or meeting source, the address of
// the buyer who asked. A call carries no counterparty address, so it is read
// from the contact the request reminder is filed on. A reader who may not read
// contacts, or whose scope leaves the buyer out, learns no address.
func spokenCorrespondentsTx(ctx context.Context, tx pgx.Tx, sources map[ids.UUID]RequestSource) error {
	var spoken []ids.UUID
	for id, source := range sources {
		if source.Kind == string(crmcontracts.ActivityKindCall) || source.Kind == string(crmcontracts.ActivityKindMeeting) {
			spoken = append(spoken, id)
		}
	}
	if len(spoken) == 0 || !auth.ReadGranted(ctx, "contact") {
		return nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where := []string{fmt.Sprintf("a.id = ANY($%d)", arg(spoken))}
	scope, err := auth.ScopeClauseFor(ctx, "contact", "buyer", arg)
	if err != nil {
		return err
	}
	if scope != "" {
		where = append(where, scope)
	}
	rows, err := tx.Query(ctx, `SELECT a.id, (`+spokenBuyerPrimaryAddressSQL("a")+`)
		FROM activity a JOIN contact buyer ON buyer.id = (`+spokenBuyerContactSQL("a")+`)
		WHERE `+joinAnd(where), args...)
	if err != nil {
		return fmt.Errorf("activities: reading the address of the buyer who asked: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var address *string
		if err := rows.Scan(&id, &address); err != nil {
			return err
		}
		if address != nil {
			source := sources[id]
			source.Correspondent = correspondence.Fold(*address)
			sources[id] = source
		}
	}
	return rows.Err()
}
