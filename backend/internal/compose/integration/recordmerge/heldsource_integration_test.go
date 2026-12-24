// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package recordmerge

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/recordmerge"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A held record is never merged away, and merging an unheld one into it works.
func TestAHeldCompanyOrContactIsNotMergedAway(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := mergeAdmin(e)
	merges := map[string]struct {
		source, target ids.UUID
		merge          func(source, target ids.UUID) error
	}{
		"company": {
			e.SeedCompany(t, "Held Works GmbH", nil), e.SeedCompany(t, "Other Works GmbH", nil),
			func(s, to ids.UUID) error {
				_, err := e.Contacts.MergeCompany(admin, ids.From[ids.CompanyKind](s), ids.From[ids.CompanyKind](to), nil)
				return err
			},
		},
		"contact": {
			e.SeedContact(t, "Held Contact", nil), e.SeedContact(t, "Other Contact", nil),
			func(s, to ids.UUID) error {
				_, err := e.Contacts.MergeContact(admin, ids.From[ids.ContactKind](s), ids.From[ids.ContactKind](to), nil)
				return err
			},
		},
	}
	for table, m := range merges {
		e.WsExec(t, `UPDATE `+table+` SET legal_hold = true WHERE id = $1`, m.source)

		err := m.merge(m.source, m.target)
		var held *recordmerge.HeldSourceError
		if !errors.As(err, &held) || held.Kind != table || !errors.Is(err, apperrors.ErrConflict) {
			t.Fatalf("merging a held %s away → %v, want HeldSourceError", table, err)
		}
		if err := m.merge(m.target, m.source); err != nil {
			t.Fatalf("merging into the held %s: %v", table, err)
		}
	}
}
