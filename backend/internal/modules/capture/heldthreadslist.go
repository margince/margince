// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// What one seat's mailbox is holding right now, in one list.
//
// An owner could already open or hold a thread from a record's timeline, one
// thread at a time. What they could not do is ask "what am I holding" — and
// during a classifier outage that is the only question worth asking, because
// every new thread lands pending and stays there until the model answers.
//
// One seat's own threads and nobody else's. What a colleague's mailbox is holding
// is the most private thing this module knows: the list names threads a
// classifier judged legal, personnel or personal, so a colleague's view of it
// would disclose exactly what holding them exists to prevent. There is no id
// here that reaches another seat's list and no admin view of one.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// HeldThread is one thread this seat is holding, and why.
type HeldThread struct {
	ThreadKey string
	// Status is the ledger's own word: pending while no verdict has landed,
	// held or unsure once one has, held_by_owner where the owner said so.
	Status string
	// Kind is what the classifier concluded the thread is ABOUT — legal,
	// personnel, financial_corporate and the rest — empty while pending.
	Kind string
	// Subject and OccurredAt come from the message that opened the thread, so
	// a reader can tell one held thread from another. Precision rides beside OccurredAt.
	Subject    string
	OccurredAt *time.Time
	Precision  *string
	// HasActivity preserves the response shape for older clients; listed messages are readable.
	HasActivity bool
	// ActivityID is the message that opened the thread, for a reader who wants
	// to read it rather than only be told it is held.
	//
	// Taken from the JOINED row rather than from the ledger's own
	// first_activity_id, and that is the whole point: the join carries the
	// content clause, so this is nil exactly when the message is gone OR when
	// its content is not this caller's. Reading the ledger column instead would
	// hand out an id for a message the caller may not open.
	ActivityID *ids.UUID
	// Attempts is how many times a verdict has been asked for. It is the
	// outage signal: a pending row whose attempts stop climbing is a model
	// that stopped answering, not a thread that is merely slow.
	Attempts int
	// Participants is up to heldThreadPartiesShown of the opening message's
	// parties outside the workspace, of ParticipantCount in all. Read through
	// the same content gate as ActivityID, so both are empty whenever it is nil.
	Participants     []HeldThreadParticipant
	ParticipantCount int
	// OnBehalfOf names the deactivated member whose thread this is, when the
	// caller stands in for them. Nil for the caller's own thread.
	OnBehalfOf *HeldThreadOwner
}

// HeldThreadOwner is the deactivated member a stood-in thread belongs to.
type HeldThreadOwner struct {
	UserID      ids.UUID
	DisplayName string
}

// Pending reports that no verdict has landed yet, which is the row an owner
// acts on during an outage.
func (t HeldThread) Pending() bool { return t.Status == "pending" }

// HeldThreadsFor lists what the calling seat's mailbox is holding.
//
// PENDING FIRST, then by recency. The order is the feature: during an outage
// the pending rows are the ones nobody has decided, and burying them under
// decided ones sorted by date is what makes an owner scroll to find the work.
// It also lists a deactivated colleague's threads that the caller stands in for.
//
// `cleared` and `shared_by_owner` are absent because they are not held — the
// list answers "what is not visible to my colleagues", and a thread the
// classifier opened is visible. Every other status withholds, including
// `unsure`: a thread the model could not judge is held exactly like one it
// judged legal, and an owner who is not shown it cannot release it.
func HeldThreadsFor(ctx context.Context, db *database.DB, query HeldThreadQuery) (HeldThreadPage, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return HeldThreadPage{}, err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID == ids.Nil {
		return HeldThreadPage{}, apperrors.ErrPermissionDenied
	}
	after, err := query.cursor()
	if err != nil {
		return HeldThreadPage{}, err
	}
	// The arguments the clause and the query share, numbered together: the
	// content clause mints its own placeholders and they must not collide with
	// the seat's.
	args := []any{actor.UserID}
	arg := func(v any) int {
		args = append(args, v)
		return len(args)
	}
	// Content scope governs both previews and search matches.
	content, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return HeldThreadPage{}, err
	}
	var out HeldThreadPage
	err = db.Tx(ctx, func(tx pgx.Tx) error {
		if err := query.ensureContactReadable(ctx, tx); err != nil {
			return err
		}
		filters := query.filters(after, arg)
		limit := storekit.ClampLimit(query.Limit)
		limitAt := arg(limit + 1)
		// Only readable messages are corrections; an orphan hold still protects future replies.
		rows, err := tx.Query(ctx, `
			SELECT v.thread_key,
			       v.status,
			       coalesce(v.kind, '')    AS kind,
			       a.id                    AS activity_id,
			       a.subject,
			       a.occurred_at,
			       a.occurred_precision,
			       v.attempts,
			       a.id IS NOT NULL  AS has_activity,
			       v.status = 'pending'    AS pending,
			       coalesce(a.occurred_at, v.created_at) AS sort_at,
			       v.id,
			       CASE WHEN v.user_id <> $1 THEN v.user_id END AS on_behalf_of,
			       CASE WHEN v.user_id <> $1 THEN seat.display_name END AS on_behalf_of_name
			  FROM capture_thread_verdict v
			  JOIN app_user seat ON seat.id = v.user_id
			  JOIN LATERAL (SELECT a.id,a.subject,a.occurred_at,a.occurred_precision FROM activity a
 WHERE `+HeldMessageSQL("v", "a")+` AND `+heldSeatMessageSQL("v", "a", "$1")+` AND `+content+`
 ORDER BY (a.id=v.first_activity_id) DESC,a.occurred_at DESC,a.id DESC LIMIT 1) a ON true
			 WHERE `+heldLedgerSeatSQL("v", "$1")+`
			   AND v.status NOT IN ('cleared', 'shared_by_owner')`+filters+`
			 ORDER BY pending DESC, sort_at DESC, v.id DESC
			 LIMIT `+fmt.Sprintf("$%d", limitAt), args...)
		if err != nil {
			return fmt.Errorf("capture: listing a seat's held threads: %w", err)
		}
		if out.Threads, out.Next, err = scanHeldPage(rows, limit); err != nil {
			return err
		}
		if out.Counts, err = heldThreadCountsTx(ctx, tx, actor.UserID); err != nil {
			return err
		}
		return heldThreadPartiesTx(ctx, tx, out.Threads)
	})
	if err != nil {
		return HeldThreadPage{}, err
	}
	return out, nil
}

// scanHeldPage reads one page of held threads, and the cursor past it when the
// query found one row more than the page holds.
func scanHeldPage(rows pgx.Rows, limit int) ([]HeldThread, string, error) {
	defer rows.Close()
	var threads []HeldThread
	next := ""
	var last heldCursor
	for rows.Next() {
		var t HeldThread
		var subject, ownerName *string
		var owner *ids.UUID
		var at heldCursor
		if err := rows.Scan(&t.ThreadKey, &t.Status, &t.Kind, &t.ActivityID,
			&subject, &t.OccurredAt, &t.Precision, &t.Attempts, &t.HasActivity,
			&at.Pending, &at.At, &at.ID, &owner, &ownerName); err != nil {
			return nil, "", fmt.Errorf("capture: listing a seat's held threads: %w", err)
		}
		if len(threads) == limit {
			encoded, err := storekit.EncodeOpaque(last)
			if err != nil {
				return nil, "", err
			}
			next = encoded
			break
		}
		last = at
		// The subject stays gated: a NULL means only that no subject reached
		// this reader. HasActivity, off the ungated join, says which reason.
		if subject != nil {
			t.Subject = *subject
		}
		if owner != nil && ownerName != nil {
			t.OnBehalfOf = &HeldThreadOwner{UserID: *owner, DisplayName: *ownerName}
		}
		threads = append(threads, t)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	return threads, next, nil
}
