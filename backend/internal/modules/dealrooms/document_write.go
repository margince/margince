// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

// The seller curating a room's documents. Every change here is EDITORIAL: it
// reaches the buyer through the release that publishes it, which is why none
// of these writes announces itself — deal_room.published does, for all of them
// at once, exactly as for a task definition.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// AddDocumentInput is the validated shape both transports add a document from.
type AddDocumentInput struct {
	AttachmentID ids.UUID
	GroupKey     string
	// Title is the buyer-facing name; empty means "the attachment's filename".
	Title    string
	Position int
	Source   string
}

// AddDocument puts an attachment of the deal in front of the buyer — at once,
// with no publish in between.
//
// Handing a file to an outside party is a disclosure, as UpdateRoom says. So
// the user or their agent makes it, and passportless work never does.
func (s *Store) AddDocument(ctx context.Context, roomID ids.DealRoomID, in AddDocumentInput) (dealsapi.DealRoomDocument, error) {
	if err := auth.Require(ctx, roomObject, principal.ActionCreate); err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	var out dealsapi.DealRoomDocument
	err = s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = addDocumentTx(ctx, tx, roomID, in, by)
		return err
	})
	return out, err
}

func addDocumentTx(ctx context.Context, tx pgx.Tx, roomID ids.DealRoomID, in AddDocumentInput, by string) (dealsapi.DealRoomDocument, error) {
	room, err := openRoomForContent(ctx, tx, roomID)
	if err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	filename, err := attachmentOfDeal(ctx, tx, in.AttachmentID, ids.From[ids.DealRoomKind](ids.UUID(room.Id)))
	if err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	title := in.Title
	if title == "" {
		title = filename
	}
	id := ids.New[ids.DealRoomDocumentKind]()
	if _, err := tx.Exec(ctx,
		`INSERT INTO deal_room_document (id, room_id, attachment_id, group_key, title, position, source, captured_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		id, roomID, in.AttachmentID, in.GroupKey, title, in.Position, in.Source, by); err != nil {
		if storekit.IsUniqueViolation(err) {
			return dealsapi.DealRoomDocument{}, errDocumentAlreadyInRoom
		}
		return dealsapi.DealRoomDocument{}, fmt.Errorf("insert deal room document: %w", err)
	}
	auditID, err := storekit.Audit(ctx, tx, "create", documentObject, id.UUID, nil,
		map[string]any{fieldRoomID: roomID.UUID, fieldAttachmentID: in.AttachmentID, "group_key": in.GroupKey, columnTitle: title})
	if err != nil {
		return dealsapi.DealRoomDocument{}, fmt.Errorf("audit deal room document add: %w", err)
	}
	if err := emitRoomChanged(ctx, tx, roomID, room.DealId, auditID, "documents", id.UUID); err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	return readDocument(ctx, tx, roomID, id)
}

// attachmentOfDeal admits a file into the room: it must be in the room's
// deal's Files area (inTheDealsFilesArea — the same predicate publish and the
// buyer download re-apply), and, when it arrived with a message, that message
// must be one THIS caller may read. The second half is the grant the first
// cannot carry: a captured file follows its message's audience, and a rep with
// write on the deal must not be able to hand a teammate's limited-audience
// mail to an outsider. Any other id is absent, so a caller cannot use this
// path to learn that some other record's file exists.
func attachmentOfDeal(ctx context.Context, tx pgx.Tx, attachmentID ids.UUID, roomID ids.DealRoomID) (string, error) {
	var (
		filename   string
		entityType string
		entityID   ids.UUID
	)
	err := tx.QueryRow(ctx,
		`SELECT a.filename, a.entity_type, a.entity_id
		   FROM attachment a JOIN deal_room r ON r.id = $2
		  WHERE a.id = $1 AND `+inTheDealsFilesArea,
		attachmentID, roomID).Scan(&filename, &entityType, &entityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperrors.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read attachment for deal room document: %w", err)
	}
	if entityType == "activity" {
		// The object grant first, then the row: a seat that lost activity.read
		// must not be able to replay an id it once saw. Denial reads as absent,
		// as every attachment read answers.
		if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
			if errors.Is(err, apperrors.ErrPermissionDenied) {
				return "", apperrors.ErrNotFound
			}
			return "", err
		}
		if err := auth.EnsureActivityContentVisible(ctx, tx, entityID); err != nil {
			return "", err
		}
	}
	return filename, nil
}

// errDocumentAlreadyInRoom refuses showing the same file version twice.
var errDocumentAlreadyInRoom = &stateError{
	code:    "deal_room_document_already_present",
	current: "live",
	wanted:  "this file is already in the room; rename or regroup the existing entry instead",
}

// UpdateDocumentInput is the validated patch. Every field is optional.
type UpdateDocumentInput struct {
	GroupKey  *string
	Title     *string
	Position  *int
	IfVersion *int64
}

// UpdateDocument renames, regroups or reorders a document. The buyer reads the
// new title at once, so it is a contact's act like the add.
func (s *Store) UpdateDocument(ctx context.Context, roomID ids.DealRoomID, id ids.DealRoomDocumentID, in UpdateDocumentInput) (dealsapi.DealRoomDocument, error) {
	if err := auth.Require(ctx, roomObject, principal.ActionUpdate); err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	var out dealsapi.DealRoomDocument
	err := s.tx(ctx, func(tx pgx.Tx) error {
		room, err := openRoomForContent(ctx, tx, roomID)
		if err != nil {
			return err
		}
		if _, err := storekit.LockRow(ctx, tx, documentObject, id.UUID, storekit.IncludeArchived); err != nil {
			return err
		}
		if removed, err := readArchivedDocument(ctx, tx, roomID, id); err != nil || removed.ArchivedAt != nil {
			if err == nil {
				err = auth.Archived(documentObject)
			}
			return err
		}
		current, err := readDocument(ctx, tx, roomID, id)
		if err != nil {
			return err
		}
		p := documentPatch(current, in)
		if p.Empty() {
			if err := storekit.EnsureIfMatch(ctx, tx, documentObject, id.UUID, in.IfVersion); err != nil {
				return err
			}
			out, err = readDocument(ctx, tx, roomID, id)
			return err
		}
		if err := p.ApplyGuarded(ctx, tx, documentObject, id.UUID, in.IfVersion); err != nil {
			return err
		}
		auditID, err := storekit.Audit(ctx, tx, "update", documentObject, id.UUID, p.Before(), p.After())
		if err != nil {
			return fmt.Errorf("audit deal room document update: %w", err)
		}
		if err := emitRoomChanged(ctx, tx, roomID, room.DealId, auditID, "documents"); err != nil {
			return err
		}
		out, err = readDocument(ctx, tx, roomID, id)
		return err
	})
	return out, err
}

// documentPatch holds the fields the input names, against the current row.
func documentPatch(current dealsapi.DealRoomDocument, in UpdateDocumentInput) *storekit.Patch {
	p := storekit.NewPatch()
	if in.GroupKey != nil {
		p.Set("group_key", string(current.GroupKey), *in.GroupKey)
	}
	if in.Title != nil {
		p.Set(columnTitle, current.Title, *in.Title)
	}
	if in.Position != nil {
		p.Set("position", current.Position, *in.Position)
	}
	return p
}

// RemoveDocument takes a document out of the room. The attachment stays; a
// release already published keeps naming this version, because that is what
// the buyer was shown.
func (s *Store) RemoveDocument(ctx context.Context, roomID ids.DealRoomID, id ids.DealRoomDocumentID, ifVersion *int64) (dealsapi.DealRoomDocument, error) {
	if err := auth.Require(ctx, roomObject, principal.ActionDelete); err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return dealsapi.DealRoomDocument{}, err
	}
	var out dealsapi.DealRoomDocument
	err := s.tx(ctx, func(tx pgx.Tx) error {
		// A removed entry stays removed, so its repeat takes no lock on it, and a
		// room closed since then still answers it. The deal gate and an archived
		// room refuse it as they refuse the first removal.
		removed, err := readArchivedDocument(ctx, tx, roomID, id)
		if err != nil && !errors.Is(err, apperrors.ErrNotFound) {
			return err
		}
		if err == nil && removed.ArchivedAt != nil {
			out = removed
			return refuseArchivedRoomOfWritableDeal(ctx, tx, roomID)
		}
		room, err := openRoomForContent(ctx, tx, roomID)
		if err != nil {
			return err
		}
		// A removal that overlapped this one answers as the repeat does, before
		// If-Match: a retry carries the version the first one moved past.
		if _, err := storekit.LockRow(ctx, tx, documentObject, id.UUID, storekit.IncludeArchived); err != nil {
			return err
		}
		if removed, err := readArchivedDocument(ctx, tx, roomID, id); err != nil || removed.ArchivedAt != nil {
			out = removed
			return err
		}
		current, err := readDocument(ctx, tx, roomID, id)
		if err != nil {
			return err
		}
		p := storekit.NewPatch()
		p.Set("archived_at", nil, time.Now().UTC())
		if err := p.ApplyGuarded(ctx, tx, documentObject, id.UUID, ifVersion); err != nil {
			return fmt.Errorf("remove deal room document: %w", err)
		}
		auditID, err := storekit.Audit(ctx, tx, "archive", documentObject, id.UUID,
			map[string]any{columnTitle: current.Title, fieldAttachmentID: current.AttachmentId}, p.After())
		if err != nil {
			return fmt.Errorf("audit deal room document remove: %w", err)
		}
		if err := emitRoomChanged(ctx, tx, roomID, room.DealId, auditID, "documents"); err != nil {
			return err
		}
		out, err = readArchivedDocument(ctx, tx, roomID, id)
		return err
	})
	return out, err
}

// emitRoomChanged announces that something an invited buyer reads has moved.
//
// A document add, retitle or removal reaches the buyer on their next read, so
// it is exactly the fact deal_room.updated already carries for the room's own
// wording — one event for "what the buyer sees is different now", rather than
// three document-shaped types saying the same thing to the same subscribers.
func emitRoomChanged(ctx context.Context, tx pgx.Tx, roomID ids.DealRoomID, dealID openapi_types.UUID, auditID ids.UUID, field string, added ...ids.UUID) error {
	changed := eventsapi.PublicEventDealRoomUpdated{
		DealId:        dealID,
		ChangedFields: []string{field},
	}
	if len(added) > 0 {
		changed.AddedDocumentId = new(openapi_types.UUID(added[0]))
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, roomID.UUID, changed); err != nil {
		return fmt.Errorf("emit deal_room.updated: %w", err)
	}
	return nil
}
