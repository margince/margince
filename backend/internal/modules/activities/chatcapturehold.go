// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A chat screenshot held for its capture. It is stored archived, so no list,
// count or document read shows it, and only the user who dropped it reaches it
// by id. Filing a chat from it makes it live on the message. Discard deletes it,
// and the retention sweep deletes one nobody filed or discarded.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// heldChatSource is the source of a held screenshot. Filing sets it to
// attachmentSource, so a held row is an archived row with this source.
const heldChatSource = storekit.HeldChatSource

// HeldChatScreenshotRetention is how long a screenshot left without filing or
// discarding is kept. A reload loses the capture panel, so nobody can come back
// to it, and a day covers a reader who leaves the panel open.
const HeldChatScreenshotRetention = 24 * time.Hour

// reachableHeldSQL admits a live file, or a held screenshot of the caller's own.
// It takes the named argument @holder, from holderOf.
var reachableHeldSQL = `(archived_at IS NULL OR (` + storekit.HeldAttachmentSQL("attachment") + ` AND captured_by = @holder))`

// notHeldForOthersSQL admits any file, archived ones included, except a held
// screenshot someone other than the caller dropped. It takes @holder.
var notHeldForOthersSQL = `NOT (` + storekit.HeldAttachmentSQL("attachment") + ` AND captured_by IS DISTINCT FROM @holder)`

// reachClause is the row filter of a read of attachment id. Only the capture
// flow passes held, which also admits the caller's own held screenshot.
func reachClause(ctx context.Context, id ids.UUID, held bool) (string, pgx.NamedArgs) {
	if !held {
		return "archived_at IS NULL", pgx.NamedArgs{"id": id}
	}
	return reachableHeldSQL, pgx.NamedArgs{"id": id, "holder": holderOf(ctx)}
}

// NotHeldForOthersSQL is true unless file, an attachment alias, is a held
// screenshot someone other than the caller dropped. arg binds the caller's id.
func NotHeldForOthersSQL(ctx context.Context, file string, arg func(any) int) string {
	return fmt.Sprintf(`NOT (%s AND %s.captured_by IS DISTINCT FROM $%d)`,
		storekit.HeldAttachmentSQL(file), file, arg(holderOf(ctx)))
}

// holderOf is the captured_by of the caller's own held screenshots: the user
// signed in, or the product's reading job for that user. An agent on a passport
// gets none, as it may not file a chat either.
func holderOf(ctx context.Context) string {
	p, ok := principal.Actor(ctx)
	if !ok || p.UserID.IsZero() {
		return ""
	}
	switch {
	case p.Type == principal.PrincipalHuman, p.Type == principal.PrincipalSystem, p.ProductAgentForItsUser():
		return principal.HumanIDPrefix + p.UserID.String()
	}
	return ""
}

// holdField is the upload part a refused hold names.
const holdField = "hold_for_chat_capture"

// refuseUnholdable admits a hold only where the capture panel uploads. That is
// a signed-in user who may log a message, an image, and a contact, lead or deal.
// An agent's held file would carry the agent's id, which holderOf never
// matches, so nobody could file or discard it.
func refuseUnholdable(ctx context.Context, in AttachmentInput) error {
	if !in.HoldForChatCapture {
		return nil
	}
	if p, ok := principal.Actor(ctx); !ok || p.Type != principal.PrincipalHuman {
		return &ChatCaptureError{
			Field: holdField, Code: "not_signed_in",
			Message: "only a signed-in user captures a chat from a screenshot; upload the file without this flag",
		}
	}
	// Filing writes a message, so a seat that may not log one has no chat to hold.
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return err
	}
	if !slices.Contains(chatParents, in.EntityType) {
		return &ChatCaptureError{
			Field: holdField, Code: codeUnsupportedEntityType,
			Message: "a chat is captured on a contact, lead or deal; upload the file without this flag",
		}
	}
	if !slices.Contains(ChatImageMIMEs(), bareMediaType(in.ContentType)) {
		return &ChatCaptureError{
			Field: holdField, Code: "not_an_image",
			Message: "a chat is read from a JPEG, PNG, GIF or WebP screenshot; this file is none of them",
		}
	}
	return nil
}

// PurgeUnfiledChatScreenshots deletes up to limit held screenshots older than
// HeldChatScreenshotRetention, oldest first, and answers how many went. The
// retention sweep calls it as the system; a deeper backlog waits for its next pass.
func (s *Store) PurgeUnfiledChatScreenshots(ctx context.Context, limit int) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	var purged int
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		purged, err = deleteHeldScreenshots(ctx, tx, `created_at < @cutoff AND id IN (
			SELECT id FROM attachment held WHERE `+storekit.HeldAttachmentSQL("held")+` AND created_at < @cutoff
			 ORDER BY created_at LIMIT @limit)`,
			pgx.NamedArgs{"cutoff": s.now().Add(-HeldChatScreenshotRetention), "limit": limit})
		return err
	})
	return purged, err
}

// discardHeldScreenshot deletes the file if it is a held screenshot the caller
// already resolved as theirs, and reports whether it did. A screenshot filed
// since is live again, and the caller archives it as any other file.
func discardHeldScreenshot(ctx context.Context, tx pgx.Tx, id ids.UUID) (bool, error) {
	n, err := deleteHeldScreenshots(ctx, tx, `id = @id`, pgx.NamedArgs{"id": id})
	return n == 1, err
}

// deleteHeldScreenshots deletes the held rows the predicate names, with an
// audit row and an attachment.archived event each. The row's delete trigger
// hands the bytes to the stored-object reap.
func deleteHeldScreenshots(ctx context.Context, tx pgx.Tx, predicate string, args pgx.NamedArgs) (int, error) {
	rows, err := tx.Query(ctx, `DELETE FROM attachment
		 WHERE `+storekit.HeldAttachmentSQL("attachment")+` AND `+predicate+`
		 RETURNING id, entity_type, entity_id, content_type, byte_size`, args)
	if err != nil {
		return 0, fmt.Errorf("activities: deleting held chat screenshots: %w", err)
	}
	type gone struct {
		id, parentID ids.UUID
		parentType   string
		contentType  *string
		byteSize     *int64
	}
	deleted, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (gone, error) {
		var g gone
		err := row.Scan(&g.id, &g.parentType, &g.parentID, &g.contentType, &g.byteSize)
		return g, err
	})
	if err != nil {
		return 0, err
	}
	for _, g := range deleted {
		auditID, err := storekit.Audit(ctx, tx, "delete", "attachment", g.id, map[string]any{
			fieldEntityType: g.parentType, fieldEntityID: g.parentID.String(), fieldSource: heldChatSource,
		}, nil)
		if err != nil {
			return 0, err
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, g.id, eventsapi.PublicEventAttachmentArchived{
			ParentType: g.parentType, ParentId: openapi_types.UUID(g.parentID),
			ContentType: g.contentType, ByteSize: g.byteSize,
		}); err != nil {
			return 0, err
		}
	}
	return len(deleted), nil
}
