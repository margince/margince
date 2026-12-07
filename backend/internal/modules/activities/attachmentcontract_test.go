// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The win check reads `contract` and `legal`, so paper for an agreement must
// leave every writer in one of them unless a human chose another category.
func TestCategoryOnContract(t *testing.T) {
	contract := ids.NewV7()
	cases := []struct {
		name, current string
		contractID    *ids.UUID
		want          string
	}{
		{"no contract leaves the category", "other", nil, "other"},
		{"unsorted becomes contract", "other", &contract, "contract"},
		{"an empty category becomes contract", "", &contract, "contract"},
		{"a mail attachment becomes contract", "email_attachment", &contract, "contract"},
		{"a message attachment becomes contract", "message_attachment", &contract, "contract"},
		{"legal paper stays legal", "legal", &contract, "legal"},
		{"an offer stays an offer", "offer", &contract, "offer"},
		{"a document link stays a link", "link", &contract, "link"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := categoryOnContract(c.current, c.contractID); got != c.want {
				t.Errorf("categoryOnContract(%q) = %q, want %q", c.current, got, c.want)
			}
		})
	}
}
