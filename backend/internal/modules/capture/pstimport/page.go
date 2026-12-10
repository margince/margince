// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstimport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// PageSize is how many messages one page reads, which is also the resume
// granularity of a run.
const PageSize = 100

// Mailbox is whose mail the file is: the connected mailbox that started the
// import. The file's own owner name never attributes anything.
type Mailbox struct {
	Provider string
	Owner    string
	// After is the oldest mail an import may keep: the installation's own reach
	// limit for history. Zero keeps everything.
	After time.Time
}

var errPageFull = errors.New("pstimport: page full")

// Seeker is the capability that makes resuming cost one page: it starts a
// folder at its skip-th message without reading the ones before it. A reader
// without it still works, and a resumed page then reads past the skipped
// messages. It also stops after limit messages without decoding the next, so
// a page that is full never trips over the message after it.
type Seeker interface {
	WalkFrom(ctx context.Context, folderID uint64, skip, limit int, fn func(Message) error) error
}

// Page reads one page of the plan from the token and sends each message
// through the Sink. The token is a place in the plan: a folder and how many of
// its messages are read.
func Page(ctx context.Context, r Reader, plan []Folder, mb Mailbox, token string, sink connector.Sink) (connector.BackfillPageResult, error) {
	at, err := ParseToken(token)
	if err != nil {
		return connector.BackfillPageResult{}, err
	}
	var res connector.BackfillPageResult
	for ; at.Folder < len(plan) && res.Scanned < PageSize; at = (Token{Folder: at.Folder + 1}) {
		read, done, err := pageFolder(ctx, r, plan[at.Folder], at, mb, sink, &res)
		at.Message += read
		if err != nil {
			return res, err
		}
		if !done {
			break
		}
	}
	if at.Folder < len(plan) {
		res.NextToken = at.String()
	}
	return res, nil
}

// pageFolder reads the folder from at.Message until it ends or the page is
// full. read counts the messages this call passed; done says the folder ended.
func pageFolder(ctx context.Context, r Reader, f Folder, at Token, mb Mailbox, sink connector.Sink, res *connector.BackfillPageResult) (read int, done bool, err error) {
	seen := 0
	skipIDs := connector.BackfillSkipFrom(ctx)
	progress := connector.BackfillProgressFrom(ctx)
	visit := func(m Message) error {
		seen++
		if seen <= at.Message {
			return nil
		}
		if res.Scanned >= PageSize {
			return errPageFull
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		id := Token{Folder: at.Folder, Message: seen}.String()
		res.Scanned++
		read++
		if m.Damaged != nil {
			res.Failed++
			progress.Observed(ctx, res.Scanned, res.Captured, res.Skipped+res.Failed)
			return nil //nolint:nilerr // a damaged message is counted as failed so the rest can still be read
		}
		captured, err := capture(ctx, m, mb, sink)
		switch {
		case err != nil && slices.Contains(skipIDs, id):
			res.Failed++
		case err != nil:
			return &connector.MessageFaultError{ID: id, Err: err}
		case captured:
			res.Captured++
		default:
			res.Skipped++
		}
		progress.Observed(ctx, res.Scanned, res.Captured, res.Skipped+res.Failed)
		return nil
	}
	seeker, seeking := r.(Seeker)
	if seeking {
		seen = at.Message
		err = seeker.WalkFrom(ctx, f.ID, at.Message, PageSize-res.Scanned, visit)
	} else {
		err = r.Walk(ctx, []uint64{f.ID}, visit)
	}
	// A seeking reader stops at the limit without an error. The folder may
	// hold more, and the next page finds out without decoding it here.
	if errors.Is(err, errPageFull) || (seeking && err == nil && res.Scanned >= PageSize) {
		return read, false, nil
	}
	return read, err == nil, err
}

// capture is the provider connectors' own discipline for one message. A
// message that cannot be read or is dropped by design is a skip. Only a failed
// write is an error.
func capture(ctx context.Context, m Message, mb Mailbox, sink connector.Sink) (bool, error) {
	msg, err := mailmap.Parse(m.MIME, mb.Owner)
	if err != nil {
		return false, nil //nolint:nilerr // one unreadable message is a skip, as in every connector
	}
	if _, drop := msg.SkipReason(); drop {
		return false, nil
	}
	// Without a received time the message cannot be shown to be inside the
	// reach limit, so it is not trusted to be. A stored Date header is the
	// sender's claim, not the file's record of arrival.
	if !mb.After.IsZero() && (m.ReceivedAt.IsZero() || m.ReceivedAt.Before(mb.After)) {
		return false, nil
	}
	rec := msg.AttestSentByOwner(m.FolderSpecial == Sent).ToRecord(mb.Provider, m.MIME)
	// The file has no provider folder ids, so a rule naming a folder matches its path.
	rec.Containers = []string{connector.Container(mb.Provider, m.FolderPath)}
	rec.ProviderReceivedAt = m.ReceivedAt
	if _, err := sink.Upsert(ctx, rec); err != nil {
		if errors.Is(err, connector.ErrSkip) {
			return false, nil
		}
		return false, fmt.Errorf("storing a message of %s: %w", m.FolderPath, err)
	}
	return true, nil
}
