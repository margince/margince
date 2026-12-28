// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The create preview asks the same company-line question the filing asks. The
// new contact does not exist yet, so it stands in as one more holder of its numbers.

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/freemail"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// withNewHolder adds the contact being created to the holders of a number, one
// entry per address, under the id that stands in for it.
func withNewHolder(holders []phoneHolder, id ids.UUID, emails []string) []phoneHolder {
	out := append([]phoneHolder(nil), holders...)
	for _, email := range emails {
		out = append(out, phoneHolder{id: id, email: email})
	}
	return out
}

// heldBy reports whether the contact is among the holders.
func heldBy(holders []phoneHolder, id ids.UUID) bool {
	for _, h := range holders {
		if h.id == id {
			return true
		}
	}
	return false
}

// previewLineStands reports whether the matched contact still pairs with the new one.
// It must hold the number. The number must be no company line once the new contact joins.
func previewLineStands(holders []phoneHolder, newID ids.UUID, emails []string, matched ids.UUID, consumerMail *freemail.Matcher) bool {
	return heldBy(holders, matched) && !isCompanyLine(withNewHolder(holders, newID, emails), newID, matched, consumerMail)
}

// previewPhonePairStands asks previewLineStands of every number the create carries.
func previewPhonePairStands(ctx context.Context, tx pgx.Tx, in CreateContactInput, matched ids.UUID, consumerMail *freemail.Matcher) (bool, error) {
	numbers, err := phoneLaneKeys(in.Phones)
	if err != nil {
		return false, err
	}
	emails := make([]string, 0, len(in.Emails))
	for _, e := range in.Emails {
		emails = append(emails, e.Email)
	}
	newID := ids.New[ids.ContactKind]().UUID
	for _, number := range numbers {
		holders, err := phoneHolders(ctx, tx, number)
		if err != nil {
			return false, err
		}
		if phoneNamesAgree(in.FullName, holderName(holders, matched)) && previewLineStands(holders, newID, emails, matched, consumerMail) {
			return true, nil
		}
	}
	return false, nil
}
