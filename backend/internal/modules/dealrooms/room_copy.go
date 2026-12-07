// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

// A room opened as a copy of another room. It takes the source's wording, and
// each document the source hands its buyers as a new file in the new deal's
// Files. Who was invited and what was said are never copied.

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// FileCopier copies one file of a deal's Files area. The attachment table and
// its bytes belong to activities, so compose injects this.
type FileCopier interface {
	// CopyFile stores a second copy of a file the caller may read.
	CopyFile(ctx context.Context, attachment ids.UUID) (CopiedFile, error)
}

// CopiedFile is a copy's bytes, stored before any row names them.
type CopiedFile interface {
	// FileOnDealTx files the copy on the deal in the room's transaction and
	// answers the new attachment.
	FileOnDealTx(ctx context.Context, tx pgx.Tx, deal ids.DealID) (ids.UUID, error)
	// Discard removes the bytes once the room's transaction did not commit.
	Discard(ctx context.Context) error
}

var errNoFileCopier error = &httperr.DetailedError{
	Status: http.StatusNotImplemented, Code: "not_implemented",
	Detail: "This server has no object store configured, so a room cannot be copied with its files here.",
}

// roomCopy is what the source room gives the new one.
type roomCopy struct {
	title     string
	welcome   *string
	documents []crmcontracts.DealRoomDocument
}

// copyRoom opens a room as a copy of in.SourceRoomID. The bytes are copied
// before the room's transaction, as an upload's are. A copy the transaction
// did not file is discarded, so a failed copy leaves no room and no file.
func (s *Store) copyRoom(ctx context.Context, in CreateRoomInput, by string) (crmcontracts.DealRoom, error) {
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return crmcontracts.DealRoom{}, err
	}
	source, err := s.readRoomCopy(ctx, in)
	if err != nil {
		return crmcontracts.DealRoom{}, err
	}
	// After the read, so a room the caller cannot see answers 404 everywhere.
	if s.files == nil {
		return crmcontracts.DealRoom{}, errNoFileCopier
	}
	in.Title, in.WelcomeMessage = source.title, source.welcome
	copies := make([]CopiedFile, 0, len(source.documents))
	discard := func() {
		for _, file := range copies {
			if err := file.Discard(ctx); err != nil {
				slog.WarnContext(ctx, "dealrooms: the stored-object sweep will clear a file copied for a room that was not created", "err", err)
			}
		}
	}
	for _, doc := range source.documents {
		file, err := s.files.CopyFile(ctx, ids.UUID(doc.AttachmentId))
		if err != nil {
			discard()
			return crmcontracts.DealRoom{}, err
		}
		copies = append(copies, file)
	}
	var out crmcontracts.DealRoom
	err = s.tx(ctx, func(tx pgx.Tx) error {
		room, err := createRoomTx(ctx, tx, in, by)
		if err != nil {
			return err
		}
		roomID := ids.From[ids.DealRoomKind](ids.UUID(room.Id))
		for i, doc := range source.documents {
			attachment, err := copies[i].FileOnDealTx(ctx, tx, in.DealID)
			if err != nil {
				return err
			}
			if _, err := addDocumentTx(ctx, tx, roomID, AddDocumentInput{
				AttachmentID: attachment, GroupKey: string(doc.GroupKey), Title: doc.Title,
				Position: doc.Position, Source: in.Source,
			}, by); err != nil {
				return err
			}
		}
		out, err = readRoom(ctx, tx, roomID)
		return err
	})
	if err != nil {
		discard()
	}
	return out, err
}

// readRoomCopy reads the source room the caller may see and the title and
// welcome the new room takes. A title or welcome the caller gave wins. Of the
// documents the source hands its buyers, it keeps those the caller may read.
func (s *Store) readRoomCopy(ctx context.Context, in CreateRoomInput) (roomCopy, error) {
	if err := requireRoomRead(ctx); err != nil {
		return roomCopy{}, err
	}
	out := roomCopy{title: in.Title, welcome: in.WelcomeMessage}
	err := s.tx(ctx, func(tx pgx.Tx) error {
		source, err := readRoom(ctx, tx, *in.SourceRoomID)
		if err != nil {
			return err
		}
		// Asked before any bytes are copied, so a refused create, an archived deal
		// included, stores nothing.
		if err := auth.EnsureWritableLive(ctx, tx, dealTable, in.DealID.UUID); err != nil {
			return err
		}
		documents, err := documentRows(ctx, tx, *in.SourceRoomID)
		if err != nil {
			return err
		}
		for _, doc := range documents {
			if doc.ReachesBuyer != nil && *doc.ReachesBuyer {
				out.documents = append(out.documents, doc)
			}
		}
		if out.welcome == nil && !in.WelcomeCleared {
			out.welcome = source.WelcomeMessage
		}
		if out.title == "" {
			out.title, err = copiedTitle(ctx, tx, source, in.DealID)
		}
		return err
	})
	return out, err
}

// replaceName puts to wherever title holds from as whole words, so a deal named
// "IT" leaves "Q1 AUDIT" alone.
func replaceName(title, from, to string) string {
	if strings.TrimSpace(from) == "" {
		return title
	}
	var out strings.Builder
	done := 0
	for {
		at := strings.Index(title[done:], from)
		if at < 0 {
			out.WriteString(title[done:])
			return out.String()
		}
		at += done
		end := at + len(from)
		before, _ := utf8.DecodeLastRuneInString(title[:at])
		after, _ := utf8.DecodeRuneInString(title[end:])
		out.WriteString(title[done:at])
		if wordRune(before) || wordRune(after) {
			out.WriteString(from)
		} else {
			out.WriteString(to)
		}
		done = end
	}
}

func wordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r))
}

// copiedTitle is the source's title with the source deal's name replaced by
// the new deal's, where the title names it.
func copiedTitle(ctx context.Context, tx pgx.Tx, source crmcontracts.DealRoom, deal ids.DealID) (string, error) {
	if err := auth.Require(ctx, dealObject, principal.ActionRead); err != nil {
		return "", err
	}
	var from, to string
	if err := tx.QueryRow(ctx, `SELECT coalesce((SELECT name FROM deal WHERE id = $1), ''),
		coalesce((SELECT name FROM deal WHERE id = $2), '')`,
		ids.UUID(source.DealId), deal).Scan(&from, &to); err != nil {
		return "", fmt.Errorf("read the deal names for a copied room title: %w", err)
	}
	title := replaceName(source.Title, from, to)
	if err := httperr.RequireWithin(columnTitle, title, values.TextLabelCharacters); err != nil {
		return "", err
	}
	return title, nil
}
