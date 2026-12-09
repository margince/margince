// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package owedwork

import "github.com/margince/margince/backend/internal/shared/kernel/ids"

// Whose says which open promises on one record fall to the reader. A record's
// card headlines only the reader's own work, so a colleague's late task is
// never shown as if the reader owed it.
type Whose struct {
	// Reader is the user the card is for; an agent reads as the user it acts
	// for. Zero for a caller that is no user, which keeps every promise.
	Reader ids.UUID
	// RecordOwner holds every promise nobody took on. Zero when the record has
	// no owner; such a promise then falls to every reader, so none goes unsaid.
	RecordOwner ids.UUID
}

// Colleagues is the open work on a record that falls to colleagues of the
// reader.
type Colleagues struct {
	Holders int
	// Work is each open promise that falls to a colleague, in the order given.
	Work []Item
	// Only is the one colleague when Holders is 1, and zero otherwise.
	Only ids.UUID
}

// OwedBy is who a promise falls to: its holder, else the record's owner.
func (w Whose) OwedBy(item Item) ids.UUID {
	if item.Holder != (ids.UUID{}) {
		return item.Holder
	}
	return w.RecordOwner
}

// Split keeps the reader's own promises, in order, and counts the rest by the
// colleague they fall to.
func (w Whose) Split(items []Item) ([]Item, Colleagues) {
	if w.Reader == (ids.UUID{}) {
		return items, Colleagues{}
	}
	var mine []Item
	var theirs Colleagues
	holders := map[ids.UUID]bool{}
	for _, item := range items {
		owner := w.OwedBy(item)
		if owner == (ids.UUID{}) || owner == w.Reader {
			mine = append(mine, item)
			continue
		}
		theirs.Work = append(theirs.Work, item)
		holders[owner] = true
	}
	for holder := range holders {
		theirs.Holders++
		theirs.Only = holder
	}
	if theirs.Holders != 1 {
		theirs.Only = ids.UUID{}
	}
	return mine, theirs
}
