// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aicert

import "github.com/margince/margince/backend/internal/compose/aitasks"

// judgedOutput is what a case shows its judge. A case whose output also records
// replies the validator refused narrows it to the answer that was accepted.
func judgedOutput(prepared aitasks.PreparedCase, output string) (string, error) {
	if narrowing, ok := prepared.(interface {
		JudgedOutput(output string) (string, error)
	}); ok {
		return narrowing.JudgedOutput(output)
	}
	return output, nil
}
