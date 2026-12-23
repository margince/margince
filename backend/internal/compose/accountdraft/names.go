// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package accountdraft

import (
	"strings"

	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
)

// splitName parts a full name for a greeting, because the 360 contact carries
// nothing else. One word after a title is the surname ("Dr. Weiss"); one word
// alone is the first name.
func splitName(full string) (titles, first, last string) {
	leading, words := draftfloor.SplitTitles(strings.Fields(full))
	titles = strings.Join(leading, " ")
	switch {
	case len(words) == 0:
		return titles, "", ""
	case len(words) == 1 && titles != "":
		return titles, "", words[0]
	default:
		return titles, words[0], strings.Join(words[1:], " ")
	}
}
