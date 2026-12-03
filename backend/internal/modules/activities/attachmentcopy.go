// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// A file copied onto another record. The copy gets its own bytes under its own
// key, so purging either file never takes the other's bytes.

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/storedobjects"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// FileCopy is a file's bytes stored again under a new key, before any row
// names them. FileCopyTx gives it a row; DiscardFileCopy removes it if none did.
type FileCopy struct {
	id       ids.UUID
	key      string
	file     AttachmentInput
	checksum string
	size     int64
	// sourceType is the record type the source was filed on; reading its
	// files is the authority that made the copy and may discard it.
	sourceType string
}

// CopyFile stores a second copy of a live file the caller may read. The key is
// declared provisional before the put, as an upload's is, so a copy whose row
// never commits is reaped. A withheld file or a link has no bytes to copy and
// answers ErrBytesWithheld.
func (s *Store) CopyFile(ctx context.Context, source ids.UUID) (FileCopy, error) {
	meta, body, err := s.openReachable(ctx, source, false)
	if err != nil {
		return FileCopy{}, err
	}
	copied, err := s.storeCopy(ctx, copyOf(meta), body)
	if closeErr := body.Close(); err == nil && closeErr != nil {
		return FileCopy{}, errors.Join(closeErr, s.DiscardFileCopy(ctx, copied))
	}
	return copied, err
}

func copyOf(meta crmcontracts.Attachment) FileCopy {
	c := FileCopy{
		sourceType: string(meta.EntityType),
		file:       AttachmentInput{Filename: meta.Filename, Title: meta.Title, Category: copiedCategory(meta.Category)},
	}
	if meta.ContentType != nil {
		c.file.ContentType = *meta.ContentType
	}
	if meta.ByteSize != nil {
		c.size = *meta.ByteSize
	}
	if meta.Checksum != nil {
		c.checksum = *meta.Checksum
	}
	return c
}

func (s *Store) storeCopy(ctx context.Context, c FileCopy, body io.Reader) (FileCopy, error) {
	keyWorkspace, err := s.storedKeyWorkspace(ctx)
	if err != nil {
		return FileCopy{}, err
	}
	c.id = ids.NewV7()
	c.key = blobstore.WorkspaceKey(keyWorkspace, string(storedobjects.KindAttachment), c.id.String())
	if err := s.recordAttachmentIntent(ctx, c.key); err != nil {
		return FileCopy{}, err
	}
	if err := s.blob.Put(ctx, c.key, body, c.size, c.file.ContentType); err != nil {
		return FileCopy{}, fmt.Errorf("store the copy of a file: %w", err)
	}
	return c, nil
}

// copiedCategory keeps what a user may say a document is. A provenance value
// says how the source arrived, which is not true of the copy.
func copiedCategory(category *crmcontracts.AttachmentCategory) string {
	if category == nil {
		return ""
	}
	if _, ok := addableLinkCategories[string(*category)]; !ok {
		return ""
	}
	return string(*category)
}

// FileCopyTx files a copy on a live record the caller may change, in the
// caller's transaction, with the source's name, title and category. It writes
// the audit and outbox rows an upload writes.
func FileCopyTx(ctx context.Context, tx pgx.Tx, c FileCopy, entityType string, entityID ids.UUID) (ids.UUID, error) {
	if err := requireAttachmentWrite(ctx, entityType); err != nil {
		return ids.UUID{}, err
	}
	if err := ensureAttachmentParentWritableLive(ctx, tx, entityType, entityID); err != nil {
		return ids.UUID{}, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return ids.UUID{}, err
	}
	in := c.file
	in.EntityType, in.EntityID = entityType, entityID
	if _, err := recordUploadedAttachment(ctx, tx, in, c.id, c.key, c.checksum, c.size, by); err != nil {
		return ids.UUID{}, err
	}
	return c.id, nil
}

// DiscardFileCopy removes a copy's bytes when no row names its key, which is
// the case after the transaction that would have filed it rolled back.
func (s *Store) DiscardFileCopy(ctx context.Context, c FileCopy) error {
	if c.key == "" {
		return nil
	}
	if err := requireParentOrHide(ctx, c.sourceType, principal.ActionRead); err != nil {
		return err
	}
	var named bool
	if err := s.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM attachment WHERE storage_key = $1)`, c.key).Scan(&named)
	}); err != nil {
		return fmt.Errorf("check whether a copied file was filed: %w", err)
	}
	if named {
		return nil
	}
	return s.discardUnrecordedUpload(ctx, c.key)
}
