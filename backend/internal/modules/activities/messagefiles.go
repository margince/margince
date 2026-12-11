// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// withMessageFiles lists the files each readable chat message carried, in one
// statement over the page, so a thread draws them without a request per message.
func withMessageFiles(ctx context.Context, tx pgx.Tx, page []crmcontracts.Activity) error {
	messages := messageIDsOf(page)
	if len(messages) == 0 {
		return nil
	}
	// A file kept by name only says so, as on a mail. Then no picture or player
	// is drawn for bytes the server will not serve.
	rows, err := tx.Query(ctx, `SELECT at.entity_id, at.id, at.filename, at.byte_size, at.content_type, at.bytes_withheld, at.checksum IS NOT NULL
	 FROM attachment at JOIN activity a ON a.id = at.entity_id
	 WHERE at.entity_type = 'activity' AND at.entity_id = ANY(@messages) AND at.archived_at IS NULL
	   AND a.restricted_at IS NULL AND `+arrivedWithMessage("at")+`
	 ORDER BY at.entity_id, at.id`, pgx.StrictNamedArgs{"messages": messages})
	if err != nil {
		return fmt.Errorf("activities: reading the files of a page of chat messages: %w", err)
	}
	files := map[ids.UUID][]crmcontracts.EmailAttachmentSummary{}
	for rows.Next() {
		var activityID ids.UUID
		var file crmcontracts.EmailAttachmentSummary
		var withheld, fingerprinted bool
		if err := rows.Scan(&activityID, &file.Id, &file.Filename, &file.ByteSize, &file.ContentType, &withheld, &fingerprinted); err != nil {
			rows.Close()
			return fmt.Errorf("activities: reading the files of a page of chat messages: %w", err)
		}
		if withheld {
			file.BytesWithheld, file.WithheldReason = &withheld, withheldReason(fingerprinted)
		}
		files[activityID] = append(files[activityID], file)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("activities: reading the files of a page of chat messages: %w", err)
	}
	for i := range page {
		if carried, ok := files[ids.UUID(page[i].Id)]; ok {
			page[i].MessageFiles = &carried
		}
	}
	return nil
}
