// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// The object name this module gates on. A room is not row-scoped in its own
// right — it carries no owner_id, and its visibility is entirely its deal's.
const roomObject = "deal_room"

// A room is seen through its deal, so every room read also needs this grant.
const dealObject = "deal"

// The parent table every room read scopes through. A caller who cannot see the
// deal cannot see its room, so `deal` — not `deal_room` — is the table the
// row-scope clause names.
const dealTable = "deal"

// fieldRoomID names the room in an audit image. Every participant write records
// which room it happened in, so the three writers must agree on the spelling.
const fieldRoomID = "room_id"

// fieldLinkRequestedAt names the buyer's ask for a new link in an audit image.
// The ask and the resend that answers it must record it under one key.
const fieldLinkRequestedAt = "link_requested_at"

// columnTitle is the room's headline, named once because the mapping refuses an
// empty one, the audit image records it and the release snapshot freezes it —
// three writers that must agree on the spelling.
const columnTitle = "title"

// Store owns this module's tables; every write rides the storekit audit+outbox
// shape in one transaction.
type Store struct {
	// db binds the workspace this store runs for.
	db *database.DB
	// files copies a source room's documents; nil refuses a copied room.
	files FileCopier
}

// NewStore opens this module's store on a handle already bound to the
// workspace it serves.
func NewStore(db *database.DB) *Store {
	return &Store{db: db}
}

// WithFileCopier binds what copies a source room's documents into a new room.
func (s *Store) WithFileCopier(files FileCopier) *Store {
	clone := *s
	clone.files = files
	return &clone
}

func (s *Store) tx(ctx context.Context, fn func(pgx.Tx) error) error {
	return s.db.Tx(ctx, fn)
}

// roomColumns is the projection every room read returns, in the order
// scanRoom consumes it.
var roomColumns = `r.id, r.deal_id, r.title, r.welcome_message, ` + roomStateSQL + `,
	r.steward_user_id, r.expires_at, r.closed_at,
	r.source, r.captured_by, r.version, r.created_at, r.updated_at, r.archived_at,
 NOT EXISTS (SELECT 1 FROM app_user steward WHERE steward.id = r.steward_user_id
 AND ` + workforce.LiveHumanSQL("steward") + `)`
