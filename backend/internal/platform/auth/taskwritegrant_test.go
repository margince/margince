// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"context"
	"testing"
)

func TestContentEditAdmitsTaskWorkOnlyForContentEdits(t *testing.T) {
	content := ContentEdit(context.Background(), false, nil)
	cases := []struct {
		name      string
		edit      context.Context
		wantAdmit bool
	}{
		{"a content edit is admitted", content, true},
		{"setting the owner is not", ContentEdit(context.Background(), true, nil), false},
		{"setting the owner on a reused content context is not", ContentEdit(content, true, nil), false},
		{"clearing the owner on a reused content context is not", ContentEdit(content, false, []string{"owner_id"}), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := taskWorkAdmitted(tc.edit); got != tc.wantAdmit {
				t.Fatalf("taskWorkAdmitted = %v, want %v", got, tc.wantAdmit)
			}
		})
	}
}
