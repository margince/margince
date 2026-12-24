// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// subjectBound and bodyBound cap what a producer can put in front of a
// reader: a notice is a line and a paragraph, not a document, and the lane
// that carries it ships bounded strings to every open tab.
const (
	subjectBound = values.TextLineCharacters
	bodyBound    = values.TextNoteCharacters
)

// Store owns the notice table.
type Store struct {
	db *database.DB
}

// NewStore binds the store to db.
func NewStore(db *database.DB) *Store {
	return &Store{db: db}
}

// Notice is one durable line addressed to one contact.
type Notice struct {
	booking        ids.UUID
	canOpenBooking bool
	// unowned and ownedByReader say who has a website lead, where its reader
	// may change it.
	unowned, ownedByReader bool
	// websitePost is the accepted post a website lead line is about.
	websitePost ids.UUID
	// withheld says the line's own words were taken out for this reader.
	withheld bool

	SystemText    *systemtext.Message
	SystemDisplay *commonapi.SystemDisplay
	ApprovalID    *ids.ApprovalID
	Origin        *commonapi.NoticeOrigin
	ID            ids.UUID
	Kind          string
	Subject       string
	// SubjectParts is Subject taken apart, on an approval notice whose summary
	// lists field values. Nil on any other notice, and on one written before.
	SubjectParts *commonapi.ApprovalSummaryParts
	Body         string
	Target       Target
	CreatedAt    time.Time
}

// NewNotice is one notice to record. It is a struct rather than a parameter
// list because the dedupe key is the fifth thing a caller might say about a
// notice, and five positional strings is where a caller starts passing the
// subject as the body.
type NewNotice struct {
	SystemText *systemtext.Message
	Origin     *commonapi.NoticeOrigin
	Recipient  ids.UserID
	Kind       string
	Subject    string
	// SubjectParts is Subject taken apart, when it is an approval's summary of
	// a sentence and field values. The bell shows the values as a list.
	SubjectParts *commonapi.ApprovalSummaryParts
	Body         string
	// DedupeKey is the caller's natural key for the EVENT this notice is
	// about. A second Create carrying the same key for the same recipient
	// answers the first notice's id and writes nothing.
	//
	// Empty where the caller has no such key, and most do not: a notice
	// addressed by a human act has no event to key on. Empty means "not
	// claiming one", and those rows dedupe against nothing — which is the only
	// honest answer, since an invented key would silently collapse two real
	// notices into one.
	DedupeKey string
	// Target is the record this notice is about, when it is about one. "A deal
	// you own changed stage" is true of every deal a rep owns, so the sentence
	// alone left a reader knowing something moved and having to find it.
	Target Target
}

// Create records one notice for recipient — the whole of delivery on this
// transport. captured_by comes from the authenticated principal (the engine
// writes as the system), never from a caller-supplied field, and the write
// lands with its audit row and event in one transaction like every other
// mutation. The recipient's existence is held by the row's own FK: a notice
// to nobody fails loudly rather than landing unread forever.
//
// AT-LEAST-ONCE IS THE CALLER'S PROBLEM AND THIS IS WHERE IT IS SOLVED.
// workflow.Handler.Apply is documented as idempotent on IdempotencyKey(ev),
// and a handler that is only idempotent while the QUEUE is has its correctness
// somewhere the reader cannot see. A notice carrying a dedupe key lands as ONE
// ROW PER RECIPIENT however many times its event is delivered; the second call
// answers the first id and emits nothing, because a second event about a
// notice that already exists would put the same line on the same Worklist
// twice by another route.
//
// It is CreateTx in a transaction of its own, for the producers whose notice is
// the whole of what their change writes.
func (s *Store) Create(ctx context.Context, in NewNotice) (ids.UUID, error) {
	var id ids.UUID
	if err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var txErr error
		id, txErr = s.CreateTx(ctx, tx, in)
		return txErr
	}); err != nil {
		return ids.Nil, err
	}
	return id, nil
}

// CreateTx is Create inside a transaction the caller already holds, for the
// producers whose notice has to commit with the change it announces: the
// lead-SLA fold writes the escalation task beside it, and an approval's notify
// leg writes the proposal. A notice landing in its own transaction can commit
// while theirs rolls back, which tells a reader about something that never
// happened.
//
// A PREFERENCE NARROWS DELIVERY AND NEVER EXISTENCE, which is why no preference
// is read here. The row is written whatever the recipient chose, and the
// centre lists it: switching a class off is a decision about being
// INTERRUPTED, and a write that skipped the row would silently discard
// something that changed what the reader believes about their data — the one
// outcome the preference model was ruled out of. What `off` actually removes is
// the Worklist's lane, the unread badge and any message, each of which narrows
// where it is decided: inTheReadersLane for the two reads, and the sending legs'
// own delivery check for the mail.
//
// An unplaced kind is a plain error rather than a notice recorded under no
// class at all, because it is a programming defect: a producer spelling a kind
// ClassFor does not place would otherwise land a line in a centre whose
// settings page has no row governing it, and no reader could ever route it.
func (s *Store) CreateTx(ctx context.Context, tx pgx.Tx, in NewNotice) (ids.UUID, error) {
	id, _, err := s.CreateTxNew(ctx, tx, in)
	return id, err
}

// CreateTxNew is CreateTx that also says whether this call wrote the notice, so
// a caller counting who was told does not count a dedupe replay.
func (s *Store) CreateTxNew(ctx context.Context, tx pgx.Tx, in NewNotice) (ids.UUID, bool, error) {
	if _, err := ClassFor(in.Kind); err != nil {
		return ids.Nil, false, err
	}
	// No evidence: a system flow's authority is the engine's own, which the
	// audit row's actor already states.
	row, written, err := s.insertNoticeTx(ctx, tx, in, nil)
	return row.ID, written, err
}

// insertNotice is the write in a transaction of its own — the coaching path,
// whose notice is the whole of what its request changes.
//
// It carries no kind check, unlike CreateTx: the coaching kinds are the
// contract's own closed vocabulary, and the handler above has already refused
// anything outside it before a store call is made at all.
func (s *Store) insertNotice(ctx context.Context, in NewNotice, evidence map[string]any) (Notice, error) {
	var written Notice
	if err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var txErr error
		written, _, txErr = s.insertNoticeTx(ctx, tx, in, evidence)
		return txErr
	}); err != nil {
		return Notice{}, err
	}
	return written, nil
}

// fittedWords is a notice's subject, body and their descriptor as the table
// stores them: bounded, with the descriptor bound to the words kept.
func fittedWords(ctx context.Context, in NewNotice) (*systemtext.Message, string, string) {
	metadata, subject, body := systemtext.FitForWrite(ctx, in.SystemText, in.Subject, in.Body, subjectBound, bodyBound)
	subject = textcut.Runes(subject, subjectBound)
	body = textcut.Runes(body, bodyBound)
	return systemtext.ForWrite(ctx, metadata, subject, body), subject, body
}

// insertNoticeTx is the write itself, returning the whole row.
//
// Create keeps its id-only signature because every system flow that calls it
// wants nothing else, and widening it would make four call sites carry a value
// none of them reads. The coach path does read it: it answers 201 with the
// notice, and the created_at on that answer has to be the row's own.
func (s *Store) insertNoticeTx(ctx context.Context, tx pgx.Tx, in NewNotice, evidence map[string]any) (Notice, bool, error) {
	if in.Kind == "" || in.Subject == "" {
		return Notice{}, false, errors.New("notices: a notice names its kind and its subject")
	}
	capturedBy, err := storekit.CapturedBy(ctx)
	if err != nil {
		return Notice{}, false, err
	}
	metadata, subject, body := fittedWords(ctx, in)

	id := ids.NewV7()
	var createdAt time.Time
	var dedupe *string
	if in.DedupeKey != "" {
		dedupe = &in.DedupeKey
	}
	// Nil rather than the zero value on both halves, so the table's paired
	// constraint sees a notice about no record as two NULLs.
	if err := requireKnownTarget(in.Target); err != nil {
		return Notice{}, false, err
	}
	var targetType *string
	var targetID *ids.UUID
	if in.Target.Named() {
		targetType, targetID = &in.Target.Type, &in.Target.ID
	}
	// The INDEX is the guard, not a read-then-write check: two deliveries
	// racing both pass a check and only one may pass the index.
	//
	// RETURNING tells the two cases apart. No row back means the key was
	// already there, and everything below — the audit row, the event — belongs
	// to a notice that was already recorded once.
	//
	// created_at is the column's own default, so the insert returns it rather
	// than the caller stamping a second clock beside it.
	args := []any{id, in.Recipient, in.Kind, subject, body, capturedBy, dedupe, targetType, targetID, in.Origin, in.SubjectParts, metadata}
	holders := make([]string, len(args))
	for i := range args {
		holders[i] = "$" + strconv.Itoa(i+1)
	}
	placeholders := strings.Join(holders, ", ")
	row := tx.QueryRow(ctx, `
		INSERT INTO notice (id, recipient_user_id, kind, subject, body, captured_by,
		                    dedupe_key, target_type, target_id, origin, subject_parts, system_text)
		VALUES (`+placeholders+`)
		ON CONFLICT (recipient_user_id, dedupe_key) WHERE dedupe_key IS NOT NULL
		DO NOTHING
		RETURNING created_at`,
		args...)
	switch scanErr := row.Scan(&createdAt); {
	case errors.Is(scanErr, pgx.ErrNoRows):
		stored, err := storedNotice(ctx, tx, in.Recipient, in.DedupeKey)
		return stored, false, err
	case scanErr != nil:
		return Notice{}, false, fmt.Errorf("notices: recording the notice: %w", scanErr)
	}
	auditID, err := storekit.AuditEventWithEvidence(ctx, tx, "create", "notice", id,
		map[string]any{"kind": in.Kind, "recipient_user_id": in.Recipient.String(), "system_text": metadata}, evidence)
	if err != nil {
		return Notice{}, false, err
	}
	recipientID := in.Recipient.UUID
	if err := storekit.EmitEvent(ctx, tx, auditID, recipientID, eventsapi.PublicEventNoticeCreated{
		NoticeId:        openapi_types.UUID(id),
		RecipientUserId: openapi_types.UUID(recipientID),
		Kind:            in.Kind,
	}); err != nil {
		return Notice{}, false, err
	}
	return Notice{
		ID: id, Kind: in.Kind, Subject: subject, Body: body, SystemText: metadata, SystemDisplay: noticeSystemDisplay(ctx, metadata, subject, body),
		Target: resolvedNoticeTarget(in.Target, in.Kind, metadata), CreatedAt: createdAt, Origin: in.Origin,
	}, true, nil
}

// inTheReadersCentre is what the centre lists: not the reader's own stage move,
// and not a notice taken back, whose request somebody else already settled.
const inTheReadersCentre = notTheReadersOwnStageMove + " AND retracted_at IS NULL"

// inTheReadersLane is what may interrupt a reader: a line the centre lists, of
// a class they did not switch off, whose subject is still answerable.
//
// The Worklist, the badge and the bulk settle's figure all compose it whole. The
// centre lists muted lines anyway, because a preference governs delivery and not
// existence. The muted kinds arrive as one text[] argument, never formatted in.
func inTheReadersLane(mutedAt int) string {
	return inTheReadersCentre + fmt.Sprintf(" AND kind <> ALL($%d)", mutedAt) + " AND (kind <> 'lead_sla' OR NOT EXISTS (SELECT 1 FROM lead ld WHERE target_type = 'lead' AND ld.id = target_id AND NOT (" + auth.LiveLeadInquiryClause("ld") + ")))"
}

// countedOnTheBadge is the badge's predicate. Its count and each centre line's
// counted flag both read it, so the unread marks a panel draws add up to the bell.
func countedOnTheBadge(mutedAt int) string {
	return "(read_at IS NULL AND " + inTheReadersLane(mutedAt) + ")"
}

// UnreadFor answers the CALLING contact's own unread notices, newest first,
// bounded. The contact comes from the bound principal and is not a parameter
// — another contact's notices cannot be expressed — and a caller with no
// contact behind it is refused with the permission sentinel, which the
// attention feed renders as a withheld lane.
func (s *Store) UnreadFor(ctx context.Context, limit int) ([]Notice, error) {
	return s.unreadPage(ctx, limit, false)
}

// UnreadWorkFor omits stage history and mirrors of the authoritative approval queue.
func (s *Store) UnreadWorkFor(ctx context.Context, limit int) ([]Notice, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return nil, err
	}
	return s.unreadPage(ctx, limit, true)
}

func (s *Store) unreadPage(ctx context.Context, limit int, workOnly bool) ([]Notice, error) {
	seat, err := actingSeat(ctx, "reading your notices")
	if err != nil {
		return nil, err
	}
	var unread []Notice
	err = s.db.Tx(ctx, func(tx pgx.Tx) error {
		muted, txErr := mutedFor(ctx, tx, seat)
		if txErr != nil {
			return txErr
		}
		var args []any
		arg := func(v any) int { args = append(args, v); return len(args) }
		recipient, page := arg(seat), arg(limit)
		lane := inTheReadersLane(arg(muted))
		if workOnly {
			lane += " AND NOT coalesce(" + stageMoveNotice + ", false)"
			lane += fmt.Sprintf(" AND kind <> $%d", arg(KindApprovalPending))
		}
		rows, txErr := tx.Query(ctx, fmt.Sprintf(`
			SELECT id, kind, subject, body, target_type, target_id, created_at, origin, coalesce(dedupe_key, ''), system_text
			  FROM notice
			 WHERE recipient_user_id = $%d AND read_at IS NULL
			   AND %s
			 ORDER BY created_at DESC, id DESC
			 LIMIT $%d`, recipient, lane, page), args...)
		if txErr != nil {
			return txErr
		}
		defer rows.Close()
		unread = []Notice{}
		for rows.Next() {
			var n Notice
			var noticeKey string
			// Both halves are nullable and the table pairs them, so either
			// arriving alone is a row the constraint should have refused.
			var targetType *string
			var targetID *ids.UUID
			if scanErr := rows.Scan(&n.ID, &n.Kind, &n.Subject, &n.Body,
				&targetType, &targetID, &n.CreatedAt, &n.Origin, &noticeKey, &n.SystemText); scanErr != nil {
				return scanErr
			}
			if targetType != nil && targetID != nil {
				n.Target = Target{Type: *targetType, ID: *targetID}
			}
			if approval, ok := approvalOfNoticeKey(n.Kind, noticeKey); ok {
				typed := ids.From[ids.ApprovalKind](approval)
				n.ApprovalID = &typed
			}
			n.resolveTarget(noticeKey)
			n.SystemDisplay = noticeSystemDisplay(ctx, n.SystemText, n.Subject, n.Body)
			unread = append(unread, n)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		var links bookingLinks
		var leads leadLines
		for i := range unread {
			links.add(&unread[i])
			leads.add(&unread[i])
		}
		if err := links.bind(ctx, tx); err != nil {
			return err
		}
		if err := leads.bind(ctx, tx, seat); err != nil {
			return err
		}
		for i := range unread {
			unread[i].Target = unread[i].ReaderTarget()
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("notices: listing unread notices: %w", err)
	}
	return unread, nil
}

// MarkRead settles one notice for its own recipient. Scoped by recipient in
// the statement — another contact's notice reads as absent (404), so its
// existence stays hidden — and idempotent: marking a read notice again is a
// no-op success, because the reader's goal state already holds. The
// read-state flip is a mutation and carries the write shape.
func (s *Store) MarkRead(ctx context.Context, id ids.UUID) error {
	seat, err := actingSeat(ctx, "marking a notice read")
	if err != nil {
		return err
	}
	return s.db.Tx(ctx, func(tx pgx.Tx) error {
		// The write claims the unread row alone, so two concurrent settles
		// race for one row lock and exactly one announces; the loser's
		// existence probe below turns "no unread row" into either the
		// idempotent success or the stranger's 404.
		tag, err := tx.Exec(ctx, `
			UPDATE notice SET read_at = now()
			 WHERE id = $1 AND recipient_user_id = $2 AND read_at IS NULL`,
			id, seat)
		if err != nil {
			return fmt.Errorf("notices: marking the notice read: %w", err)
		}
		if tag.RowsAffected() == 0 {
			// An unclaimed row is the stranger's absent notice or one already read when
			// the update ran. One reopened since then was read first, so it succeeds too.
			var one int
			if err := tx.QueryRow(ctx,
				`SELECT 1 FROM notice WHERE id = $1 AND recipient_user_id = $2`,
				id, seat).Scan(&one); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return apperrors.ErrNotFound
				}
				return fmt.Errorf("notices: probing the notice: %w", err)
			}
			// The reader's goal state already holds: a replayed mark writes
			// no second audit row and announces nothing.
			return nil
		}
		auditID, err := storekit.AuditEvent(ctx, tx, "update", "notice", id,
			map[string]any{"read": true})
		if err != nil {
			return err
		}
		// The event's subject is the RECIPIENT, like the created event's:
		// the self-only delivery rule compares the subscription owner to the
		// entity, and the notice's lifecycle is that one contact's to hear.
		return storekit.EmitEvent(ctx, tx, auditID, seat, eventsapi.PublicEventNoticeRead{
			NoticeId: openapi_types.UUID(id),
		})
	})
}

// Retract takes back every seat's copy of one announcement, whose request
// somebody else settled. It leaves the lanes and the centre; the row stays as
// the record that they were told.
//
// Keyed by the DEDUPE KEY, which is what already names one announcement across
// its recipients — the producer composes it from the subject's own id, so a
// caller that can name the thing can retract it without knowing who was told.
//
// Idempotent, and it has to be: the consumer that calls this is fed by an
// at-least-once bus, so the second delivery matches no unretracted row and the
// FIRST retraction's instant stands rather than being moved by a replay.
func (s *Store) Retract(ctx context.Context, tx pgx.Tx, dedupeKey string) (int64, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE notice SET retracted_at = now()
		 WHERE dedupe_key = $1 AND retracted_at IS NULL`, dedupeKey)
	if err != nil {
		return 0, fmt.Errorf("notices: taking back an announcement: %w", err)
	}
	return tag.RowsAffected(), nil
}

// RetractCopy takes back one member's copy of an announcement that was never
// theirs to answer, leaving every other copy standing. Idempotent as Retract is.
func (s *Store) RetractCopy(ctx context.Context, tx pgx.Tx, id ids.UUID) (int64, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		UPDATE notice SET retracted_at = now()
		 WHERE id = $1 AND retracted_at IS NULL`, id)
	if err != nil {
		return 0, fmt.Errorf("notices: taking back one copy of an announcement: %w", err)
	}
	return tag.RowsAffected(), nil
}
