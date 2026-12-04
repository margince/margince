// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The tiers an event can post at. A link's verbosity admits a tier set.
const (
	linkStatusKey  = "status"
	TierMilestone  = "milestone"
	TierImportant  = "important"
	TierEverything = "everything"
)

// admits reports whether a link at verbosity posts an event of tier.
func admits(verbosity, tier string) bool {
	switch verbosity {
	case VerbosityEverything:
		return true
	case VerbosityImportant:
		return tier == TierMilestone || tier == TierImportant
	case VerbosityMilestones:
		return tier == TierMilestone
	}
	return false
}

// Event is one domain event bound for the channels of the records it touches.
// Detail holds only facts the template needs (a stage name, a changed field),
// never activity or chat text.
type Event struct {
	EventID    ids.UUID
	EventType  string
	ActivityID *ids.UUID
	Tier       string
	Detail     map[string]any
	Deals      []ids.UUID
	Projects   []ids.UUID
	Companies  []ids.UUID
}

// unfiledKey marks an item a post consumed without its line, because its
// activity was filed on another record when the flush read it.
const unfiledKey = "unfiled"

const unfiledItem = `detail @> '{"` + unfiledKey + `": true}'`

// Item is one pending or posted event of a link.
type Item struct {
	ID ids.UUID
	// EventID is the latest event that queued the item.
	EventID       ids.UUID
	EventType     string
	ActivityID    *ids.UUID
	Detail        map[string]any
	CreatedAt     time.Time
	MessageDetail string
	// Holds counts the times the item was held for a retry.
	Holds int
}

// RecordEvent adds the event to every active link of the records it touches,
// and schedules a flush for each of them. (link_id, event_id) is the effect
// key, so a replayed event adds nothing. A link whose verbosity leaves the
// event out still gets a flush, because the card may show what changed.
func (s *Store) RecordEvent(ctx context.Context, ev Event) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	detail, err := json.Marshal(ev.Detail)
	if err != nil {
		return fmt.Errorf("chatlinks: encoding the detail of %s: %w", ev.EventType, err)
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		links, err := linksTouchingCompanies(ctx, tx, ev.Deals, ev.Projects, ev.Companies)
		if err != nil {
			return err
		}
		for _, link := range links {
			if !link.PostDisabled && admits(link.Verbosity, ev.Tier) {
				if err := recordItem(ctx, tx, link, ev, detail); err != nil {
					return err
				}
			}
			if err := s.jobs.EnqueueFlushTx(ctx, tx, link.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

// recordItem adds one event to a link. An activity has one item per link, so a
// later event of it takes the item over. A pending item waits under the newer
// event. An item consumed while its activity was filed elsewhere waits again.
// An item whose line a post carried never posts twice.
func recordItem(ctx context.Context, tx pgx.Tx, link Link, ev Event, detail []byte) error {
	if ev.ActivityID != nil {
		taken, err := takeActivityItem(ctx, tx, link.ID, *ev.ActivityID, ev, detail)
		if taken || err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO chat_post_item(link_id,event_id,event_type,activity_id,detail,message_detail)
		VALUES(@link,@event,@type,@activity,@detail,@mode) ON CONFLICT DO NOTHING`,
		pgx.StrictNamedArgs{linkKey: link.ID, "event": ev.EventID, "type": ev.EventType, "activity": ev.ActivityID, "detail": detail, "mode": link.MessageDetail})
	return err
}

// takenDetail is a later event's detail ($4) with the item's bookkeeping carried
// over. Its holds stay, so repeated events cannot reset the hold count. Its
// judgement stays; the flush uses it only while its fingerprint still matches.
const takenDetail = `(CASE WHEN jsonb_typeof($4::jsonb)='object' THEN $4::jsonb ELSE '{}'::jsonb END) || jsonb_strip_nulls(jsonb_build_object('` +
	holdsKey + `', ` + objectDetail + `->'` + holdsKey + `', '` + judgementKey + `', ` + objectDetail + `->'` + judgementKey + `'))`

// laterEvent holds when event $2 is proven later than the event an item holds.
// The outbox numbers events in one sequence across every instance, so with both
// rows present their numbers decide. Without either row the UUIDv7 ids decide,
// which order events to the millisecond; an unprovable order never takes over.
const laterEvent = `coalesce((SELECT held.seq < incoming.seq FROM event_outbox held, event_outbox incoming
	WHERE held.envelope->>'event_id' = chat_post_item.event_id::text AND incoming.envelope->>'event_id' = ($2::uuid)::text
	LIMIT 1), chat_post_item.event_id < $2::uuid)`

// takeActivityItem hands the link's item of the activity to a later event, with
// its type and detail. It answers false when the link has none yet.
// The row lock orders it against a flush consuming the item, and that flush
// then leaves an item it read under an older event pending.
func takeActivityItem(ctx context.Context, tx pgx.Tx, linkID, activity ids.UUID, ev Event, detail []byte) (bool, error) {
	var item ids.UUID
	var pending, unfiled bool
	err := tx.QueryRow(ctx, `SELECT id, posted_at IS NULL, withdrawn_at IS NULL AND `+unfiledItem+` FROM chat_post_item
		WHERE link_id=$1 AND activity_id=$2 FOR UPDATE`, linkID, activity).Scan(&item, &pending, &unfiled)
	switch {
	case err == pgx.ErrNoRows:
		return false, nil
	case err != nil:
		return false, err
	case unfiled:
		return true, reopenUnfiled(ctx, tx, item, ev, detail)
	case pending:
		_, err = tx.Exec(ctx, `UPDATE chat_post_item SET event_id=$2, event_type=$3, detail=`+takenDetail+` WHERE id=$1 AND `+laterEvent,
			item, ev.EventID, ev.EventType, detail)
	}
	return true, err
}

// reopenUnfiled puts an item a post consumed without its line back in the
// queue. The event that found its activity filed on the record now holds it.
// An item already back in the queue, or an event not later than the one it
// holds, changes nothing and writes no audit row.
func reopenUnfiled(ctx context.Context, tx pgx.Tx, item ids.UUID, ev Event, detail []byte) error {
	tag, err := tx.Exec(ctx, `UPDATE chat_post_item SET event_id=$2, event_type=$3, posted_at=NULL, post_id=NULL, detail=`+takenDetail+`
		WHERE id=$1 AND `+laterEvent+` AND posted_at IS NOT NULL AND `+unfiledItem, item, ev.EventID, ev.EventType, detail)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	_, err = storekit.Audit(ctx, tx, updateKey, "chat_post_item", item, map[string]any{unfiledKey: true}, map[string]any{unfiledKey: false})
	return err
}

// linksTouching reads the active links of any of the records.
func linksTouchingCompanies(ctx context.Context, tx pgx.Tx, deals, projects, companies []ids.UUID) ([]Link, error) {
	if len(deals) == 0 && len(projects) == 0 && len(companies) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT `+linkColumns+` FROM chat_link
		WHERE archived_at IS NULL AND status = $3
		  AND (deal_id = ANY($1) OR project_id = ANY($2) OR company_id = ANY($4))`, deals, projects, StatusActive, companies)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Link, error) { return scanLink(row) })
}

// Pending is what one flush of a link has to do.
type Pending struct {
	Link Link
	// Items are the events no post has carried yet, oldest first.
	Items []Item
	// Rewrites are posted messages that lost an item to a narrowed audience,
	// each with the items it still carries.
	Rewrites []Rewrite
}

// Rewrite is a posted message to render again without its withdrawn items.
type Rewrite struct {
	MessageID string
	Items     []Item
}

// flushBatchLimit caps one post, so a burst becomes several readable posts.
const flushBatchLimit = 30

// PendingFor reads the link and what its next flush must post or rewrite. An
// archived link answers ErrLinkNotFound, so a flush queued before an unlink
// does nothing.
func (s *Store) PendingFor(ctx context.Context, linkID ids.UUID) (Pending, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return Pending{}, err
	}
	var out Pending
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		link, err := scanLink(tx.QueryRow(ctx, `SELECT `+linkColumns+` FROM chat_link
			WHERE id = $1 AND archived_at IS NULL`, linkID))
		if err == pgx.ErrNoRows {
			return ErrLinkNotFound
		}
		if err != nil {
			return err
		}
		out.Link = link
		if out.Items, err = queryItems(ctx, tx, `link_id = $1 AND posted_at IS NULL AND withdrawn_at IS NULL AND (retry_at IS NULL OR retry_at<=now())
			ORDER BY created_at, id LIMIT `+fmt.Sprint(flushBatchLimit), linkID); err != nil {
			return err
		}
		for i := range out.Items {
			out.Items[i].MessageDetail = link.MessageDetail
		}
		out.Rewrites, err = rewritesOf(ctx, tx, linkID)
		return err
	})
	return out, err
}

func rewritesOf(ctx context.Context, tx pgx.Tx, linkID ids.UUID) ([]Rewrite, error) {
	rows, err := tx.Query(ctx, `SELECT DISTINCT message_id FROM chat_post_item
		WHERE link_id = $1 AND withdrawn_at IS NOT NULL AND message_id IS NOT NULL`, linkID)
	if err != nil {
		return nil, err
	}
	messages, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	out := make([]Rewrite, 0, len(messages))
	for _, message := range messages {
		items, err := queryItems(ctx, tx, `link_id = $1 AND message_id = $2 AND withdrawn_at IS NULL ORDER BY created_at, id`, linkID, message)
		if err != nil {
			return nil, err
		}
		out = append(out, Rewrite{MessageID: message, Items: items})
	}
	return out, nil
}

func queryItems(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]Item, error) {
	rows, err := tx.Query(ctx, `SELECT id, event_id, event_type, activity_id, detail, created_at, coalesce(message_detail,'legacy')
		FROM chat_post_item WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Item, error) {
		var it Item
		err := row.Scan(&it.ID, &it.EventID, &it.EventType, &it.ActivityID, &it.Detail, &it.CreatedAt, &it.MessageDetail)
		if holds, ok := it.Detail[holdsKey].(float64); ok {
			it.Holds = int(holds)
		}
		return it, err
	})
}

// MarkPosted stamps the items one post carried with the post and the chat's
// message id. Withdrawn items are rewritten out of their post first, so only
// items still pending are stamped. An item keeps its judgement, outcome
// included, so a rewrite of its post shows the same line with no model call.
// An unfiled item is consumed with no message and marked, so filing its
// activity back reopens it. One a newer event took over stays pending.
func (s *Store) MarkPosted(ctx context.Context, linkID, postID ids.UUID, messageID string, items []ids.UUID, unfiled []Item, detail string) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	unfiledIDs, unfiledEvents := make([]ids.UUID, 0, len(unfiled)), make([]ids.UUID, 0, len(unfiled))
	for _, item := range unfiled {
		unfiledIDs, unfiledEvents = append(unfiledIDs, item.ID), append(unfiledEvents, item.EventID)
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE chat_post_item SET post_id=@post,posted_at=now(),message_detail=@detail,last_error=NULL,retry_at=NULL,
 message_id=CASE WHEN id=ANY(@unfiled) THEN NULL ELSE NULLIF(@message,'') END,
 detail=CASE WHEN id=ANY(@unfiled) THEN `+objectDetail+` || jsonb_build_object(@key::text, true) ELSE detail END
 WHERE link_id=@link AND id=ANY(@items) AND posted_at IS NULL
   AND NOT EXISTS (SELECT 1 FROM unnest(@unfiled::uuid[], @events::uuid[]) AS seen(id, event) WHERE seen.id=chat_post_item.id AND seen.event<>chat_post_item.event_id)`,
			pgx.StrictNamedArgs{"post": postID, messageKey: messageID, "detail": detail, linkKey: linkID, "items": items, "unfiled": unfiledIDs, "events": unfiledEvents, keyKey: unfiledKey})
		return err
	})
}

// MarkRewritten clears the message of the withdrawn items once their post was
// rewritten without them, so the rewrite is not done twice. An unfiled item the
// rewrite left out loses its message and is marked, as a post marks one, so
// filing its activity back reopens it.
func (s *Store) MarkRewritten(ctx context.Context, linkID ids.UUID, messageID string, unfiled []Item) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	unfiledIDs, unfiledEvents := make([]ids.UUID, 0, len(unfiled)), make([]ids.UUID, 0, len(unfiled))
	for _, item := range unfiled {
		unfiledIDs, unfiledEvents = append(unfiledIDs, item.ID), append(unfiledEvents, item.EventID)
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE chat_post_item SET message_id = NULL, redacted_at = now()
			WHERE link_id = $1 AND message_id = $2 AND withdrawn_at IS NOT NULL`, linkID, messageID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE chat_post_item SET message_id = NULL, detail = `+objectDetail+` || jsonb_build_object($5::text, true)
			FROM unnest($3::uuid[], $4::uuid[]) AS seen(id, event)
			WHERE link_id = $1 AND message_id = $2 AND chat_post_item.id = seen.id AND chat_post_item.event_id = seen.event`,
			linkID, messageID, unfiledIDs, unfiledEvents, unfiledKey)
		return err
	})
}

// Withdraw takes an activity out of every channel it reached, because its
// audience narrowed. Its pending items never post; its posted items mark their
// post for a rewrite, and a flush is scheduled for each link it touched.
func (s *Store) Withdraw(ctx context.Context, activityID ids.UUID) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE chat_post_item SET withdrawn_at = now(), detail = `+objectDetail+` - $2::text
			WHERE activity_id = $1 AND withdrawn_at IS NULL RETURNING link_id`, activityID, judgementKey)
		if err != nil {
			return err
		}
		links, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		if err != nil {
			return err
		}
		for _, link := range links {
			if err := s.jobs.EnqueueFlushTx(ctx, tx, link); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetCard records the card message and what it showed, so the next flush
// edits the card only when a shown fact changed.
func (s *Store) SetCard(ctx context.Context, linkID ids.UUID, messageID, fingerprint string) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE chat_link SET card_message_id = $2, card_fingerprint = $3
			WHERE id = $1 AND archived_at IS NULL`, linkID, messageID, fingerprint)
		return err
	})
}

// MarkChannelGone pauses a link whose channel the chat no longer has.
func (s *Store) MarkChannelGone(ctx context.Context, linkID ids.UUID) error {
	return s.setLinkStatus(ctx, linkID, StatusChannelGone)
}

// MarkIdentityNeedsReview pauses use of a link whose stored identity needs repair.
func (s *Store) MarkIdentityNeedsReview(ctx context.Context, linkID ids.UUID) error {
	return s.setLinkStatus(ctx, linkID, StatusIdentityNeedsReview)
}

func (s *Store) setLinkStatus(ctx context.Context, linkID ids.UUID, status string) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error { return setLinkStatusTx(ctx, tx, linkID, status) })
}

func setLinkStatusTx(ctx context.Context, tx pgx.Tx, linkID ids.UUID, status string) error {
	before, err := scanLink(tx.QueryRow(ctx, "SELECT "+linkColumns+" FROM chat_link WHERE id=@id AND archived_at IS NULL FOR UPDATE", pgx.StrictNamedArgs{"id": linkID}))
	if err == pgx.ErrNoRows || err == nil && before.Status == status {
		return nil
	}
	if err != nil {
		return err
	}
	after, err := scanLink(tx.QueryRow(ctx, "UPDATE chat_link SET status=@status WHERE id=@id RETURNING "+linkColumns, pgx.StrictNamedArgs{"id": linkID, linkStatusKey: status}))
	if err != nil {
		return err
	}
	audit, err := storekit.Audit(ctx, tx, updateKey, chatLinkEntity, linkID, auditImage(before), auditImage(after))
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, audit, linkID, crmcontracts.InternalEventChatLinkStatusChanged{})
}

// HasPending reports whether a link has items no post carried yet, so a flush
// that ran while events arrived knows to run once more.
func (s *Store) HasPending(ctx context.Context, linkID ids.UUID) (bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return false, err
	}
	var pending bool
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		// A withdrawn item that still names its message waits for a rewrite. It
		// counts, because a withdraw during a post finds that flush running.
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM chat_post_item
			WHERE link_id = $1 AND ((posted_at IS NULL AND withdrawn_at IS NULL)
			   OR (withdrawn_at IS NOT NULL AND message_id IS NOT NULL)))`, linkID).Scan(&pending)
	})
	return pending, err
}
