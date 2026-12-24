// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactdraft

import (
	"strings"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

// NamesForGreeting parts a full name into its titles and the names a greeting
// uses. A name whose order the string does not state is the first name whole,
// because its first word may be the family name.
//
// Not draftfloor.SplitName: that splits a name whose word order is unknown.
func NamesForGreeting(full string) (titles, first, last string) {
	titles, name := partTitles(full)
	if draftfloor.SurnameAlone(titles != "", strings.Fields(name)) {
		return titles, "", name
	}
	first, last, ok := contacts.SplitStoredName(name)
	if !ok {
		return titles, name, ""
	}
	return titles, first, last
}

// recipientNames is NamesForGreeting for a contact. A stored first or last name
// wins over the split, which cannot get every display name right.
func recipientNames(contact commonapi.Contact) (titles, first, last string) {
	titles, first, last = NamesForGreeting(contact.FullName)
	if contact.FirstName != nil {
		// A stored first name that is only a title ("Dr") is no first name.
		if storedTitles, stored := partTitles(*contact.FirstName); stored != "" {
			titles, first = storedTitles, stored
		}
	}
	if contact.LastName != nil && strings.TrimSpace(*contact.LastName) != "" {
		last = strings.TrimSpace(*contact.LastName)
	}
	return titles, first, last
}

func partTitles(name string) (titles, rest string) {
	leading, words := draftfloor.SplitTitles(strings.Fields(draftfloor.NameLine(name)))
	return strings.Join(leading, " "), strings.Join(words, " ")
}
