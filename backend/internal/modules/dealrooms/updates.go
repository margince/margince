// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const (
	updateRoomArg    = "room"
	updateSeatArg    = "seat"
	updateClaimedKey = "claimed"
	updateChangesKey = "changes"
)

// CanReadDealRoom rechecks the recipient’s access before delivery.
func (s *Store) CanReadDealRoom(ctx context.Context, deal ids.UUID) (bool, error) {
	if err := requireRoomRead(ctx); err != nil {
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			return false, nil
		}
		return false, err
	}
	var allowed bool
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisibleLive(ctx, tx, dealTable, deal); err != nil {
			if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied) {
				return nil
			}
			return err
		}
		return tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deal_room WHERE deal_id=@deal AND archived_at IS NULL)`, pgx.StrictNamedArgs{"deal": deal}).Scan(&allowed)
	})
	return allowed, err
}

// SellerReaders includes prior contributors so a reply reaches the discussion.
type SellerReaders struct {
	Deal  string
	Users []ids.UUID
}

// SellerReaders returns candidates whose access still needs a live check.
func (s *Store) SellerReaders(ctx context.Context, room, deal ids.UUID) (SellerReaders, error) {
	var result SellerReaders
	if err := auth.RequireSystem(ctx); err != nil {
		return result, err
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT d.name,ARRAY(SELECT member FROM (
 SELECT d.owner_id member UNION SELECT r.steward_user_id UNION SELECT author_user_id FROM deal_room_comment WHERE room_id=r.id
 ) writers WHERE member IS NOT NULL)
 FROM deal_room r JOIN deal d ON d.id=r.deal_id WHERE r.id=@room AND d.id=@deal AND r.archived_at IS NULL AND d.archived_at IS NULL`, pgx.StrictNamedArgs{updateRoomArg: room, "deal": deal}).Scan(&result.Deal, &result.Users)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return SellerReaders{}, nil
	}
	return result, err
}

const receivesUpdates = `NOT p.preview AND p.revoked_at IS NULL AND p.updates_stopped_at IS NULL
 AND EXISTS(SELECT 1 FROM deal_room_invitation i WHERE i.participant_id=p.id AND i.consumed_at IS NOT NULL)`

// UpdateReaders excludes preview seats and buyers who never opened the room.
func (s *Store) UpdateReaders(ctx context.Context, room ids.UUID) ([]ids.UUID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	var seats []ids.UUID
	err := s.tx(ctx, func(tx pgx.Tx) error {
		standing, err := readStanding(ctx, tx, ids.From[ids.DealRoomKind](room))
		if errors.Is(err, apperrors.ErrNotFound) {
			return nil
		}
		if err != nil || !servesContent(standing.access()) {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT p.id FROM deal_room_participant p WHERE p.room_id=@room AND `+receivesUpdates, pgx.StrictNamedArgs{updateRoomArg: room})
		if err != nil {
			return err
		}
		seats, err = pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		return err
	})
	return seats, err
}

// UpdateMail omits document contents and the text of comments.
type UpdateMail struct {
	To, Title string
	Token     ids.UUID
	Changes   []RoomChange
}

// RoomChange carries only the details safe for an email preview.
type RoomChange struct {
	ID       ids.UUID
	Author   string
	Document bool
}

// ClaimUpdates serializes mail for a seat so retries cannot repeat a bundle.
func (s *Store) ClaimUpdates(ctx context.Context, room, seat, change ids.UUID) (UpdateMail, error) {
	var mail UpdateMail
	if err := auth.RequireSystem(ctx); err != nil {
		return mail, err
	}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var earliest time.Time
		err := tx.QueryRow(ctx, `SELECT created_at FROM deal_room_comment WHERE room_id=@room AND id=@change AND author_user_id IS NOT NULL
 UNION ALL SELECT created_at FROM deal_room_document WHERE room_id=@room AND id=@change`, pgx.StrictNamedArgs{updateRoomArg: room, "change": change}).Scan(&earliest)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var claimed []ids.UUID
		var until time.Time
		// A bearer token needs all 128 bits of randomness, with no time prefix.
		var token ids.UUID
		if _, err := rand.Read(token[:]); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `SELECT p.email,p.update_claims,coalesce(p.stop_token,@token),now()
 FROM deal_room_participant p WHERE p.room_id=@room AND p.id=@seat AND `+receivesUpdates+` FOR UPDATE OF p`, pgx.StrictNamedArgs{updateRoomArg: room, updateSeatArg: seat, stopTokenArg: token}).Scan(&mail.To, &claimed, &mail.Token, &until)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		standing, err := readStanding(ctx, tx, ids.From[ids.DealRoomKind](room))
		if errors.Is(err, apperrors.ErrNotFound) {
			return nil
		}
		if err != nil || !servesContent(standing.access()) {
			return err
		}
		mail.Title = standing.title
		rows, err := tx.Query(ctx, `SELECT x.id,coalesce(u.display_name,''),x.document FROM (
 SELECT id,author_user_id AS author,false AS document,created_at FROM deal_room_comment WHERE room_id=@room AND author_user_id IS NOT NULL
 UNION ALL SELECT d.id,u.id,true,d.created_at FROM deal_room_document d LEFT JOIN app_user u ON d.captured_by='human:'||u.id::text
 WHERE d.room_id=@room AND d.archived_at IS NULL
 ) x LEFT JOIN app_user u ON u.id=x.author WHERE x.created_at>=@earliest AND NOT (x.id=ANY(@claimed::uuid[]))
 AND x.created_at<=@until ORDER BY x.created_at`, pgx.StrictNamedArgs{updateRoomArg: room, "earliest": earliest, updateClaimedKey: claimed, "until": until})
		if err != nil {
			return err
		}
		mail.Changes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[RoomChange])
		if err != nil || len(mail.Changes) == 0 {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE deal_room_participant SET update_claims=update_claims||@changes::uuid[],stop_token=@token WHERE id=@seat AND updates_stopped_at IS NULL AND revoked_at IS NULL`, pgx.StrictNamedArgs{updateSeatArg: seat, stopTokenArg: mail.Token, updateChangesKey: mail.changeIDs()})
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return apperrors.ErrNotFound
		}
		_, err = storekit.Audit(ctx, tx, "update", participantObject, seat, map[string]any{updateClaimedKey: false, updateChangesKey: mail.changeIDs()}, map[string]any{updateClaimedKey: true, updateChangesKey: mail.changeIDs()})
		return err
	})
	return mail, err
}

func (m UpdateMail) changeIDs() []ids.UUID {
	keys := make([]ids.UUID, 0, len(m.Changes))
	for _, c := range m.Changes {
		keys = append(keys, c.ID)
	}
	return keys
}

// FinishUpdates releases only changes the relay definitely refused. An uncertain handoff
// must stay claimed because another attempt could send a second copy.
func (s *Store) FinishUpdates(ctx context.Context, seat ids.UUID, mail UpdateMail, accepted bool) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		var at time.Time
		err := tx.QueryRow(ctx, `UPDATE deal_room_participant SET
 update_claims=CASE WHEN @accepted THEN update_claims ELSE ARRAY(SELECT item FROM unnest(update_claims) item WHERE NOT(item=ANY(@ids::uuid[]))) END,
 updates_sent_at=CASE WHEN @accepted THEN now() ELSE updates_sent_at END
 WHERE id=@seat AND revoked_at IS NULL AND stop_token=@token AND update_claims @> @ids::uuid[] RETURNING now()`,
			pgx.StrictNamedArgs{"accepted": accepted, "ids": mail.changeIDs(), updateSeatArg: seat, stopTokenArg: mail.Token}).Scan(&at)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = storekit.Audit(ctx, tx, "update", participantObject, seat, map[string]any{updateClaimedKey: true, updateChangesKey: mail.changeIDs()}, map[string]any{updateClaimedKey: accepted, "updates_accepted": accepted, "at": at, updateChangesKey: mail.changeIDs()})
		return err
	})
}
