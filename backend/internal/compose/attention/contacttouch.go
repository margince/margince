// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The contact pass: every row that names a human says who, and how the silence
// runs both ways — when they last wrote to us, when we last wrote to them.
//
// A rep answering a row asks whose row it is before how long it has waited,
// and which side wrote last is the whole question: a contact we mailed a
// fortnight ago with no reply and one who wrote this morning have the same
// last-touch date and opposite meanings. The contact's own page answers it;
// before this pass a queue row did not, so a reader opened the record to
// learn what the row should have said.
//
// One read for every contact the page names, after the page is cut, like the
// owner pass beside it: a follow-up read per row is the N+1 this feed exists
// to avoid, and a read over the whole day would price rows the page never
// shows.

import (
	"context"
	"fmt"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// TouchMoments is one contact's or account's two directions. Nil means it
// never happened.
type TouchMoments struct {
	LastInbound  *time.Time
	LastOutbound *time.Time
	// The precisions of the rows behind the two moments, nil when no row is.
	LastInboundPrecision, LastOutboundPrecision *commonapi.OccurredPrecision
}

// wire is the moments as a queue row carries them, for a contact or an account.
func (m TouchMoments) wire() *briefapi.WorklistContactTouch {
	return &briefapi.WorklistContactTouch{
		LastInboundAt: m.LastInbound, LastOutboundAt: m.LastOutbound,
		LastInboundPrecision: m.LastInboundPrecision, LastOutboundPrecision: m.LastOutboundPrecision,
	}
}

// contactOf names the human behind a lane item: the attendee a meeting's brief
// is read on, else the subject when the subject is a contact. The label
// travels with the subject's, already resolved under the reader's grants, so
// the pass below never asks twice for one name.
func contactOf(item briefapi.AttentionItem) *briefapi.WorklistContactFacts {
	if item.WithContact != nil {
		return &briefapi.WorklistContactFacts{Id: *item.WithContact}
	}
	if item.Subject != nil && item.Subject.Type == subjectContact {
		return &briefapi.WorklistContactFacts{Id: item.Subject.Id, Label: item.Subject.Label}
	}
	return nil
}

// waitingContact names the sender of a waiting message, whatever record the
// thread is filed under: the subject may be the deal, the reply goes to a
// contact. Nil for a stranger's message, which names nobody.
func waitingContact(waiting WaitingCustomer) *briefapi.WorklistContactFacts {
	if waiting.ContactID.IsZero() {
		return nil
	}
	return &briefapi.WorklistContactFacts{Id: openapi_types.UUID(waiting.ContactID)}
}

func applyContactTouches(rows []briefapi.WorklistItem, moments map[ids.UUID]TouchMoments) {
	for i := range rows {
		contact := rows[i].Contact
		if contact == nil {
			continue
		}
		touch, known := moments[ids.UUID(contact.Id)]
		if !known {
			continue
		}
		contact.Touch = touch.wire()
	}
}

// labelContacts names, in one read, the contacts the projection carried as an
// id alone. Those are a thread's sender or a meeting's attendees. It asks the
// same resolver that named every subject.
func (s *Service) labelContacts(ctx context.Context, rows []briefapi.WorklistItem) error {
	if s.names == nil {
		return nil
	}
	unnamed := unnamedContacts(rows)
	if len(unnamed) == 0 {
		return nil
	}
	labels, err := s.names.Labels(ctx, subjectContact, unnamed)
	if err != nil {
		return fmt.Errorf("attention: naming the contacts on the queue: %w", err)
	}
	applyLabels(rows, labels)
	return nil
}

func applyLabels(rows []briefapi.WorklistItem, labels map[ids.UUID]string) {
	for i := range rows {
		for _, contact := range namedContactFacts(&rows[i]) {
			if label, known := labels[ids.UUID(contact.Id)]; known && contact.Label == nil {
				contact.Label = &label
			}
		}
	}
}

// namedContactFacts lists the contacts a row names: its contact, and each
// recipient of a meeting follow-up.
func namedContactFacts(row *briefapi.WorklistItem) []*briefapi.WorklistContactFacts {
	var out []*briefapi.WorklistContactFacts
	if row.Contact != nil {
		out = append(out, row.Contact)
	}
	if row.Recipients != nil {
		for i := range *row.Recipients {
			out = append(out, &(*row.Recipients)[i])
		}
	}
	return out
}

// contactsOn gathers the contacts a page names, once each, in the order they
// were met — so a reader that bounds its answer drops the same contacts for
// the same page rather than a different set each read.
func contactsOn(rows []briefapi.WorklistItem) []ids.UUID {
	var named []ids.UUID
	seen := map[ids.UUID]bool{}
	for _, row := range rows {
		if row.Contact == nil {
			continue
		}
		id := ids.UUID(row.Contact.Id)
		if seen[id] {
			continue
		}
		seen[id] = true
		named = append(named, id)
	}
	return named
}

func unnamedContacts(rows []briefapi.WorklistItem) []ids.UUID {
	unnamed := make([]ids.UUID, 0, len(rows))
	seen := make(map[ids.UUID]bool, len(rows))
	for i := range rows {
		for _, contact := range namedContactFacts(&rows[i]) {
			if contact.Label != nil || seen[ids.UUID(contact.Id)] {
				continue
			}
			seen[ids.UUID(contact.Id)] = true
			unnamed = append(unnamed, ids.UUID(contact.Id))
		}
	}
	return unnamed
}
