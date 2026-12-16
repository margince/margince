// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// codeBelongsToMessage refuses an edit of a message file beyond its category.
const codeBelongsToMessage = "file_belongs_to_message"

// messageKinds are the activity kinds that carry files as a message does: mail
// and chat. A note or meeting holds only files a user uploaded to it.
var messageKinds = []string{kindEmail, KindMessage}

// refuseMessageFileEdit lets a message's file change only its category. The
// title, state, pin and replacement belong to the message that carried it.
func refuseMessageFileEdit(ctx context.Context, tx pgx.Tx, id ids.UUID, entityType string, in DocumentMetadata) error {
	beyondCategory := in.Title != nil || in.ClearTitle || in.DocState != nil || in.Pinned != nil ||
		in.Supersedes != nil || in.ClearSupersedes
	if entityType != linkEntityActivity || !beyondCategory {
		return nil
	}
	// Only a live activity of another kind frees the file, so a held message
	// stays refused.
	var onOtherKind bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attachment at JOIN activity p ON p.id = at.entity_id
		 WHERE at.id = $1 AND p.archived_at IS NULL AND p.kind <> ALL($2))`, id, messageKinds).Scan(&onOtherKind); err != nil {
		return fmt.Errorf("activities: reading the kind of a file's activity: %w", err)
	}
	if onOtherKind {
		return nil
	}
	return &values.ParseError{
		Field: "category", Code: codeBelongsToMessage,
		Message: "a file that came with a message keeps its title, state and pin; change only its category",
	}
}

// UpdateAttachmentMetadataByUser is UpdateAttachmentMetadata for a user or
// agent editing through the API: a file that came with a message may change
// only its category. UpdateAttachmentMetadata stays the system's write.
func (s *Store) UpdateAttachmentMetadataByUser(
	ctx context.Context, id ids.UUID, in DocumentMetadata,
) (crmcontracts.Attachment, error) {
	return s.writeAttachmentMetadata(ctx, id, in, true)
}

// UpdateAttachmentMetadata sets what a document is, its state and what it replaces.
// Authority comes from the parent: a parent out of scope answers not-found, so the file stays hidden.
func (s *Store) UpdateAttachmentMetadata(
	ctx context.Context, id ids.UUID, in DocumentMetadata,
) (crmcontracts.Attachment, error) {
	return s.writeAttachmentMetadata(ctx, id, in, false)
}
