// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

// Pass two: what the conversations that matter actually SAID.
//
// The arc knows which stretches of the relationship bear on today. This goes
// back for their bodies, bounded — a handful of threads, a few messages each,
// each message trimmed — so the preparation can name what the other side asked
// for rather than that they wrote three times in July.
//
// This is the difference between a brief that says "there was a long thread
// about requirements" and one that says "they asked for issue tracking, quote
// tracking and multi-channel capture, and twice asked how to start". Nothing
// downstream can recover the second from subject lines; a plan built without
// this reads as though it had been written for a different account.
//
// Bounded three ways on purpose. Six threads, four messages each, twelve
// hundred characters per message: enough for the model to quote a real ask,
// far short of handing it a mailbox.

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/contactbrief"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	excerptThreads       = 6
	excerptRowsPerThread = 4
	excerptChars         = 1200
)

// ExcerptIn is one message, with enough of its body to be quotable.
type ExcerptIn struct {
	ActivityID string
	Subject    string
	Direction  string
	At         time.Time
	Text       string
	// Kind and CalendarMethod say what the message is: an invitation or its
	// reply carries a method, and never states what the buyer wants.
	Kind           string
	CalendarMethod string
	// Speaker is who wrote the message, from the activities module's author
	// projection. Nil when the record names no author.
	Speaker *contactbrief.Speaker
	// BuyerAuthor names the buyer-side contact who wrote the message
	// (buyerSide), matched by contact id. Empty for anyone else.
	BuyerAuthor string
}

var excerptQuery = `
	SELECT a.id, a.kind::text, COALESCE(a.calendar_method, ''), COALESCE(a.subject, ''), COALESCE(` + activities.WriterSideSQL("a", "true") + `, ''), a.occurred_at,
	       left(COALESCE(a.body, ''), %[3]d)
	FROM activity a
	WHERE a.id = ANY($%[2]d)
	  AND a.archived_at IS NULL
	  AND %[1]s
	ORDER BY a.occurred_at`

// readExcerpts reads the bodies of the chosen activities.
//
// Gated on the CONTENT clause rather than the audience arm used in pass one:
// this returns what a conversation said, which is the strongest thing the brief
// hands anyone, and the weaker clause is documented as covering safe markers
// alone. A row that does not pass simply does not come back — pass one already
// counted it, and the omission already says so.
func (s *Service) readExcerpts(
	ctx context.Context, tx pgx.Tx, wanted []string, speaks map[ids.UUID]bool,
) ([]ExcerptIn, error) {
	if len(wanted) == 0 {
		return nil, nil
	}
	parsed := make([]ids.UUID, 0, len(wanted))
	for _, raw := range wanted {
		id, err := ids.Parse(raw)
		if err != nil {
			// The ids come from this package's own read, so a bad one is a bug
			// here rather than bad input — but a silent skip would make the
			// symptom "the plan is vague" three layers away.
			return nil, fmt.Errorf("excerpt id %q: %w", raw, err)
		}
		parsed = append(parsed, id)
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	scope, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	if scope == "" {
		scope = scopeAll
	}
	query := fmt.Sprintf(excerptQuery, scope, arg(parsed), excerptChars)
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read the conversation excerpts: %w", err)
	}
	defer rows.Close()

	var excerpts []ExcerptIn
	for rows.Next() {
		var row ExcerptIn
		var id ids.UUID
		if err := rows.Scan(&id, &row.Kind, &row.CalendarMethod, &row.Subject, &row.Direction, &row.At, &row.Text); err != nil {
			return nil, fmt.Errorf("read the conversation excerpts: %w", err)
		}
		row.ActivityID = id.String()
		excerpts = append(excerpts, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read the conversation excerpts: %w", err)
	}
	rows.Close()
	voices, err := activities.VoicesByIDBatch(ctx, tx, parsed, s.now().UTC())
	if err != nil {
		return nil, err
	}
	for i := range excerpts {
		id, err := ids.Parse(excerpts[i].ActivityID)
		if err != nil {
			return nil, fmt.Errorf("excerpt id %q: %w", excerpts[i].ActivityID, err)
		}
		excerpts[i].Speaker = contactbrief.SpeakerFor(voices[id])
		excerpts[i].BuyerAuthor = buyerAuthor(voices[id], speaks)
	}
	return excerpts, nil
}

// readBodiesAndCompany is the second evidence pass. It reads the bodies of the
// threads the arc picked, with the buyer's side named, and what the company's
// other contacts already received.
func (s *Service) readBodiesAndCompany(
	ctx context.Context, tx pgx.Tx, room meeting, scope *ids.ProjectID, zone *time.Location, history []HistoryIn,
	speaks map[ids.UUID]bool,
) ([]ExcerptIn, []CompanyTopicIn, int, error) {
	excerpts, err := s.readExcerpts(ctx, tx, excerptTargets(clusterThreads(threadsOf(history), zone)), speaks)
	if err != nil {
		return nil, nil, 0, err
	}
	topics, withheld, err := s.companyHistory(ctx, tx, room, scope, s.now().UTC(), history)
	return excerpts, topics, withheld, err
}

// excerptTargets picks which activities are worth a body read: the first and
// last of each ranked moment's threads, which between them carry how a
// conversation opened and where it landed.
//
// NEWEST THREAD FIRST within a moment, because the budget is six threads and a
// moment can hold more. Threads reach here oldest-first — threadsOf sorts by
// First and clusterThreads keeps that order — so the cap used to spend itself
// on the oldest conversations present: an account touched anywhere inside
// arcGapDays collapses into ONE moment, and a note written minutes before the
// meeting sat thirteenth in that walk with its body never read. The model was
// handed four fortnight-old invitation threads and the new note's subject line
// alone, which reads exactly like a brief that ignored it.
func excerptTargets(moments []ArcMoment) []string {
	var wanted []string
	seen := map[string]bool{}
	threadsTaken := 0
	for _, moment := range moments {
		for _, current := range threadsNewestFirst(moment.Threads) {
			if len(current.IDs) == 0 {
				continue
			}
			if threadsTaken == excerptThreads {
				return wanted
			}
			threadsTaken++
			for _, id := range pickRows(current) {
				if !seen[id] {
					seen[id] = true
					wanted = append(wanted, id)
				}
			}
		}
	}
	return wanted
}

// threadsNewestFirst orders a moment's threads by their last message, latest
// first, on a COPY: the arc renders the same moments in their own order, and
// sorting in place would reorder the story a reader is shown to suit this
// budget.
func threadsNewestFirst(threads []thread) []thread {
	ordered := slices.Clone(threads)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ordered[i].Last.At.After(ordered[j].Last.At)
	})
	return ordered
}

// pickRows takes the ends of a thread and, when there is room, the messages
// just inside them. IDs arrive newest first.
func pickRows(current thread) []string {
	if len(current.IDs) <= excerptRowsPerThread {
		return current.IDs
	}
	last := len(current.IDs) - 1
	return []string{
		current.IDs[0],    // the newest: where it landed
		current.IDs[1],    // and what preceded it
		current.IDs[last], // the oldest: how it opened
		current.IDs[last-1],
	}
}
