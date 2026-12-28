// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// rankAll orders a day for a test that is not asking about ownership. The
// comparator never looks at the owner, so the zero reader stands in.
func rankAll(rows []ranked) []briefapi.WorklistItem {
	sortByRank(rows)
	return renderInOrder(rows, ids.UUID{})
}
