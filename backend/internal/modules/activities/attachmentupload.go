// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The attachment WRITE path: what one upload carries, how its bytes are
// fingerprinted and measured, and the transaction that lands the object and the
// row describing it.
//
// Separate from the read side beside it because the two answer different
// questions — this one is about authority and durability before anything
// exists, that one about scope over rows that already do.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/filesniff"
	"github.com/margince/margince/backend/internal/platform/storedobjects"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/pkg/extension"
)

// AttachmentInput is one upload's server-validated inputs. captured_by is
// stamped from the principal in the store, never taken from the request.
type AttachmentInput struct {
	EntityType  string
	EntityID    ids.UUID
	Filename    string
	ContentType string
	// Content is the file, still unread. A reader rather than bytes so an
	// upload is never resident in full — the transport has already bounded it,
	// and the store reads it twice (hash, then store) by seeking back rather
	// than by keeping a copy. Its length is COUNTED on the hashing pass and
	// never declared alongside it: a size that travels beside the bytes is a
	// size that can disagree with them, and `byte_size` is a column every later
	// reader trusts.
	Content io.ReadSeeker
	// ContractID files this document against one agreement (ADR-0109). A
	// roll-up like the account column beside it, not a second parent: the
	// primary entity still owns the file's visibility.
	ContractID *ids.UUID
	// HoldForChatCapture stores a chat screenshot held for its capture
	// (chatcapturehold.go) instead of a document on the record.
	HoldForChatCapture bool
	// ForSend stores the file for the message being written, which files it
	// on itself once sent (fileSentUploadsTx).
	ForSend bool
	// Title and Category are set by a copy of another file; an upload sets
	// them afterwards through the metadata update.
	Title    *string
	Category string
}

// EmptyUploadError refuses an upload carrying no bytes. It maps to 422: the
// caller fixes it by choosing the file they meant.
//
// The size is the one COUNTED on the hashing pass, never a declared length —
// see AttachmentInput.Content for why the two are not allowed to disagree.
type EmptyUploadError struct{ Filename string }

func (e *EmptyUploadError) Error() string {
	return fmt.Sprintf("The file %q is empty, so there is nothing to upload. Choose the file again.", e.Filename)
}

// FieldFault names the part of the upload the caller must correct.
func (e *EmptyUploadError) FieldFault() (field, code, message string) {
	return "file", "empty_file", e.Error()
}

// storeAttachmentBytes declares the key provisional and then stores the bytes,
// in that order.
//
// THE ORDER IS THE POINT. A transaction that fails after the put leaves an
// object nothing references, and an erasure reads storage_key off the
// attachment row — so an object with no row is one it cannot reach. The
// declaration is what a later pass finds instead, and it has to exist before
// the bytes do. See storedobjectintent.go.
func (s *Store) storeAttachmentBytes(ctx context.Context, key string, in AttachmentInput, size int64) error {
	if err := s.recordAttachmentIntent(ctx, key); err != nil {
		return err
	}
	return s.blob.Put(ctx, key, in.Content, size, in.ContentType)
}

// mayUpload is the authority UploadAttachment checks before any bytes exist.
func (s *Store) mayUpload(ctx context.Context, in AttachmentInput) error {
	if s.blob == nil {
		return ErrBlobstoreUnconfigured
	}
	if err := requireAttachmentWrite(ctx, in.EntityType); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := ensureAttachmentParentWritableLive(ctx, tx, in.EntityType, in.EntityID); err != nil {
			return err
		}
		return ensureContractFileable(ctx, tx, in.ContractID)
	})
}

// UploadAttachment stores an object and records its metadata row, reusing
// identical files on mail a mailbox took over.
func (s *Store) UploadAttachment(ctx context.Context, in AttachmentInput) (commonapi.Attachment, error) {
	att, _, err := s.upload(ctx, in, false)
	return att, err
}

// upload checks Update on the parent's type and sight of the parent before any
// bytes are written, so a hidden record never receives an object. The object
// is put before its row commits: a row never promises bytes that are missing.
// With reuse, a live file with the same bytes on the record and agreement is
// answered instead of a copy, and the bool says so.
func (s *Store) upload(ctx context.Context, in AttachmentInput, reuse bool) (commonapi.Attachment, bool, error) {
	if err := s.mayUpload(ctx, in); err != nil {
		return commonapi.Attachment{}, false, err
	}
	by, err := storekit.CapturedBy(ctx)
	if err != nil {
		return commonapi.Attachment{}, false, err
	}

	id := ids.NewV7()
	keyWorkspace, err := s.storedKeyWorkspace(ctx)
	if err != nil {
		return commonapi.Attachment{}, false, err
	}
	key := blobstore.WorkspaceKey(keyWorkspace, string(storedobjects.KindAttachment), id.String())
	in, checksum, size, err := admitUploadedFile(ctx, in)
	if err != nil {
		return commonapi.Attachment{}, false, err
	}
	if held, found, err := s.heldBeforeStoring(ctx, in, checksum, size, reuse); err != nil || found {
		return held, found, err
	}

	if err := s.storeAttachmentBytes(ctx, key, in, size); err != nil {
		return commonapi.Attachment{}, false, err
	}

	var out commonapi.Attachment
	var reused bool
	err = s.tx(ctx, func(tx pgx.Tx) error {
		// Re-checked HERE, in the transaction that writes the column, and BOTH
		// gates are re-run rather than only the contract one. The pre-flight
		// check above runs before the bytes are stored, so a parent or an
		// agreement archived during the upload would otherwise still receive the
		// document — the row commits against a record the caller can no longer
		// see, and the reason has always been written here; it just used to
		// cover one of the two.
		if err := ensureAttachmentParentWritableLive(ctx, tx, in.EntityType, in.EntityID); err != nil {
			return err
		}
		if err := ensureContractFileable(ctx, tx, in.ContractID); err != nil {
			return err
		}
		var err error
		out, reused, err = identicalOnLockedActivity(ctx, tx, in, checksum, size, reuse)
		if err != nil || reused {
			return err
		}
		out, err = recordUploadedAttachment(ctx, tx, in, id, key, checksum, size, by)
		return err
	})
	if err == nil && reused {
		s.dropReusedUpload(ctx, key)
	}
	return out, reused, err
}

// admitUploadedFile accepts the file and digests its bytes. The checks run
// before the digest, so a refused file is never stored.
func admitUploadedFile(ctx context.Context, in AttachmentInput) (AttachmentInput, string, int64, error) {
	in, err := acceptUploadedFile(in)
	if err != nil {
		return in, "", 0, err
	}
	if err := refuseUnholdable(ctx, in); err != nil {
		return in, "", 0, err
	}
	checksum, size, err := digestUpload(in)
	return in, checksum, size, err
}

// heldBeforeStoring answers an upload with a file already held, before its
// bytes are stored. Only a reuse outside chat capture, or a file on an activity, looks.
func (s *Store) heldBeforeStoring(ctx context.Context, in AttachmentInput, checksum string, size int64, reuse bool) (commonapi.Attachment, bool, error) {
	if (reuse && !in.HoldForChatCapture) || in.EntityType == linkEntityActivity {
		return s.identicalAttachment(ctx, in, checksum, size, reuse)
	}
	return commonapi.Attachment{}, false, nil
}

// identicalOnLockedActivity locks a parent activity, so two uploads of the same
// bytes to it cannot both miss the other. Other parents never reuse here.
func identicalOnLockedActivity(ctx context.Context, tx pgx.Tx, in AttachmentInput, checksum string, size int64, reuse bool) (commonapi.Attachment, bool, error) {
	if in.EntityType != linkEntityActivity {
		return commonapi.Attachment{}, false, nil
	}
	if _, err := storekit.LockRow(ctx, tx, linkEntityActivity, in.EntityID, storekit.LiveOnly); err != nil {
		return commonapi.Attachment{}, false, err
	}
	return identicalUploadTx(ctx, tx, in, checksum, size, reuse)
}

// dropReusedUpload removes bytes that an identical held file made redundant.
// A failure only logs, because the stored-object sweep clears the key later.
func (s *Store) dropReusedUpload(ctx context.Context, key string) {
	if err := s.discardUnrecordedUpload(ctx, key); err != nil {
		slog.WarnContext(ctx, "activities: the stored-object sweep will clear an unused upload", "err", err)
	}
}

func (s *Store) discardUnrecordedUpload(ctx context.Context, key string) error {
	if err := s.blob.Delete(ctx, key); err != nil {
		return err
	}
	return s.tx(ctx, func(tx pgx.Tx) error { return storedobjects.Clear(ctx, tx, key) })
}

func recordUploadedAttachment(ctx context.Context, tx pgx.Tx, in AttachmentInput, id ids.UUID, key, checksum string, size int64, by string) (commonapi.Attachment, error) {
	source := attachmentSource
	if in.HoldForChatCapture {
		source = heldChatSource
	}
	if _, err := tx.Exec(ctx, `
			INSERT INTO attachment (id, entity_type, entity_id, filename,
				content_type, byte_size, storage_key, checksum, source, captured_by,
				contract_id, archived_at, title, category, stored_for_send)
			VALUES (@id, @parent_type, @parent, @filename, @media, @size, @storage, @checksum, @source, @by,
				@agreement, CASE WHEN @on_hold THEN now() END, @title, @category, @for_send)`, pgx.StrictNamedArgs{
		"id": id, "parent_type": in.EntityType, "parent": in.EntityID, "filename": in.Filename,
		"media": optional.NonEmpty(in.ContentType), "size": size, "storage": key, "checksum": checksum,
		fieldSource: source, "by": by, "agreement": in.ContractID, "on_hold": in.HoldForChatCapture,
		fieldTitle: in.Title, fieldCategory: storedCategory(in.Category, in.ContractID), "for_send": in.ForSend,
	}); err != nil {
		return commonapi.Attachment{}, err
	}
	if err := announceUploadedAttachment(ctx, tx, id, in, size); err != nil {
		return commonapi.Attachment{}, err
	}
	// The key stops being provisional in the transaction that gave it a row.
	if err := storedobjects.Clear(ctx, tx, key); err != nil {
		return commonapi.Attachment{}, err
	}
	return readAttachment(ctx, tx, id)
}

// identicalAttachment is the oldest live file with these bytes against the same
// agreement. With reuse it is one the record's Documents shows the caller, or one
// filed on it. Without, it is only a captured file of mail a mailbox took over.
func (s *Store) identicalAttachment(ctx context.Context, in AttachmentInput, checksum string, size int64, reuse bool) (commonapi.Attachment, bool, error) {
	var held commonapi.Attachment
	found := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := ensureAttachmentParentVisible(ctx, tx, in.EntityType, in.EntityID); err != nil {
			return err
		}
		var err error
		held, found, err = identicalUploadTx(ctx, tx, in, checksum, size, reuse)
		return err
	})
	return held, found, err
}

func identicalUploadTx(ctx context.Context, tx pgx.Tx, in AttachmentInput, checksum string, size int64, reuse bool) (commonapi.Attachment, bool, error) {
	if reuse && listsDocuments(in.EntityType) {
		return identicalListedTx(ctx, tx, in, checksum, size)
	}
	if !reuse {
		taken, err := AssertedMailTakenOverTx(ctx, tx, ids.From[ids.ActivityKind](in.EntityID), "", false)
		if err != nil || !taken {
			return commonapi.Attachment{}, false, err
		}
	}
	var id ids.UUID
	err := tx.QueryRow(ctx, `
			SELECT id FROM attachment
			 WHERE entity_type = @kind AND entity_id = @id AND checksum = @checksum AND byte_size = @size
			   AND contract_id IS NOT DISTINCT FROM @contract AND `+reusableAttachmentSQL+`
			   AND (@reuse OR external_source_id IS NOT NULL)
			 ORDER BY created_at, id LIMIT 1`, pgx.StrictNamedArgs{
		"kind": in.EntityType, "id": in.EntityID, "checksum": checksum, "size": size, "contract": in.ContractID, "reuse": reuse,
	}).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return commonapi.Attachment{}, false, nil
	}
	if err != nil {
		return commonapi.Attachment{}, false, fmt.Errorf("find an identical file on the record: %w", err)
	}
	held, err := readAttachment(ctx, tx, id)
	return held, err == nil, err
}

// identicalListedTx is the oldest file with these bytes that the record's
// Documents already lists to this reader. That list holds the record's chats'
// and mails' files too, so a file a customer sent is not stored a second time.
func identicalListedTx(ctx context.Context, tx pgx.Tx, in AttachmentInput, checksum string, size int64) (commonapi.Attachment, bool, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where, err := listedDocumentsClause(ctx, in.EntityType, in.EntityID, arg)
	if err != nil {
		return commonapi.Attachment{}, false, err
	}
	query := sprintf(`SELECT at.id FROM attachment at
		 WHERE %s AND NOT at.bytes_withheld AND at.checksum = $%d AND at.byte_size = $%d
		   AND at.contract_id IS NOT DISTINCT FROM $%d
		 ORDER BY at.created_at, at.id LIMIT 1`,
		where, arg(checksum), arg(size), arg(in.ContractID))
	var id ids.UUID
	err = tx.QueryRow(ctx, query, args...).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return commonapi.Attachment{}, false, nil
	}
	if err != nil {
		return commonapi.Attachment{}, false, fmt.Errorf("find an identical file in the record's documents: %w", err)
	}
	held, err := readAttachment(ctx, tx, id)
	return held, err == nil, err
}

// acceptUploadedFile makes the typed name safe and settles the stored type.
//
// The name a stranger or a rep typed is made safe before it reaches the column,
// by the same function the capture path runs every sender-supplied name
// through, for the same reasons: a name is presentational only (nothing opens
// a file by it), it is read back in a log line, a CSV export and a park
// reason, and it renders in a list. A path separator, a line break, or a
// bidirectional override in it rewrites whichever of those quotes it.
//
// It runs in the store rather than at the transport, so every producer of an
// attachment row is covered by one call rather than by each transport
// remembering: an uploaded file and a captured one land in the same column
// and are shown by the same list.
//
// The type is resolved from the typed name and then held against the bytes.
// digestUpload counts and hashes the bytes, and refuses an empty file before
// any object is stored. The counted size decides, because a declared length can
// disagree with the bytes.
func digestUpload(in AttachmentInput) (string, int64, error) {
	checksum, size, err := blobstore.Digest(in.Content)
	if err != nil {
		return "", 0, err
	}
	if size == 0 {
		return "", 0, &EmptyUploadError{Filename: in.Filename}
	}
	return checksum, size, nil
}

func acceptUploadedFile(in AttachmentInput) (AttachmentInput, error) {
	typed := in.Filename
	in.Filename = extension.SafeFilename(in.Filename, 0)
	mediaType, err := resolveAttachmentType(in.ContentType, typed, in.Filename)
	if err != nil {
		return in, err
	}
	// Only the bytes catch a program renamed to .pdf.
	contradicted, err := filesniff.Contradicts(mediaType, filesniff.DeclaredCharset(in.ContentType), in.Content)
	if err != nil {
		return in, err
	}
	if contradicted {
		return in, &UnsupportedFileTypeError{Filename: in.Filename}
	}
	in.Filename = nameForType(in.Filename, mediaType)
	in.ContentType = mediaType
	return in, nil
}

// announceUploadedAttachment writes the audit row and the outbox row that say a
// file arrived, in the transaction that wrote the file's own row. That is the
// write shape every other mutation keeps, and without the outbox row no
// subscriber learns of an upload except by polling the list.
//
// The filename is in the audit row and not in the event. The audit row answers
// to an auditor inside the workspace; the event travels to whoever subscribed,
// and a name a rep typed can be the sensitive part by itself.
func announceUploadedAttachment(
	ctx context.Context, tx pgx.Tx, id ids.UUID, in AttachmentInput, size int64,
) error {
	auditID, err := storekit.Audit(ctx, tx, "create", "attachment", id, nil, map[string]any{
		fieldEntityType: in.EntityType,
		fieldEntityID:   in.EntityID.String(),
		"filename":      in.Filename,
		"byte_size":     size,
	})
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, auditID, id, eventsapi.PublicEventAttachmentCreated{
		ParentType:  in.EntityType,
		ParentId:    openapi_types.UUID(in.EntityID),
		ContentType: optional.NonEmpty(in.ContentType),
		ByteSize:    &size,
	})
}
