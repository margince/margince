// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Archiving a file: this subsystem's delete, and the event that states it.
//
// Its own file because attachment.go had grown past the length a reader can
// hold at once, and because the archive is where the before-image matters,
// what the event says about a file is read while the file is still live.

import (
	"context"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ArchiveAttachment soft-deletes the row (identical to the module's other
// archive verbs). The object bytes are retained: authoritative byte-erasure is
// the Art. 17 path, matching how every archived record's data persists until
// erasure. A held chat screenshot is deleted instead (chatcapturehold.go).
// Authority inherits from the parent (Update + row scope). A file the caller
// cannot see is ErrNotFound; a second archive of a visible archived file is a
// no-op.
func (s *Store) ArchiveAttachment(ctx context.Context, id ids.UUID) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		// Locked before the parent is read. A chat filing that moves the file
		// commits first, so the parent below is the one it now has. Two archives
		// of one file serialise here, and the second reads the first as archived.
		if _, err := storekit.LockRow(ctx, tx, "attachment", id, storekit.IncludeArchived); err != nil {
			return err
		}
		entityType, err := resolveArchivableAttachmentParent(ctx, tx, id, principal.ActionUpdate)
		if err != nil {
			return err
		}
		if discarded, err := discardHeldScreenshot(ctx, tx, id); err != nil || discarded {
			return err
		}
		// A second archive writes, audits and emits nothing. Two envelopes would
		// carry different event ids, so consumer dedupe would not collapse them.
		if archived, err := auth.ArchivedAlready(ctx, tx, "attachment", id); err != nil || archived {
			return err
		}
		// Read before the archive, because the event states what the file was.
		// its parent, type and size are facts about the row that is leaving the
		// live listings, and a read afterwards would have to ask for an archived
		// row to get them.
		before, err := readAttachment(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE attachment SET archived_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		auditID, err := storekit.Audit(ctx, tx, "archive", "attachment", id, nil, map[string]any{
			fieldEntityType: entityType,
		})
		if err != nil {
			return err
		}
		// Archiving is this subsystem's delete, so it carries the same event
		// shape as the other two mutations rather than a bare notification: a
		// subscriber keeping its own index of a record's files needs to know
		// which parent lost one without reading back a row it can no longer
		// list.
		return storekit.EmitEvent(ctx, tx, auditID, id, eventsapi.PublicEventAttachmentArchived{
			ParentType:  entityType,
			ParentId:    openapi_types.UUID(before.EntityId),
			ContentType: before.ContentType,
			ByteSize:    before.ByteSize,
		})
	})
}
