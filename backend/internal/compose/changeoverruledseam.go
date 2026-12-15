// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
)

// init binds the deals module's answer behind Activity.change_overruled.
// Every timeline read then flags a note whose change no longer holds.
func init() {
	activities.UseOverruledNotes(deals.NotesOfChangesNoLongerStanding)
}
