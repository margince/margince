// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Joining the threads one email links.
//
// A captured email's thread_key is the first id of its References header. Mail
// programs shorten that header (iPhone Mail sends only the direct parent). So
// one conversation arrives under a new root at every reply such a program
// makes. A thread an importer filed under its own key never meets the key a
// mailbox derives. The email itself still says what it answers. Every capture
// stores those ids, looks for the messages on either end of them, and merges
// the thread keys it finds into one.
//
// Order does not matter. A backfill walks a mailbox newest first. So the reply
// is usually stored before the message it answers, and the stored links let
// the older message find its replies when it arrives.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ThreadJoiner connects capture to the activity owner and the cross-module thread merge.
type ThreadJoiner struct {
	// SentBySeat proves which neighbours this seat sent before a mailbox echo exists.
	SentBySeat func(ctx context.Context, tx pgx.Tx, seat ids.UUID, candidates []ids.ActivityID) ([]ids.ActivityID, error)
	// RecordReferences stores the ids one email says it answers.
	RecordReferences func(ctx context.Context, tx pgx.Tx, id ids.ActivityID, referenced []string) error
	// Neighbours answers the live messages a reply links to this one, in
	// either direction.
	Neighbours func(ctx context.Context, tx pgx.Tx, self ids.ActivityID, messageID string, referenced []string) ([]ids.ActivityID, error)
	// Earliest chooses the key the others merge into, or "" when no live
	// message holds any of them any more.
	Earliest func(ctx context.Context, tx pgx.Tx, keys []string) (string, error)
	// Merge moves thread `from` into thread `to` everywhere a row carries one.
	Merge func(ctx context.Context, tx pgx.Tx, from, to string) error
}

func (j ThreadJoiner) complete() bool {
	return j.RecordReferences != nil && j.Neighbours != nil && j.Earliest != nil && j.Merge != nil
}

// WithThreadJoin returns a copy that joins the threads each captured email
// links. A sink without it threads on the References root alone, as before.
func (s *Sink) WithThreadJoin(j ThreadJoiner) *Sink {
	c := *s
	c.threadJoin = j
	return &c
}

// joinThread joins the thread, then hides the message if that thread is hidden.
// Every capture path ends here, so none can commit a visible reply.
func (s *Sink) joinThread(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, rec connector.NormalizedRecord, created bool,
) error {
	before, err := threadShapeOf(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.joinThreadKeys(ctx, tx, id, rec, created); err != nil {
		return err
	}
	// A same-importer replay on an unchanged thread is not a new arrival: a
	// colleague may have restored the mail since. Any other join may bring
	// hidden state in, so it must still inherit it.
	fresh := created
	if !fresh {
		if fresh, err = firstDeliveryOrMoved(ctx, tx, id, before); err != nil {
			return err
		}
	}
	if !fresh {
		return nil
	}
	if err := inheritHiddenThread(ctx, tx, id); err != nil {
		return err
	}
	if !created {
		return nil
	}
	return applyHideRules(ctx, tx, id)
}

// threadShape is a message's thread key and how many messages hold it, so a
// merge into a key the message already had still shows as a change.
type threadShape struct {
	key   string
	count int
}

// threadShapeOf reads the shape of the message's thread now.
func threadShapeOf(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (threadShape, error) {
	var shape threadShape
	err := tx.QueryRow(ctx, `SELECT coalesce(a.thread_key::text, ''),
	    (SELECT count(*) FROM activity o WHERE o.thread_key = a.thread_key AND o.kind = 'email')
	  FROM activity a WHERE a.id = $1`, id).Scan(&shape.key, &shape.count)
	return shape, err
}

// firstDeliveryOrMoved says whether an existing message is new to this
// importer in this transaction, or its thread changed or grew since before.
func firstDeliveryOrMoved(ctx context.Context, tx pgx.Tx, id ids.ActivityID, before threadShape) (bool, error) {
	after, err := threadShapeOf(ctx, tx, id)
	if err != nil || after != before {
		return err == nil, err
	}
	importer := actorUserID(ctx)
	connection, shared := sharedMailboxOf(ctx)
	if shared {
		importer = connection
	}
	if importer == ids.Nil {
		return false, nil
	}
	column := "user_id"
	if shared {
		column = "connection_id"
	}
	var fresh bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM capture_import
	    WHERE activity_id = $1 AND `+column+` = $2 AND imported_at = now())`, id, importer).Scan(&fresh)
	return fresh, err
}

// joinThreadKeys joins keys only when this seat claims every message under them.
// Import provenance must be written first, including on replays and takeovers.
func (s *Sink) joinThreadKeys(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID, rec connector.NormalizedRecord, created bool,
) error {
	if !s.threadJoin.complete() || rec.NaturalKey.SourceSystem != connector.EmailSourceSystem {
		return nil
	}
	if err := s.threadJoin.RecordReferences(ctx, tx, id, rec.ReplyTo); err != nil {
		return err
	}
	seat := actorUserID(ctx)
	if seat == ids.Nil {
		return nil
	}
	held, err := seatHoldsTx(ctx, tx, seat, id)
	if err != nil || !held {
		return err
	}
	neighbours, err := s.threadJoin.Neighbours(ctx, tx, id, rec.NaturalKey.SourceID, rec.ReplyTo)
	if err != nil || len(neighbours) == 0 {
		return err
	}
	if err := s.mergeLinkedThreads(ctx, tx, seat, id, neighbours, created); err != nil {
		return err
	}
	// Last, because it asks what thread this message is in and only the merge
	// above knows the answer.
	return s.holdFromJoinedThreadTx(ctx, tx, id)
}

// mergeLinkedThreads merges the thread keys a held email's reply links reach,
// under the rules joinThread states.
func (s *Sink) mergeLinkedThreads(
	ctx context.Context, tx pgx.Tx, seat ids.UUID, id ids.ActivityID, neighbours []ids.ActivityID, created bool,
) error {
	// Most messages already belong to one component and require no rewrite.
	keys, err := s.keysToMerge(ctx, tx, seat, id, neighbours, created)
	if err != nil || len(keys) < 2 {
		return err
	}
	if err := storekit.LockThreadKeysTx(ctx, tx, keys...); err != nil {
		return err
	}
	lockedKeys := keys
	if keys, err = s.keysToMerge(ctx, tx, seat, id, neighbours, created); err != nil || len(keys) < 2 {
		return err
	}
	if !slices.Equal(lockedKeys, keys) {
		return storekit.RetryThreadTransaction(ctx, tx)
	}
	into, err := s.threadJoin.Earliest(ctx, tx, keys)
	if err != nil || into == "" {
		return err
	}
	for _, key := range keys {
		if key == into {
			continue
		}
		if err := s.threadJoin.Merge(ctx, tx, key, into); err != nil {
			return err
		}
	}
	return nil
}

// keysToMerge answers the thread keys this email joins, sorted. These are the
// keys of the neighbours the seat holds, and the email's own key when the rules
// in joinThread let it count.
func (s *Sink) keysToMerge(
	ctx context.Context, tx pgx.Tx, seat ids.UUID, id ids.ActivityID, neighbours []ids.ActivityID, created bool,
) ([]string, error) {
	own, sole, live, err := ownThreadKeyTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	// An archived message joins nothing. Capture itself archives mail (the
	// counterparty verdict does), and a later backfill or sync that meets the
	// same message again resolves onto that archived row. The archive stands:
	// the row is neither revived nor duplicated, and it does not bridge the
	// threads of the live messages it links.
	if !live {
		return nil, nil
	}
	var sent []ids.ActivityID
	if s.threadJoin.SentBySeat != nil {
		sent, err = s.threadJoin.SentBySeat(ctx, tx, seat, neighbours)
		if err != nil {
			return nil, err
		}
	}
	keys, err := heldNeighbourKeysTx(ctx, tx, seat, id, neighbours, sent)
	if err != nil {
		return nil, err
	}
	if own != "" && (!created || sole) && !slices.Contains(keys, own) {
		keys = append(keys, own)
		slices.Sort(keys)
	}
	return s.seatClaimsThreadKeysTx(ctx, tx, seat, keys)
}

// seatHoldsTx answers whether this seat's own mailbox delivered the message:
// its capture_import row, which recordThisImport writes only on proof.
func seatHoldsTx(ctx context.Context, tx pgx.Tx, seat ids.UUID, id ids.ActivityID) (bool, error) {
	var held bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM capture_import WHERE activity_id = $1 AND user_id = $2)`,
		id, seat).Scan(&held); err != nil {
		return false, fmt.Errorf("capture: reading whether this seat holds the message: %w", err)
	}
	return held, nil
}

// ownThreadKeyTx answers the message's current thread key, whether it is the
// only message carrying it, and whether the message is live. An archived row is
// not an error: live is false and the key is empty.
func ownThreadKeyTx(ctx context.Context, tx pgx.Tx, id ids.ActivityID) (key string, sole, live bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT coalesce(a.thread_key, ''),
		       NOT EXISTS (SELECT 1 FROM activity o WHERE o.thread_key = a.thread_key AND o.id <> a.id)
		  FROM activity a
		 WHERE a.id = $1 AND a.archived_at IS NULL`, id).Scan(&key, &sole)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, false, nil
	}
	if err != nil {
		return "", false, false, fmt.Errorf("capture: reading the message's thread: %w", err)
	}
	return key, sole, true, nil
}

// heldNeighbourKeysTx answers the distinct thread keys of the neighbours this
// seat holds or is proved to have sent, sorted.
func heldNeighbourKeysTx(
	ctx context.Context, tx pgx.Tx, seat ids.UUID, id ids.ActivityID, neighbours, sent []ids.ActivityID,
) ([]string, error) {
	var args []any
	arg := func(value any) int { args = append(args, value); return len(args) }
	// Word overlap is not transitive; one reply must not bridge two different topics.
	query := fmt.Sprintf(`
		WITH held_neighbours AS (
		    SELECT a.thread_key, a.subject
		      FROM activity a
		     WHERE a.thread_key IS NOT NULL AND a.thread_key <> ''
		       AND a.archived_at IS NULL AND a.id = ANY($%d::uuid[])
		       AND (a.id = ANY($%d::uuid[]) OR EXISTS (SELECT 1 FROM capture_import ci
		                    WHERE ci.activity_id = a.id AND ci.user_id = $%d))
		)
		SELECT DISTINCT a.thread_key
		  FROM held_neighbours a
		  JOIN activity self ON self.id = $%d
		 WHERE %s
		   AND NOT EXISTS (SELECT 1 FROM held_neighbours other
		       WHERE other.thread_key <> a.thread_key
		         AND %s)`,
		arg(neighbours), arg(sent), arg(seat), arg(id),
		"NOT "+mailsubject.TopicsDifferSQL("a.subject", "self.subject"), mailsubject.TopicsDifferSQL("a.subject", "other.subject"))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("capture: reading the threads a reply links: %w", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("capture: reading the threads a reply links: %w", err)
	}
	slices.Sort(keys)
	return keys, nil
}
