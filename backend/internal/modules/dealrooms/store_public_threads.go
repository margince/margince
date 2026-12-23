// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

// The buyer's side of the conversation: reading it, opening a thread and
// replying. Every write needs the room LIVE and a capability that admits it;
// every statement is predicated on the session's room.

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// BuyerThreadList is the buyer's conversation plus one fact about what it
// leaves out. HiddenOwn is true when a thread this buyer's seat wrote in is
// withheld because its file is no longer shared. It carries no count and no
// file. It stays false for a thread only the seller wrote in.
type BuyerThreadList struct {
	Threads   []commonapi.DealRoomThread
	HiddenOwn bool
}

// BuyerThreads lists the conversation. Empty while the room serves no content.
//
// A thread on a document is shown only while that document is in view. A
// thread the seller opened on an unshared file would hand the buyer the file's
// existence and the seller's words about it. Room-level threads always show.
// The filtering is announced: HiddenOwn tells the buyer about their own
// withheld conversations.
func (s *Store) BuyerThreads(ctx context.Context, sess Session, documentID *ids.UUID) (BuyerThreadList, error) {
	if sess.ID == ids.Nil {
		return BuyerThreadList{}, apperrors.ErrPermissionDenied
	}
	out := BuyerThreadList{Threads: []commonapi.DealRoomThread{}}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		// Asked of the ROOM, not inferred from an empty document list: a live
		// room with nothing in it yet serves its conversation, and reading
		// "no documents" as "serves nothing" would take that away. A paused or
		// finished room answers with no threads, and the buyer is already
		// told the room's state.
		st, err := readStanding(ctx, tx, sess.RoomID)
		if err != nil {
			return err
		}
		if !servesContent(st.access()) {
			return nil
		}
		// Every thread is read whatever documentID says, so HiddenOwn is one
		// answer for every filter. Asking per document would otherwise show
		// which file a withheld thread was on.
		all, err := threadRows(ctx, tx, sess.RoomID, nil)
		if err != nil {
			return err
		}
		var hidden []ids.UUID
		for _, th := range all {
			switch {
			case !th.VisibleToBuyer:
				hidden = append(hidden, ids.UUID(th.Id))
			case documentID == nil || (th.DocumentId != nil && ids.UUID(*th.DocumentId) == *documentID):
				out.Threads = append(out.Threads, th)
			}
		}
		out.HiddenOwn, err = anyWrittenBy(ctx, tx, sess, hidden)
		return err
	})
	return out, err
}

// anyWrittenBy reports whether the session's seat opened or commented in any of
// the threads.
func anyWrittenBy(ctx context.Context, tx pgx.Tx, sess Session, threadIDs []ids.UUID) (bool, error) {
	if len(threadIDs) == 0 {
		return false, nil
	}
	var wrote bool
	err := tx.QueryRow(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM deal_room_thread t
		    WHERE t.room_id = $1 AND t.id = ANY($2) AND t.author_participant_id = $3
		 ) OR EXISTS (
		   SELECT 1 FROM deal_room_comment c
		    WHERE c.room_id = $1 AND c.thread_id = ANY($2) AND c.author_participant_id = $3)`,
		sess.RoomID, threadIDs, sess.ParticipantID).Scan(&wrote)
	if err != nil {
		return false, fmt.Errorf("read which withheld threads the buyer wrote in: %w", err)
	}
	return wrote, nil
}

// liveRoomForBuyerWrite settles what every buyer write needs: the seat is held
// live, and the room is live and admits writing. A paused room refuses
// reversibly; a finished one refuses as a record. Returns the room as the
// transaction bodies want it.
func liveRoomForBuyerWrite(ctx context.Context, tx pgx.Tx, sess Session) (dealsapi.DealRoom, error) {
	if sess.Preview {
		return dealsapi.DealRoom{}, errPreviewSession
	}
	if sess.Capability == capabilityView {
		return dealsapi.DealRoom{}, errViewerCannotWrite
	}
	st, err := readStanding(ctx, tx, sess.RoomID)
	if err != nil {
		return dealsapi.DealRoom{}, err
	}
	switch access := st.access(); access {
	case accessLive:
	case accessPaused:
		return dealsapi.DealRoom{}, pausedForBuyer()
	default:
		return dealsapi.DealRoom{}, notContentEditable(access)
	}
	if _, err := storekit.LockRow(ctx, tx, roomObject, sess.RoomID.UUID, storekit.LiveOnly); err != nil {
		return dealsapi.DealRoom{}, err
	}
	var room dealsapi.DealRoom
	room.Id = openapi_types.UUID(sess.RoomID.UUID)
	// The share lock serializes this write with an archive of the deal: one
	// that committed after readStanding's check is seen here and refuses.
	err = tx.QueryRow(ctx,
		`SELECT r.deal_id
		   FROM deal_room r
		   JOIN deal d ON d.id = r.deal_id AND d.archived_at IS NULL
		  WHERE r.id = $1
		    FOR SHARE OF d`, sess.RoomID).Scan(&room.DealId)
	if errors.Is(err, pgx.ErrNoRows) {
		return dealsapi.DealRoom{}, apperrors.ErrNotFound
	}
	if err != nil {
		return dealsapi.DealRoom{}, fmt.Errorf("read deal room for a buyer write: %w", err)
	}
	// The seat last. A contact erasure locks neither the room nor the deal,
	// so holding them while this waits on the seat cannot deadlock it.
	if err := holdLiveSeat(ctx, tx, sess.RoomID, sess.ParticipantID); err != nil {
		return dealsapi.DealRoom{}, err
	}
	return room, nil
}

// requireBuyerVisibleDocument refuses a document this buyer cannot see: one
// that never was in the room, one the seller has taken back, or one whose file
// has left the deal's Files area. Absent rather than forbidden, which is the
// same answer an id that never existed gets.
func requireBuyerVisibleDocument(ctx context.Context, tx pgx.Tx, roomID ids.DealRoomID, documentID ids.UUID) error {
	docs, err := visibleDocuments(ctx, tx, roomID)
	if err != nil {
		return err
	}
	if _, ok := findVisible(docs, ids.From[ids.DealRoomDocumentKind](documentID)); !ok {
		return apperrors.ErrNotFound
	}
	return nil
}

// OpenBuyerThread opens a thread as the buyer. A document thread is about a
// document the latest release names, nothing else.
func (s *Store) OpenBuyerThread(ctx context.Context, sess Session, in OpenThreadInput) (commonapi.DealRoomThread, error) {
	if sess.ID == ids.Nil {
		return commonapi.DealRoomThread{}, apperrors.ErrPermissionDenied
	}
	var out commonapi.DealRoomThread
	err := s.tx(ctx, func(tx pgx.Tx) error {
		room, err := liveRoomForBuyerWrite(ctx, tx, sess)
		if err != nil {
			return err
		}
		if in.DocumentID != nil {
			if err := requireBuyerVisibleDocument(ctx, tx, sess.RoomID, *in.DocumentID); err != nil {
				return err
			}
		}
		out, err = openThreadTx(ctx, tx, room, in, threadAuthor{participantID: &sess.ParticipantID})
		return err
	})
	return out, err
}

// ReplyAsBuyer appends to an open thread of the session's room.
func (s *Store) ReplyAsBuyer(ctx context.Context, sess Session, threadID ids.UUID, body, source string, requestID *ids.UUID) (commonapi.DealRoomThread, error) {
	if sess.ID == ids.Nil {
		return commonapi.DealRoomThread{}, apperrors.ErrPermissionDenied
	}
	var out commonapi.DealRoomThread
	err := s.tx(ctx, func(tx pgx.Tx) error {
		room, err := liveRoomForBuyerWrite(ctx, tx, sess)
		if err != nil {
			return err
		}
		// A thread is only the buyer's to speak in while its document is still
		// theirs to see. The list already hides a thread whose document left
		// the room; without the same rule here, a buyer holding the id from an
		// earlier read could go on talking in it — and replyTx hands back the
		// whole conversation, so the refusal has to happen before that.
		if err := ensureThreadStillVisible(ctx, tx, sess, threadID); err != nil {
			return err
		}
		out, err = replyTx(ctx, tx, room, threadID, body, source, threadAuthor{participantID: &sess.ParticipantID}, requestID)
		return err
	})
	return out, err
}

// ensureThreadStillVisible refuses a thread the buyer's own list would not show
// them: one about a document that has left the room, or whose file has left the
// deal's Files area. A thread about the room as a whole is always theirs.
//
// ErrNotFound, not a permission error: the list announces a withdrawal, and a
// direct fetch is no place to explain one.
func ensureThreadStillVisible(ctx context.Context, tx pgx.Tx, sess Session, threadID ids.UUID) error {
	var documentID *openapi_types.UUID
	err := tx.QueryRow(ctx,
		`SELECT document_id FROM deal_room_thread WHERE id = $1 AND room_id = $2`,
		threadID, sess.RoomID).Scan(&documentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read the thread's document: %w", err)
	}
	inView, err := documentsInViewSet(ctx, tx, sess.RoomID)
	if err != nil {
		return err
	}
	if !buyerSeesThread(inView, commonapi.DealRoomThread{DocumentId: documentID}) {
		return apperrors.ErrNotFound
	}
	return nil
}
