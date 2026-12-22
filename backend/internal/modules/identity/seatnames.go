// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// Naming a seat.
//
// Its own file rather than a paragraph in users.go, which owns the seat
// LIFECYCLE — invite, reactivate, deactivate, re-role, each a governed write
// with an actor and an audit row behind it. This is a directory read: it admits
// on membership alone and changes nothing. The two share a table and nothing
// else.

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// SeatNames names the colleagues in a set, as a human would recognize them.
//
// It carries no row scope, because a seat is not a record: app_user holds no
// owner_id and no capture privacy, and the surfaces that already name
// colleagues — who_knows, company_coverage — name them to any member. A
// row-scope clause here would be inventing a rule this table has never had.
//
// What bounds it is membership, asked for below. A seat the installation does
// not hold is simply absent from the answer, which the caller renders as the id
// it already has.
func (s *Service) SeatNames(ctx context.Context, seats []ids.UserID) (map[ids.UUID]string, error) {
	faces, err := s.seatFaces(ctx, seats)
	return faceNames(faces), err
}

// SeatNamesTx keeps the owner and the evidence shown beside them in one read.
func SeatNamesTx(ctx context.Context, tx pgx.Tx, seats []ids.UserID) (map[ids.UUID]string, error) {
	faces, err := seatFacesTx(ctx, tx, seats)
	return faceNames(faces), err
}

func faceNames(faces map[ids.UUID]seatFace) map[ids.UUID]string {
	names := make(map[ids.UUID]string, len(faces))
	for id, face := range faces {
		names[id] = face.name
	}
	return names
}

// seatFace is how a colleague is drawn: their name, and their picture's key
// when they have one.
type seatFace struct {
	name      string
	avatarKey *string
}

// seatFaces is SeatNames with the picture beside each name, on the same gate.
func (s *Service) seatFaces(ctx context.Context, seats []ids.UserID) (map[ids.UUID]seatFace, error) {
	var labels map[ids.UUID]seatFace
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		labels, err = seatFacesTx(ctx, tx, seats)
		return err
	})
	return labels, err
}

func seatFacesTx(ctx context.Context, tx pgx.Tx, seats []ids.UserID) (map[ids.UUID]seatFace, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return nil, err
	}
	faces := map[ids.UUID]seatFace{}
	if len(seats) == 0 {
		return faces, nil
	}
	rows, err := tx.Query(ctx,
		`SELECT id, display_name, avatar_object_key FROM app_user WHERE id = ANY($1) AND `+workforce.NamedSeatSQL(""), seats)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.UUID
		var face seatFace
		if err := rows.Scan(&id, &face.name, &face.avatarKey); err != nil {
			return nil, err
		}
		faces[id] = face
	}
	return faces, rows.Err()
}

// DepartedAmong answers which of seats left: deactivated and not archived. A
// naming read marks them, so a record a departed colleague still owns says it
// needs a new owner wherever their name appears.
func (s *Service) DepartedAmong(ctx context.Context, seats []ids.UserID) (map[ids.UUID]bool, error) {
	if err := auth.RequireMember(ctx); err != nil {
		return nil, err
	}
	departed := map[ids.UUID]bool{}
	if len(seats) == 0 {
		return departed, nil
	}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT id FROM app_user WHERE id = ANY($1) AND `+DepartedMemberSQL(""), seats)
		if err != nil {
			return err
		}
		gone, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
		for _, id := range gone {
			departed[id] = true
		}
		return err
	})
	return departed, err
}

// MemberNamesTx names every colleague with a named seat except one. It reads
// one name past limit, and partial says the list was cut there.
func MemberNamesTx(ctx context.Context, tx pgx.Tx, except ids.UUID, limit int) (names []string, partial bool, err error) {
	if err := auth.RequireMember(ctx); err != nil {
		return nil, false, err
	}
	rows, err := tx.Query(ctx, `SELECT display_name FROM app_user WHERE id <> $1 AND `+workforce.NamedSeatSQL("")+
		` AND is_agent = false AND btrim(display_name) <> '' ORDER BY display_name LIMIT $2`, except, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, false, err
		}
		if !strings.Contains(name, "@") {
			names = append(names, name)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	if len(names) > limit {
		return names[:limit], true, nil
	}
	return names, false, nil
}
