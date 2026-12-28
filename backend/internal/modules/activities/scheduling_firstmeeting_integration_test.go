// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func TestBookingKeepsTheMeetingWithoutCreatingPreparationWork(t *testing.T) {
	t.Parallel()
	for _, guest := range []bool{true, false} {
		f := newInvitationFixture(t)
		var meeting ids.UUID
		if guest {
			meeting = ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)
		} else {
			row, err := f.store.CreateInvitation(f.ctx, f.request)
			if err != nil {
				t.Fatal(err)
			}
			meeting = ids.UUID(row.Id)
		}
		var booked, task bool
		if err := f.env.owner.QueryRow(f.ctx, `SELECT EXISTS(SELECT 1 FROM activity WHERE id=$1 AND kind='meeting'),
 EXISTS(SELECT 1 FROM activity WHERE source_system=$2 OR (source_activity_id=$1 AND kind='task'))`, meeting, provenance.FirstMeetingPrepSource).Scan(&booked, &task); err != nil {
			t.Fatal(err)
		}
		if !booked || task {
			t.Errorf("guest=%t: booked=%t, preparation task=%t", guest, booked, task)
		}
	}
}
