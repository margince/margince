// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The composer files an upload on the record before the send, because a send
// names files that already exist. Once the message exists, that upload is a
// file the message carried. Documents then lists it once, from its sender.

// The provenance category a sent file takes on its message, by transport.
const (
	categoryEmailAttachment   = "email_attachment"
	categoryMessageAttachment = "message_attachment"
)

// fileSentUploadsTx moves a carried file onto the message when it is the
// sender's own unsorted upload stored for a send. Its record must be one the
// message is filed under. Any other file stays, so a send takes no document off a record,
// its Documents or a deal room.
// So does a file the mail's Documents would leave off, such as a calendar part.
// The moved row keeps its id and bytes, so the delivery still reads it.
func fileSentUploadsTx(ctx context.Context, tx pgx.Tx, message ids.ActivityID, files []OutboundFile, category string) error {
	if len(files) == 0 {
		return nil
	}
	sender, err := storekit.CapturedBy(ctx)
	if err != nil {
		return err
	}
	carried := make([]ids.UUID, 0, len(files))
	for _, file := range files {
		carried = append(carried, file.AttachmentID)
	}
	rows, err := tx.Query(ctx, `SELECT at.id FROM attachment at
		 CROSS JOIN LATERAL (SELECT at.content_type, at.byte_size, at.declared_type, at.filename, at.source, @sent_message::uuid AS entity_id) moved
		 WHERE at.id = ANY(@carried) AND at.archived_at IS NULL AND at.entity_type <> @activity_entity
		   AND at.source = @upload AND at.category = @unsorted AND at.captured_by = @sender AND at.stored_for_send
		   AND at.title IS NULL AND NOT at.pinned AND at.contract_id IS NULL AND at.supersedes_id IS NULL
		   AND EXISTS (SELECT 1 FROM activity_link l
		        WHERE l.activity_id = @sent_message AND l.entity_type = at.entity_type
		          AND at.entity_id = coalesce(l.contact_id, l.company_id, l.deal_id, l.lead_id, l.project_id))
		   AND NOT EXISTS (SELECT 1 FROM attachment newer WHERE newer.supersedes_id = at.id)
		   AND NOT EXISTS (SELECT 1 FROM deal_room_document d WHERE d.attachment_id = at.id)
		   AND NOT EXISTS (SELECT 1 FROM deal_room_thread d WHERE d.attachment_id = at.id)
		   AND `+storekit.ListedMailFileSQL("moved")+`
		 ORDER BY at.id FOR UPDATE OF at`, pgx.StrictNamedArgs{
		"carried": carried, "sent_message": message, "activity_entity": linkEntityActivity,
		"upload": attachmentSource, "unsorted": categoryOther, "sender": sender,
	})
	if err != nil {
		return fmt.Errorf("activities: finding the uploads a sent message carried: %w", err)
	}
	uploads, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return fmt.Errorf("activities: finding the uploads a sent message carried: %w", err)
	}
	for _, upload := range uploads {
		if err := refileAttachment(ctx, tx, upload, message.UUID, &category); err != nil {
			return err
		}
	}
	return nil
}
