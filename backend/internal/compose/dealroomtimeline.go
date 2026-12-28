// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The cg:deal-room-timeline consumer: what happened in a Deal Room becomes a
// note on its deal's timeline.
//
// Without it the Deal Room is a second, separate record of the same
// relationship. A rep reading the deal sees the mail and the meetings; the
// buyer's questions and their decisions on the documents live somewhere else
// entirely, and every reader of the timeline — the
// deal brief, the meeting brief, a human scrolling it — is missing the half of
// the conversation that happened in the room.
//
// It lives in compose because the call crosses two modules: dealrooms owns the
// events, activities owns the timeline, and a module never imports a sibling
// (ADR-0054 §3), so the edge is injected here.
//
// EVERYTHING IS READ FROM THE EVENT. A comment can be edited and a document
// retitled after the fact; the payload carries what was true at the moment
// being recorded, which is what a timeline entry means.
//
// Replay is handled by the activity writer, not here. The note is keyed on
// (source_system, source_id) = (deal_room, the event id), and LogActivity is
// idempotent on that pair. A redelivered event returns the existing note
// instead of writing a second one. The subscriber's dedupe in front is a
// cache, never the guarantee. It marks after the effect runs, so a crash in
// that window replays.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/platform/mailer"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// roomTimelineEntity is the outbox entity type this consumer reacts to. A room
// rides the deal family stream, and its entity is the room itself.
const roomTimelineEntity = "deal_room"

// roomTimelineSource marks these notes as this consumer's effect — greppable,
// and never mistakable for a hand-written note. It is also the source_system
// half of the idempotency key.
const roomTimelineSource = provenance.DealRoomSource

// roomTimelineDealEntity is the activity_link target every note carries: the
// deal the room belongs to, which is the timeline it must appear on.
const roomTimelineDealEntity = "deal"

// DealRoomTimeline writes one note per Deal Room event onto the deal.
type DealRoomTimeline struct {
	pool       *pgxpool.Pool
	activities *activities.Store
	log        *slog.Logger
}

// NewDealRoomTimeline builds the consumer over the activities store.
func NewDealRoomTimeline(pool *pgxpool.Pool, acts *activities.Store, log *slog.Logger) *DealRoomTimeline {
	return &DealRoomTimeline{pool: pool, activities: acts, log: log}
}

// HandleEvent routes one envelope. An event this consumer does not care about
// answers nil, so the group keeps flowing rather than wedging on somebody
// else's traffic — which is most of what the deal stream carries.
func (w *DealRoomTimeline) HandleEvent(ctx context.Context, env events.Envelope) error {
	if env.Entity.ID == ids.Nil || env.Entity.Type != roomTimelineEntity {
		return nil
	}
	if env.Type == dealrooms.EventCommentPosted || env.Type == "deal_room.updated" {
		if err := w.updates(w.noteContext(ctx, env, ids.Nil), env); err != nil {
			return err
		}
	}
	note, carried, err := roomNote(env)
	if err != nil || !carried {
		return err
	}
	ws, err := InstallationDB(w.pool).Workspace(ctx)
	if err != nil {
		return err
	}
	return w.write(w.noteContext(ctx, env, ws.UUID), env, note)
}

// roomNoteText is one timeline entry before it has a home: what the room event
// says, and which deal it says it about.
type roomNoteText struct {
	metadata *systemtext.Message
	deal     ids.UUID
	subject  string
	body     string
}

// roomNote turns one envelope into the note it deserves. The bool says whether
// this consumer carries the event at all, which is a separate answer from a
// decode failure: most of the deal stream is somebody else's traffic.
//
// The switch is the whole editorial decision. A comment and a decision are
// things that happened between the two sides; opening, pausing and renaming a room are the seller's own housekeeping
// and would only crowd the timeline that has to stay readable.
func roomNote(env events.Envelope) (roomNoteText, bool, error) {
	switch env.Type {
	case dealrooms.EventCommentPosted:
		posted, err := dealrooms.DecodeCommentPosted(env.Payload)
		if err != nil {
			return roomNoteText{}, false, err
		}
		return commentNote(posted), true, nil
	case dealrooms.EventDecisionRecorded:
		decided, err := dealrooms.DecodeDecisionRecorded(env.Payload)
		if err != nil {
			return roomNoteText{}, false, err
		}
		return decisionNote(decided), true, nil
	}
	return roomNoteText{}, false, nil
}

// commentNote says WHO spoke and WHAT ABOUT.
//
// The comment's text stays out, and that part was always right: a Deal Room
// comment is written to the buyer, it can be edited in the room afterwards,
// and copying it here would make a second record of it. But the earlier note
// left out the name and the document too, and what it produced —
// "The buyer replied in the Deal Room" over "About a document in the room" —
// names nobody and nothing. A reader could not tell which buyer, which
// document, or whether it mattered, so the row was pure noise on a timeline
// that has to stay worth reading.
//
// A name and a title are not the comment's content; they are who acted and
// what they acted on, which is the minimum any record of an act has to carry.
// Both ride the event (see the payload), so the note keeps saying what was
// true at the time even after a rename.
func commentNote(posted dealrooms.CommentPosted) roomNoteText {
	whoCode := "room.seller"
	if posted.Side == roomSideBuyer {
		whoCode = "room.buyer"
	}
	who := systemtext.MessageArgument(whoCode)
	name := systemtext.Literal(whoCode)
	if posted.AuthorName != nil {
		name = *posted.AuthorName
		who = systemtext.Text(name)
	}
	code := "room.reply"
	if posted.OpensThread {
		code = "room.question"
	}
	subject := fmt.Sprintf(systemtext.Copy(code, textlang.English), name)
	bodyPart := systemtext.Sentence("room.whole")
	body := systemtext.Literal("room.whole")
	switch {
	case posted.DocumentTitle != nil:
		bodyPart = systemtext.Sentence("room.named_document", systemtext.Text(*posted.DocumentTitle))
		body = fmt.Sprintf(systemtext.Copy("room.named_document", textlang.English), *posted.DocumentTitle)
	case posted.DocumentID != nil:
		bodyPart = systemtext.Sentence("room.document")
		body = systemtext.Literal("room.document")
	}
	return roomNoteText{deal: posted.DealID, subject: subject, body: body, metadata: &systemtext.Message{Subject: systemtext.Sentence(code, who), Body: bodyPart}}
}

// roomSideBuyer is the payload's spelling of the outside party.
const roomSideBuyer = "buyer"

// decisionNote records a buyer's verdict on a document version.
func decisionNote(decided dealrooms.DecisionRecorded) roomNoteText {
	code := "room.changes"
	if decided.Kind == roomDecisionConfirm {
		code = "room.confirmed"
	}
	return roomNoteText{deal: decided.DealID, subject: systemtext.Literal(code), body: systemtext.Literal("room.decision"), metadata: &systemtext.Message{Subject: systemtext.Sentence(code), Body: systemtext.Sentence("room.decision")}}
}

// roomDecisionConfirm is the payload's spelling of an accepted version.
const roomDecisionConfirm = "confirm_version"

// write logs the note against the deal, keyed on the event so a replay returns
// the note that is already there. The deal is known non-zero: the decoders
// refuse a payload that names none (dealrooms.ErrEventNamesNoDeal), so a note
// can never be attached to nothing.
func (w *DealRoomTimeline) write(ctx context.Context, env events.Envelope, note roomNoteText) error {
	system, id := roomTimelineSource, env.EventID.String()
	_, _, err := w.activities.LogActivity(ctx, activities.LogActivityInput{
		Kind:         string(commonapi.ActivityKindNote),
		SystemText:   note.metadata,
		Subject:      &note.subject,
		Body:         &note.body,
		OccurredAt:   &env.OccurredAt,
		SourceSystem: &system,
		SourceID:     &id,
		Links: []activities.ActivityLinkInput{
			{EntityType: roomTimelineDealEntity, EntityID: note.deal},
		},
		Source: roomTimelineSource,
	})
	// Replaying a room event cannot add a note to a frozen deal.
	if errors.Is(err, apperrors.ErrArchived) {
		return fmt.Errorf("%w: archived deal %s", events.ErrUnactionable, note.deal)
	}
	if err != nil {
		return fmt.Errorf("deal room timeline: writing the note for %s: %w", env.Type,
			events.UnactionableIfGone(err, roomTimelineDealEntity, note.deal))
	}
	return nil
}

// noteContext binds the trace and the system actor this consumer
// runs as. A subscriber carries none of them: without this the governed write
// would fail for want of an actor, and the note would carry no correlation back
// to what happened in the room.
func (w *DealRoomTimeline) noteContext(ctx context.Context, env events.Envelope, ws ids.UUID) context.Context {
	ctx = principal.WithCorrelationID(ctx, env.Trace.CorrelationID)
	// The note's own event names what caused it, so a reader can walk from the
	// timeline entry back to the comment or release that produced it.
	ctx = principal.WithCausationEvent(ctx, env.EventID)
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalSystem, ID: "system:deal_room_timeline",
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll},
	})
}

func (w *DealRoomTimeline) updates(ctx context.Context, env events.Envelope) error {
	if env.Type == dealrooms.EventCommentPosted {
		posted, err := dealrooms.DecodeCommentPosted(env.Payload)
		if err != nil {
			return err
		}
		if posted.Side == roomSideBuyer {
			return w.tellSellers(ctx, env, posted)
		}
		if posted.Side != "seller" {
			return nil
		}
		return w.queueRoomUpdates(ctx, env.Entity.ID, posted.CommentID)
	}
	var update eventsapi.PublicEventDealRoomUpdated
	if err := json.Unmarshal(env.Payload, &update); err != nil {
		return err
	}
	if update.AddedDocumentId == nil {
		return nil
	}
	return w.queueRoomUpdates(ctx, env.Entity.ID, ids.UUID(*update.AddedDocumentId))
}

func (w *DealRoomTimeline) queueRoomUpdates(ctx context.Context, room, change ids.UUID) error {
	db := InstallationDB(w.pool)
	store := dealrooms.NewStore(db)
	readers, err := store.UpdateReaders(ctx, room)
	if err != nil || len(readers) == 0 {
		return err
	}
	queue, err := callerTxJobs()
	if err != nil {
		return err
	}
	return db.Tx(ctx, func(tx pgx.Tx) error {
		for _, seat := range readers {
			if err := queue.EnqueueTx(ctx, tx, RoomUpdatesArgs{RoomID: room, SeatID: seat, ChangeID: change}, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

func (w *DealRoomTimeline) tellSellers(ctx context.Context, env events.Envelope, post dealrooms.CommentPosted) error {
	db := InstallationDB(w.pool)
	store := dealrooms.NewStore(db)
	readers, err := store.SellerReaders(ctx, env.Entity.ID, post.DealID)
	if err != nil {
		return err
	}
	for _, user := range readers.Users {
		seat, live, err := seatContext(ctx, IdentityService(w.pool), user)
		if err != nil {
			return err
		}
		if !live {
			continue
		}
		ok, err := store.CanReadDealRoom(seat, post.DealID)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		note := commentNote(post)
		subject := systemtext.Sentence("room.notice", systemtext.Text(readers.Deal))
		metadata := &systemtext.Message{Version: 1, Subject: subject, Body: note.metadata.Subject}
		if post.DocumentTitle != nil {
			metadata.Subject = systemtext.Sentence("room.notice", systemtext.Text(readers.Deal+" · "+*post.DocumentTitle))
		}
		notice := notices.NewNotice{
			Recipient: ids.From[ids.UserKind](user), Kind: notices.KindRoomBuyerWrote,
			Target: notices.Target{Type: roomTimelineDealEntity, ID: post.DealID}, SystemText: metadata,
			Subject: systemtext.Canonical(metadata.Subject, textlang.English), Body: note.subject, DedupeKey: "deal_room:" + env.EventID.String(),
		}
		if err := db.Tx(ctx, func(tx pgx.Tx) error {
			delivery, err := notices.DeliveryFor(ctx, tx, notice.Recipient, notices.ClassDealRoom)
			if err != nil || delivery == notices.DeliveryOff {
				return err
			}
			id, fresh, err := notices.NewStore(db).CreateTxNew(ctx, tx, notice)
			if err != nil || !fresh || delivery != notices.DeliveryEmail {
				return err
			}
			return stageNoticeMailTx(ctx, tx, id)
		}); err != nil {
			return err
		}
	}
	return nil
}

// RoomUpdatesArgs keeps retries tied to the seat that saw the original change.
type RoomUpdatesArgs struct {
	RoomID   ids.UUID `json:"room_id"`
	SeatID   ids.UUID `json:"seat_id"`
	ChangeID ids.UUID `json:"change_id"`
}

// Kind keeps buyer mail separate from mail for colleagues.
func (RoomUpdatesArgs) Kind() string { return "deal_room_updates" }

// InsertOpts leaves a window for related changes to share one message.
func (RoomUpdatesArgs) InsertOpts() river.InsertOpts {
	return *jobs.QueuedAs[RoomUpdatesArgs](&river.InsertOpts{MaxAttempts: 5, ScheduledAt: time.Now().Add(15 * time.Minute), UniqueOpts: river.UniqueOpts{ByArgs: true}})
}

type roomUpdatesWorker struct {
	pool *pgxpool.Pool
	mail NotificationMailConfig
}

func (w *roomUpdatesWorker) Work(ctx context.Context, job *river.Job[RoomUpdatesArgs]) error {
	if w.mail.Mailer == nil || w.mail.PublicBaseURL == "" {
		return nil
	}
	ctx = principal.SystemActing(principal.WithCorrelationID(ctx, ids.NewV7()), "system:deal-room-updates")
	words := mailcopy.For(string(identity.BaseLanguageForPrompt(ctx, w.pool)))
	store := dealrooms.NewStore(InstallationDB(w.pool))
	update, err := store.ClaimUpdates(ctx, job.Args.RoomID, job.Args.SeatID, job.Args.ChangeID)
	if err != nil {
		return jobs.FaultContext(ctx, err)
	}
	if len(update.Changes) == 0 {
		return nil
	}
	lines := make([]string, 0, len(update.Changes))
	for _, item := range update.Changes {
		lines = append(lines, words.RoomChangeLine(item.Author, item.Document))
	}
	subject, message := words.RoomChanges(update.Title, lines, w.mail.PublicBaseURL, update.Token.String())
	bounded, cancel := context.WithTimeout(ctx, notificationMailBudget)
	defer cancel()
	sendErr := mailer.SendProduct(bounded, w.mail.Mailer, update.To, subject, message)
	if sendErr != nil && !mailer.NotTaken(sendErr) {
		return river.JobCancel(errors.New("could not confirm delivery of the room update"))
	}
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), notificationMailBudget)
	defer stop()
	if err := store.FinishUpdates(finish, job.Args.SeatID, update, sendErr == nil); err != nil {
		return jobs.FaultContext(ctx, err)
	}
	if sendErr != nil {
		return jobs.FaultContext(ctx, sendErr)
	}
	return nil
}
