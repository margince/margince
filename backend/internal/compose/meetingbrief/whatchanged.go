// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// "What changed since we last spoke" — the section a rep actually opens a
// brief for. "We last spoke" is the READER's last interaction with the
// contacts in this room: the newest past activity, linked to any of them,
// that the reader took part in. Two reps honestly get two baselines on one
// deal, which is correct — it is what "last spoke" means to the contact
// reading. With no such interaction the section says FIRST CONTACT rather
// than "nothing changed", which would be a false claim.
//
// What counts as changed after the baseline comes from the input the brief
// already holds — claims made, conversations captured — so the section adds
// one read (the baseline) and no new authority.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
)

// readLastSpoke returns when the reader last dealt with anyone in the room
// before this meeting, and whether they ever have. Any captured activity the
// reader took part in counts, whichever way it went: an outbound-only gap
// does not reset the baseline.
func (s *Service) readLastSpoke(ctx context.Context, tx pgx.Tx, room meeting, project *ids.ProjectID, now time.Time) (Occurred, bool, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID == (ids.UUID{}) || len(room.Room) == 0 && len(room.Leads) == 0 {
		// An agent on a passport reads as the human behind it; a principal with
		// no user has never spoken to anyone.
		return Occurred{}, false, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	mePos := arg(actor.UserID)
	roomPos := arg(room.ID)
	// Before the meeting, and happened by now: a brief read for a meeting already
	// held must not take a later conversation as "before we spoke".
	opensPos := arg(room.Opens)
	happened := relstrength.InteractionCountsAtSQL("a", fmt.Sprintf("$%d", arg(now)))
	contactsPos := arg(room.Room)
	leadsPos := arg(room.Leads)
	scope, err := auth.ActivityDiscoverClause(ctx, "a", arg)
	if err != nil {
		return Occurred{}, false, err
	}
	if scope == "" {
		scope = scopeAll
	}
	// The resolved project — the meeting's own filing, or the one requested
	// for an unattributed meeting — narrows the baseline like every other read
	// the brief makes: contact on another engagement is not "we last spoke".
	within := scopeAll
	if project != nil {
		within = fmt.Sprintf(`(EXISTS (
			    SELECT 1 FROM activity_link pl
			    WHERE pl.activity_id = a.id AND pl.project_id = $%d)
			  OR NOT EXISTS (
			    SELECT 1 FROM activity_link pf
			    WHERE pf.activity_id = a.id AND pf.project_id IS NOT NULL))`,
			arg(*project))
	}
	var last Occurred
	err = tx.QueryRow(ctx, fmt.Sprintf(`
		SELECT a.occurred_at, a.occurred_precision = 'day'
		  FROM activity a
		  JOIN activity_participant ap ON ap.activity_id = a.id AND ap.user_id = $%d
		   AND `+auth.ParticipantStandsSQL("ap", "a")+`
		 WHERE a.id <> $%d AND a.archived_at IS NULL
		   AND %s
		   AND %s
		   AND (EXISTS (SELECT 1 FROM activity_link l
		                WHERE l.activity_id = a.id AND l.entity_type = 'contact' AND l.contact_id = ANY($%d))
		        OR %s)
		   AND %s AND %s
		 ORDER BY a.occurred_at DESC, a.id DESC
		 LIMIT 1`, mePos, roomPos, occurredday.BeforeSQL("a", fmt.Sprintf("$%d", opensPos)), happened, contactsPos, leadLinkedSQL("a", leadsPos), scope, within), args...).Scan(&last.At, &last.DateOnly)
	if errors.Is(err, pgx.ErrNoRows) {
		return Occurred{}, false, nil
	}
	if err != nil {
		return Occurred{}, false, fmt.Errorf("read when the reader last spoke to the room: %w", err)
	}
	return last, true, nil
}

// whatChangedSection lists what happened after the baseline, sharpest first
// from the ranked set it takes from, and the conversations captured since.
// The first line names the baseline, so the reader knows what "since" means.
func whatChangedSection(in Input, ranked *rankedClaims) []Sentence {
	said := in.words()
	if in.LastSpokeAt == nil {
		return []Sentence{{
			Text:     said.Say(changedWords.First),
			Nature:   natureAssessment,
			Evidence: []Evidence{{EntityType: citeActivity, EntityID: in.ActivityID}},
		}}
	}
	since := *in.LastSpokeAt
	out := []Sentence{{
		Text:     said.lastDealtLine(in.Now, since, in.Zone),
		Evidence: []Evidence{{EntityType: citeActivity, EntityID: in.ActivityID}},
	}}
	// After the baseline and not after now: a claim on a future-dated row
	// has not happened yet.
	after := func(c ClaimIn) bool {
		return c.OccurredAt != nil && c.OccurredAt.At.After(since.At) &&
			occurredday.Begun(occurredday.Moment(*c.OccurredAt), in.Now, in.Zone)
	}
	for _, claim := range ranked.takeAll(after, whatChangedCap) {
		out = append(out, Sentence{
			Text:     said.changedClaimLine(claim),
			Evidence: []Evidence{{EntityType: citeActivity, EntityID: claim.SourceID}},
		})
	}
	for _, move := range in.DealMoves {
		out = append(out, Sentence{
			Text:     move.Text,
			Evidence: []Evidence{{EntityType: citeDeal, EntityID: move.DealID}},
		})
	}
	conversations := 0
	var newest *ActIn
	for i := range in.Recent {
		if act := in.Recent[i]; act.At.After(since.At) && occurredday.Happened(act.Kind, occurredday.Moment{At: act.At, DateOnly: act.DateOnly}, in.Now, in.Zone) {
			conversations++
			if newest == nil {
				newest = &in.Recent[i]
			}
		}
	}
	if newest != nil {
		out = append(out, Sentence{
			Text:     said.recentConversations(conversations, said.subjectOrKind(*newest)),
			Evidence: []Evidence{{EntityType: citeActivity, EntityID: newest.ID}},
		})
	}
	if len(out) == 1 {
		out[0].Text += " " + said.Say(changedWords.Unchanged)
	}
	return out
}

// whatChangedCap keeps the section to what a reader takes in before a room.
const whatChangedCap = 5

func (said briefCopy) changedClaimLine(claim ClaimIn) string {
	var phrase, who string
	switch claim.Kind {
	case kindCommitmentOurs:
		phrase, who = said.Say(changedWords.Ours), said.whom(claim)
	case kindCommitmentTheirs:
		phrase, who = said.debtor(claim, changedWords.Theirs, changedWords.TheirsNoted)
	case kindObjection:
		phrase, who = said.voice(claim, changedWords.Objection, changedWords.ObjectionNoted)
	case kindDecision:
		phrase, who = said.Say(changedWords.Agreed), said.whom(claim)
	case kindOpenQuestion:
		phrase, who = said.voice(claim, changedWords.Asked, changedWords.AskedNoted)
	default:
		phrase, who = said.voice(claim, changedWords.Said, changedWords.SaidNoted)
	}
	return fmt.Sprintf(phrase, who, claim.Body)
}

// readSinceLastSpoke reads when the caller last spoke with this room and what
// moved on the linked deal since. Both are nil without a baseline.
func (s *Service) readSinceLastSpoke(
	ctx context.Context, tx pgx.Tx, room meeting, scope *ids.ProjectID, language string,
) (*Occurred, []DealMoveIn, bool, error) {
	spoke, ever, err := s.readLastSpoke(ctx, tx, room, scope, s.now().UTC())
	if err != nil {
		return nil, nil, false, err
	}
	if !ever {
		// No baseline is first contact, and nothing has moved "since" a
		// conversation that never happened.
		return nil, nil, false, nil
	}
	if room.Deal == nil {
		return &spoke, nil, false, nil
	}
	moves, hidden, err := briefCopyFor(language).readDealMoves(ctx, tx, room.Deal.ID, spoke.At, s.now().UTC())
	return &spoke, moves, hidden, err
}
