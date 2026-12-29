// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// What a message carries, resolved at the moment it is sent.
//
// The caller names files by id; the send stores a SNAPSHOT of each one's
// metadata (ADR-0086/A131 §4). A pointer would let a later edit rewrite history
// — archive or supersede the document tomorrow and the timeline would change
// what it says a message sent today contained. A snapshot cannot.
//
// Resolution is a READ, and it carries the read's gate: GetAttachmentMeta
// refuses a file whose parent record the sender cannot see, so a rep cannot
// attach a document by guessing its id.

import (
	"context"
	"errors"
	"fmt"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// OutboundFile is one file this message carries, as it was when the message was
// staged. The BYTES are not here: they are read from the object store at
// transmit, so a delivery sitting on a retry ladder does not hold every
// attachment it might ever send in the database.
//
// The tags name the keys the staged snapshot is stored under, so this type
// reads that snapshot back as well as writing it — what the timeline says a
// message carried is the same set of files, in the same spelling, that the
// send handed the delivery. The two ends are held together by
// TestTheStagedFileSnapshotIsReadBackInTheSpellingItWasWrittenIn.
type OutboundFile struct {
	AttachmentID ids.UUID `json:"attachment_id"`
	Filename     string   `json:"filename"`
	ContentType  string   `json:"content_type,omitempty"`
	ByteSize     int64    `json:"byte_size,omitempty"`
	Checksum     string   `json:"checksum,omitempty"`
}

// attachmentIDsFrom reads the contract's optional attachment_ids into the
// module's own id type.
//
// ONE spelling for both transports: mail and a channel reply accept the same
// field with the same meaning, and two hand-rolled conversions are two places a
// nil list could become a non-nil empty one — which is the difference between
// "no files" and "a set the send has to resolve".
func attachmentIDsFrom(attachments *[]openapi_types.UUID) []ids.UUID {
	if attachments == nil {
		return nil
	}
	out := make([]ids.UUID, 0, len(*attachments))
	for _, id := range *attachments {
		out = append(out, ids.UUID(id))
	}
	return out
}

// maxAttachmentsPerSend is the most files one message may name.
//
// It mirrors `attachment_ids`' own `maxItems: 10` in the contract, and mirroring
// it in code is not belt-and-braces: NOTHING in this stack validates a request
// body against the schema, so the contract's cap is documentation until some Go
// enforces it. Unenforced, one request naming the same readable file thousands of
// times costs a transaction per element here, a jsonb array of that size on the
// delivery row, and a re-read of every element on every retry attempt — from a
// body well inside the chassis ceiling.
//
// Bound in ONE place because both transports resolve through here, and the pair
// is held to the contract by
// TestTheSendAttachmentCapMatchesTheContract.
const maxAttachmentsPerSend = 10

// TooManyAttachmentsError refuses a send naming more files than one message may
// carry. It maps to 422 with the limit in the message, because the caller can
// only fix it by sending fewer.
type TooManyAttachmentsError struct{ Named, Limit int }

func (e *TooManyAttachmentsError) Error() string {
	return fmt.Sprintf(
		"this message names %d files and a message may carry at most %d; send the rest as a second message",
		e.Named, e.Limit)
}

// FieldFault names the field the caller must shorten.
func (e *TooManyAttachmentsError) FieldFault() (field, code, message string) {
	return "attachment_ids", "too_many_attachments", e.Error()
}

// EmptyAttachmentError refuses a send carrying a file with no content. It maps
// to 422: the caller fixes it by attaching the file they meant.
//
// A file with nothing in it is not a limit one transport dislikes — no send
// path anywhere can do anything useful with it, and a provider that refuses it
// answers with a transport error that reads like a transient condition, so the
// delivery burns its whole retry ladder on a file that will never have bytes.
// Refused here, where the sender still has the file in front of them.
//
// "No recorded size" is refused by the SAME rule rather than admitted as a
// maybe. The column is nullable while every writer records a real count, so an
// unmeasured row is not a state the product reaches — and if one ever appears,
// a send is the wrong place to discover that nobody knows what is in it.
type EmptyAttachmentError struct{ Filename string }

func (e *EmptyAttachmentError) Error() string {
	return fmt.Sprintf(
		"%q has no content, so it cannot be sent; attach the file again, or remove it from this message",
		e.Filename)
}

// FieldFault names the field the caller must correct.
func (e *EmptyAttachmentError) FieldFault() (field, code, message string) {
	return "attachment_ids", "empty_attachment", e.Error()
}

// WithheldAttachmentError names a file recorded from private mail by name only:
// there are no bytes to send.
type WithheldAttachmentError struct{ Filename string }

func (e *WithheldAttachmentError) Error() string {
	return fmt.Sprintf(
		"%q came with private mail and was not kept, so it cannot be sent; remove it from this message",
		e.Filename)
}

// FieldFault names the field the caller must correct.
func (e *WithheldAttachmentError) FieldFault() (field, code, message string) {
	return "attachment_ids", "withheld_attachment", e.Error()
}

// boundAttachmentIDs collapses repeats and refuses a set larger than one
// message may carry.
//
// A function of its ARGUMENT alone, apart from the resolve it guards, so both
// answers are provable without a database — and so the refusal happens before
// anything is read, which is the point of a bound on how much work a request may
// ask for.
//
// The cap applies to the DE-DUPLICATED count. Counting repeats would refuse a
// legitimate send while admitting the same total work under a shorter list, and
// a message carrying one file twice is not something a message can mean: the
// recipient would see the same document in two parts.
func boundAttachmentIDs(attachmentIDs []ids.UUID) ([]ids.UUID, error) {
	unique := make([]ids.UUID, 0, len(attachmentIDs))
	seen := make(map[ids.UUID]bool, len(attachmentIDs))
	for _, id := range attachmentIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) > maxAttachmentsPerSend {
		return nil, &TooManyAttachmentsError{Named: len(unique), Limit: maxAttachmentsPerSend}
	}
	return unique, nil
}

// PreviewSendAttachments turns the caller's ids into the snapshot the delivery
// keeps.
//
// It refuses the whole send when one file cannot be resolved rather than
// dropping that file and going on. A message whose recipient sees fewer files
// than the sender attached is a message nobody is told is wrong — the same
// reasoning the dispatcher's carriage gate applies later, applied here at the
// first point where the difference is visible.
func (s *Store) PreviewSendAttachments(ctx context.Context, attachmentIDs []ids.UUID) ([]OutboundFile, error) {
	if len(attachmentIDs) == 0 {
		return nil, nil
	}
	unique, err := boundAttachmentIDs(attachmentIDs)
	if err != nil {
		return nil, err
	}
	out := make([]OutboundFile, 0, len(unique))
	for _, id := range unique {
		file, err := s.sendableFile(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, file)
	}
	return out, nil
}

// sendableFile is what a send would carry for this id, or its refusal. The
// scheduled read asks it too, so an edit offers only what the fire would take.
func (s *Store) sendableFile(ctx context.Context, id ids.UUID) (OutboundFile, error) {
	meta, err := s.GetAttachmentMeta(ctx, id)
	if err != nil {
		// The sentinel travels: an unseen file is the 404 the attachment read
		// gives. The transport maps it, so this layer needs no words of its own.
		return OutboundFile{}, fmt.Errorf("resolving an attached file: %w", err)
	}
	// Refused here, where the sender can act: a private message's file has a size
	// and no bytes, so it would fail only at delivery. Asked first, so an empty
	// withheld file is not told to be attached again.
	if meta.BytesWithheld != nil && *meta.BytesWithheld {
		return OutboundFile{}, &WithheldAttachmentError{Filename: meta.Filename}
	}
	if meta.ByteSize == nil || *meta.ByteSize <= 0 {
		return OutboundFile{}, &EmptyAttachmentError{Filename: meta.Filename}
	}
	return OutboundFile{
		AttachmentID: id,
		Filename:     meta.Filename,
		ContentType:  optional.OrEmpty(meta.ContentType),
		ByteSize:     *meta.ByteSize,
		Checksum:     optional.OrEmpty(meta.Checksum),
	}, nil
}

// fileRefusedAtSend tells a file the send would refuse apart from a failure to
// ask about it, which must not read as the file being gone.
func fileRefusedAtSend(err error) bool {
	var withheld *WithheldAttachmentError
	var empty *EmptyAttachmentError
	return errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) ||
		errors.As(err, &withheld) || errors.As(err, &empty)
}

// resolvedFiles is a set of chosen files as its reader sees them now. It holds
// the ones a send would carry, in the order chosen, and a count of the rest.
type resolvedFiles struct {
	attachable  []OutboundFile
	unavailable int
}

// scheduledFilesOf sorts a waiting message's frozen files by what its send would
// do with each today. A message past waiting resolves nothing: no edit reaches it.
func (s *Store) scheduledFilesOf(ctx context.Context, row ScheduledSend) (resolvedFiles, error) {
	if row.Status != ScheduledStatusScheduled && row.Status != ScheduledStatusHeld {
		return resolvedFiles{}, nil
	}
	chosen, malformed := frozenAttachmentIDs(row.frozen.AttachmentIDs)
	files, err := sortChosenFiles(ctx, chosen, s.sendableFile)
	if err != nil {
		return resolvedFiles{}, err
	}
	files.unavailable += malformed
	return files, nil
}

// frozenAttachmentIDs reads the ids a waiting message froze as text, and counts
// one that does not parse.
func frozenAttachmentIDs(frozen []string) (chosen []ids.UUID, malformed int) {
	for _, raw := range frozen {
		id, err := ids.Parse(raw)
		if err != nil {
			malformed++
			continue
		}
		chosen = append(chosen, id)
	}
	return chosen, malformed
}

// sortChosenFiles counts an id the send could not carry instead of refusing it.
// A read that answered with the send's own 4xx would hide the message it reads.
func sortChosenFiles(
	ctx context.Context, chosen []ids.UUID, sendable func(context.Context, ids.UUID) (OutboundFile, error),
) (resolvedFiles, error) {
	var files resolvedFiles
	seen := make(map[ids.UUID]bool, len(chosen))
	for _, id := range chosen {
		if seen[id] {
			continue
		}
		seen[id] = true
		if len(seen) > maxAttachmentsPerSend {
			files.unavailable++
			continue
		}
		file, err := sendable(ctx, id)
		switch {
		case err == nil:
			files.attachable = append(files.attachable, file)
		case fileRefusedAtSend(err):
			files.unavailable++
		default:
			return resolvedFiles{}, err
		}
	}
	return files, nil
}
