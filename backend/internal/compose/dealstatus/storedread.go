// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

// The one reader of the stored standing. The document was computed as the deal
// owner and cites activities and contacts the owner may open. A colleague or a
// manager reading the same deal may not. ReadAsTx admits every cited activity
// and named contact under the actual reader in ctx, and drops what that reader
// cannot open. No other code reads the raw document:
// TestOnlyTheStandingReaderOpensTheStoredDocument holds it.

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ReadAsTx returns the stored standing of each deal the actual reader may read,
// cut to what that reader may open. A deal with no stored standing is absent.
//
//   - A move whose activity, linked contact or cited evidence the reader cannot
//     open is dropped and MoveWithheld is set, as the live read does.
//   - A readiness item whose message or contact the reader cannot open is dropped.
//     A suggestion left with fewer items than it needs falls back to Waiting.
//   - A pending item whose message the reader cannot open is dropped.
//   - The open requests counted beyond the cited one are only those the reader
//     may open.
//   - When the cited source itself cannot be opened, the standing falls back to
//     Waiting with no source, no date and no move. The live read would have
//     chosen another item, which the stored document cannot rebuild.
func (w *StoredStandings) ReadAsTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID]Stored, error) {
	read, err := w.ReadWithTimesAsTx(ctx, tx, dealIDs)
	if err != nil {
		return nil, err
	}
	docs := make(map[ids.UUID]Stored, len(read))
	for id, one := range read {
		docs[id] = one.Stored
	}
	return docs, nil
}

// StoredRead is one deal's admitted standing with what a list needs beside it.
type StoredRead struct {
	Stored
	// ComputedAt is when the standing was last computed.
	ComputedAt time.Time
	// WithheldSource is the activity the standing rests on when the reader
	// may not open it. The admitted document then holds no source.
	WithheldSource *ids.UUID
	// Advice is the model's sentence written for the reader. It is kept only
	// while the deal's evidence is what it was then. The reader must also still
	// be able to open every activity the model was shown. Nil means the rule
	// sentence is shown.
	Advice *deals.StoredAdvice
}

// ReadWithTimesAsTx is ReadAsTx with the computed time and the source the
// reader could not open, for a list that names the holder of that source.
func (w *StoredStandings) ReadWithTimesAsTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID]StoredRead, error) {
	rows, err := w.store.ReadStandingsTx(ctx, tx, dealIDs)
	if err != nil {
		return nil, err
	}
	docs := make(map[ids.UUID]Stored, len(rows))
	var activityIDs, contactIDs, moveContacts []ids.UUID
	for id, row := range rows {
		doc, err := DecodeStored(row.Document)
		if err != nil {
			return nil, err
		}
		docs[id] = doc
		activityIDs = append(activityIDs, doc.Evidence...)
		if row.Advice != nil {
			activityIDs = append(activityIDs, row.Advice.Seen...)
		}
		contactIDs = append(contactIDs, doc.Contacts...)
		if doc.Move != nil {
			moveContacts = append(moveContacts, doc.Move.Contacts...)
		}
	}
	readable, err := activities.CitedActivityContent(ctx, tx, uniqueIDs(activityIDs))
	if err != nil {
		return nil, err
	}
	seen, err := readableContacts(ctx, tx, uniqueIDs(contactIDs))
	if err != nil {
		return nil, err
	}
	fileable, err := contactsStillFileable(ctx, tx, uniqueIDs(moveContacts))
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]StoredRead, len(docs))
	for id, doc := range docs {
		one := StoredRead{ComputedAt: rows[id].ComputedAt}
		if ref := doc.Source.ActivityID; ref != nil && !readable[*ref] {
			one.WithheldSource = ref
		}
		one.Stored = admitStored(doc, readable, seen, fileable)
		one.Advice = rows[id].Advice
		if one.Advice != nil && !allOpenable(one.Advice.Seen, readable) {
			one.Advice = nil
		}
		out[id] = one
	}
	return out, nil
}

func admitStored(doc Stored, activity, contact, fileable map[ids.UUID]bool) Stored {
	if doc.Source.ActivityID != nil && !activity[*doc.Source.ActivityID] {
		return withoutSource(doc)
	}
	if doc.Pending != nil && doc.Pending.Source.ActivityID != nil && !activity[*doc.Pending.Source.ActivityID] {
		doc.Pending = nil
	}
	doc.Readiness = slices.DeleteFunc(slices.Clone(doc.Readiness), func(piece storedReadiness) bool {
		return !activity[piece.ActivityID] || (piece.ContactID != nil && !contact[*piece.ContactID])
	})
	if doc.State == StateSuggested && len(doc.Readiness) < suggestionMinReadiness {
		return withoutSource(doc)
	}
	if doc.State == StateActNow {
		doc.MoreRequests = readableMoreRequests(doc, activity)
	}
	if doc.Move != nil && !moveAdmitted(*doc.Move, activity, fileable) {
		doc.Move, doc.MoveWithheld = nil, true
	}
	doc.RequestIDs = keepOpenable(doc.RequestIDs, activity)
	doc.Evidence = keepOpenable(doc.Evidence, activity)
	doc.Contacts = keepOpenable(doc.Contacts, contact)
	return doc
}

// readableMoreRequests counts the open requests the reader can open beside the cited one.
func readableMoreRequests(doc Stored, activity map[ids.UUID]bool) int {
	counted := 0
	for _, id := range doc.RequestIDs {
		if activity[id] {
			counted++
		}
	}
	if doc.Source.Kind == SourceRequest {
		counted--
	}
	return max(0, counted)
}

// withoutSource is the standing of a deal whose state rests on evidence the
// reader cannot open.
func withoutSource(doc Stored) Stored {
	return Stored{
		Version: doc.Version, State: StateWaiting, Owner: OwnerBuyer, Source: storedRef{Kind: SourceNone},
		Readiness: []storedReadiness{}, MoveWithheld: doc.Move != nil || doc.MoveWithheld,
		RequestIDs: []ids.UUID{}, Contacts: []ids.UUID{}, Evidence: []ids.UUID{},
	}
}

// moveAdmitted is the live read's test of a move.
// The activity it names must be readable.
// Every contact it names must still be fileable.
// Every activity it cites must be readable.
func moveAdmitted(move storedMove, activity, fileable map[ids.UUID]bool) bool {
	if named, ok := namedActivityOf(move); ok && !activity[named] {
		return false
	}
	for _, id := range move.Contacts {
		if !fileable[id] {
			return false
		}
	}
	for _, id := range move.EvidenceIDs {
		if !activity[id] {
			return false
		}
	}
	if move.Basis != nil && !activity[ids.UUID(move.Basis.SourceActivityId)] {
		return false
	}
	return true
}

// allOpenable says the reader may open every id in list. An empty list is not
// openable: a sentence that cites nothing could not be withheld from anyone.
func allOpenable(list []ids.UUID, openable map[ids.UUID]bool) bool {
	return len(list) > 0 && !slices.ContainsFunc(list, func(id ids.UUID) bool { return !openable[id] })
}

// keepOpenable returns a copy of list holding only the ids the reader may open.
func keepOpenable(list []ids.UUID, openable map[ids.UUID]bool) []ids.UUID {
	out := make([]ids.UUID, 0, len(list))
	for _, id := range list {
		if openable[id] {
			out = append(out, id)
		}
	}
	return out
}

func uniqueIDs(list []ids.UUID) []ids.UUID {
	slices.SortFunc(list, func(a, b ids.UUID) int { return slices.Compare(a[:], b[:]) })
	return slices.Compact(list)
}

func namedActivityOf(move storedMove) (ids.UUID, bool) {
	return NamedActivity(crmcontracts.DealStatusCardMove{Arguments: move.Arguments})
}

// readableContacts answers which of these contacts the reader may open, by the
// same row visibility every contact read applies.
func readableContacts(ctx context.Context, tx pgx.Tx, contactIDs []ids.UUID) (map[ids.UUID]bool, error) {
	if len(contactIDs) == 0 {
		return map[ids.UUID]bool{}, nil
	}
	return auth.VisibleSubset(ctx, tx, "contact", contactIDs)
}
