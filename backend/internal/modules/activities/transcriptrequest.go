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
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// TranscriptRequestRuleset stamps the owed verdict of a call or meeting. The
// mail classifier never reads those kinds, so it never judges them again.
const TranscriptRequestRuleset = "transcript_propose"

// maxTranscriptAsk bounds the buyer's sentence kept as the ask.
const maxTranscriptAsk = 500

// TranscriptRequest is one ask a buyer made in a transcript, as the reading found it.
type TranscriptRequest struct {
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
	if len([]rune(ask)) > maxTranscriptAsk {
		ask = string([]rune(ask)[:maxTranscriptAsk])
	}
	owner, err := openDealOwner(ctx, tx, in.Source.UUID)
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
	why := systemtext.Sentence("request.asked_unnamed", systemtext.Text(ask))
	if party := strings.TrimSpace(in.Party); party != "" {
		why = systemtext.Sentence("request.asked", systemtext.Text(party), systemtext.Text(ask))
	}
	if err := request.SayWhy(why, textlang.English); err != nil {
		return false, err
	}
	due, stated, err := s.statedDueIn(ctx, tx, ask, source.OccurredAt, ids.From[ids.UserKind](seat.UserID))
	if err != nil {
		return false, err
	}
	if stated {
		request.DueAt, request.DueHasTime = &due.at, due.timed
	}
	if _, err := setOwedVerdictTx(ctx, tx, in.Source.UUID, OwedVerdictAsksUs, TranscriptRequestRuleset, in.AsOf, nil, ask); err != nil {
		return false, err
	}
	if _, _, err := s.LogActivityTx(ctx, tx, request); err != nil {
		return false, err
	}
	return true, nil
}

// openDealOwner is the owner of the first open deal the activity is filed on.
// It is the zero id when there is none.
func openDealOwner(ctx context.Context, tx pgx.Tx, activity ids.UUID) (ids.UUID, error) {
	var owner *ids.UUID
	err := tx.QueryRow(ctx, `SELECT d.owner_id FROM activity_link l
		JOIN deal d ON d.id = l.deal_id
		WHERE l.activity_id = $1 AND d.archived_at IS NULL AND d.status = 'open' AND d.owner_id IS NOT NULL
		ORDER BY l.id LIMIT 1`, activity).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) || owner == nil {
		return ids.UUID{}, nil
	}
	if err != nil {
		return ids.UUID{}, fmt.Errorf("activities: reading who holds the deal a request is filed on: %w", err)
	}
	return *owner, nil
}

// RequestSource is what a reader needs of the activity a request rests on,
// whatever channel it came by.
type RequestSource struct {
	Kind string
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
	rows, err := tx.Query(ctx, `SELECT a.id, a.kind, a.occurred_at, coalesce(a.owed_ask, ''),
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
		if err := rows.Scan(&id, &source.Kind, &source.At, &ask, &subject, &body); err != nil {
			return nil, err
		}
		source.Words = strings.TrimSpace(ask)
		if source.Words == "" && (source.Kind == string(crmcontracts.ActivityKindEmail) || source.Kind == string(crmcontracts.ActivityKindMessage)) {
			source.Words = strings.TrimSpace(subject + "\n" + textlang.CurrentMessage(body))
		}
		out[id] = source
	}
	return out, rows.Err()
}
