// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// actingHumanOf pulls the user id out of a captured_by stamp, or answers empty
// when there is no human in it. A colleague's import and mailbox sync carry one
// uuid in two stamps, and that pair may bind.
// A stamp with no uuid names nobody, and nobody never equals nobody.
func actingHumanOf(capturedBy string) string {
	candidate, ok := trailingIDOf(capturedBy)
	if !ok {
		return ""
	}
	if _, err := ids.Parse(candidate); err != nil {
		return ""
	}
	return candidate
}

// actingHumanSQL is actingHumanOf over a captured_by column: the seat's id as
// text, or NULL when the stamp names nobody. The two read one set of shapes.
func actingHumanSQL(stamp string) string {
	return `(regexp_match(` + stamp + `, '^(?:human:|connector:.*:)` + stampSpace + `*([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})` + stampSpace + `*$'))[1]`
}

// stampSpace is the set strings.TrimSpace trims, as a database regex class.
// The database's own \s follows its locale and may match ASCII space alone.
var stampSpace = func() string {
	class := []string{"["}
	for _, span := range unicode.White_Space.R16 {
		for r := span.Lo; r <= span.Hi; r += span.Stride {
			class = append(class, fmt.Sprintf(`\u%04x`, r))
		}
	}
	for _, span := range unicode.White_Space.R32 {
		for r := span.Lo; r <= span.Hi; r += span.Stride {
			class = append(class, fmt.Sprintf(`\U%08x`, r))
		}
	}
	return strings.Join(append(class, "]"), "")
}()

// trailingIDOf pulls the id off the end of 'human:<uuid>' or
// 'connector:<provider>:<uuid>'. The provider is not part of the seat, so one
// colleague's Gmail and IMAP stamps name one seat.
func trailingIDOf(capturedBy string) (string, bool) {
	if rest, ok := strings.CutPrefix(capturedBy, "human:"); ok {
		return strings.TrimSpace(rest), true
	}
	rest, ok := strings.CutPrefix(capturedBy, "connector:")
	if !ok {
		return "", false
	}
	_, after, ok := strings.CutLast(rest, ":")
	if !ok {
		return "", false
	}
	return strings.TrimSpace(after), true
}
