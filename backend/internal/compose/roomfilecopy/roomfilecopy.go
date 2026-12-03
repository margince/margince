// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package roomfilecopy lets a copied Deal Room copy its documents through the
// activities file copy, which owns the attachment table and its bytes. The REST
// handlers and the record tools both copy through it.
package roomfilecopy

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Copies is the dealrooms file copier over one workspace.
type Copies struct {
	db *database.DB
	// blob is read at each copy, because the object store may be wired after
	// the tool registry is built.
	blob *blobstore.Store
}

// NewCopies builds the copier over the object store blob points at.
func NewCopies(db *database.DB, blob *blobstore.Store) Copies {
	return Copies{db: db, blob: blob}
}

var _ dealrooms.FileCopier = Copies{}

// CopyFile stores a second copy of a file the caller may read.
//
//nolint:ireturn // dealrooms.FileCopier names the interface, because dealrooms may not import activities.
func (c Copies) CopyFile(ctx context.Context, attachment ids.UUID) (dealrooms.CopiedFile, error) {
	store := activities.NewStore(c.db).WithBlobstore(*c.blob)
	copied, err := store.CopyFile(ctx, attachment)
	if err != nil {
		return nil, err
	}
	return copiedRoomFile{store: store, file: copied}, nil
}

type copiedRoomFile struct {
	store *activities.Store
	file  activities.FileCopy
}

func (f copiedRoomFile) FileOnDealTx(ctx context.Context, tx pgx.Tx, deal ids.DealID) (ids.UUID, error) {
	return activities.FileCopyTx(ctx, tx, f.file, "deal", deal.UUID)
}

func (f copiedRoomFile) Discard(ctx context.Context) error {
	return f.store.DiscardFileCopy(ctx, f.file)
}
