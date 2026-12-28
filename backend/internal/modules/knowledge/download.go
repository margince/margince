// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package knowledge

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5"

	knowledgeapi "github.com/margince/margince/backend/internal/contracts/knowledge"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// OpenForDownload streams a document's own bytes, with what a download needs to
// name the file.
//
// This is what a citation POINTS AT. An answer names the document a sentence
// rests on and quotes it; without a way to open the file the reader cannot see
// the quote in place, and a citation nobody can follow is a citation in name
// only. The RBAC migration already says as much — the document read grant is
// there so "the contact who received a cited answer can open what it cited" —
// and this is the code that makes the sentence true.
//
// Gated on knowledge_document:read, which every seeded role holds, because the
// contact who received the answer is the contact who needs to check it.
func (s *Store) OpenForDownload(ctx context.Context, documentID ids.UUID) (knowledgeapi.KnowledgeDocument, io.ReadCloser, error) {
	if err := auth.Require(ctx, "knowledge_document", principal.ActionRead); err != nil {
		return knowledgeapi.KnowledgeDocument{}, nil, err
	}
	var doc knowledgeapi.KnowledgeDocument
	var src IngestSource
	if err := s.tx(ctx, func(tx pgx.Tx) error {
		var failed bool
		if err := tx.QueryRow(ctx,
			`SELECT storage_key, checksum, ingest_status = 'failed' FROM knowledge_document
			  WHERE id = $1 AND archived_at IS NULL`,
			documentID).Scan(&src.StorageKey, &src.Checksum, &failed); err != nil {
			return notFoundOr(err, "read the document to download")
		}
		// A failed ingest deletes the stored bytes and keeps the row, so there
		// is nothing to send.
		//
		// The object store answered the missing key with a read error, so the
		// server reported a fault for a state it had itself created.
		if failed {
			return fmt.Errorf("%w: this document failed to read and its bytes were not kept",
				apperrors.ErrNotFound)
		}
		var rerr error
		doc, rerr = readDocument(ctx, tx, documentID, s.embedIdentity())
		return rerr
	}); err != nil {
		return knowledgeapi.KnowledgeDocument{}, nil, err
	}
	// The blobstore check moved into openContent with the rest of the choice:
	// a handbook page downloads from an installation that has no object storage
	// at all, and a guard here would have refused exactly those installations
	// the citation they were just handed.
	body, err := s.openIngestContent(ctx, src)
	if errors.Is(err, ErrHandbookPageGone) {
		return knowledgeapi.KnowledgeDocument{}, nil, fmt.Errorf("%w: this release does not hold that handbook page yet", apperrors.ErrNotFound)
	}
	if err != nil {
		return knowledgeapi.KnowledgeDocument{}, nil, err
	}
	return doc, body, nil
}
