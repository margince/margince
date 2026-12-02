// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package httperr

import (
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// boundFaultText caps one caller-facing value from a module-declared fault.
func boundFaultText(s string) string {
	return textcut.BytesMarked(s, MaxFaultText, "…")
}
