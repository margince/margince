// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// codeBelongsToMessage refuses an edit of a message file beyond its category.
const codeBelongsToMessage = "file_belongs_to_message"

// refuseMessageFileEdit lets a message's file change only its category. The
// title, state, pin and replacement belong to the message that carried it.
func refuseMessageFileEdit(entityType string, in DocumentMetadata) error {
	if entityType != linkEntityActivity {
		return nil
	}
	beyondCategory := in.Title != nil || in.ClearTitle || in.DocState != nil || in.Pinned != nil ||
		in.Supersedes != nil || in.ClearSupersedes
	if !beyondCategory {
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
