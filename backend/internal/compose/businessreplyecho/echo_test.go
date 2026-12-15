// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package businessreplyecho

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func TestOnlyAReplyAnotherCopyNumberedIsACopyRace(t *testing.T) {
	broken := errors.New("comms: numbering a business reply from its copy: connection reset")
	for name, tc := range map[string]struct {
		numbering error
		raced     bool
	}{
		"numbered":             {nil, false},
		"another copy took it": {apperrors.ErrConflict, true},
		"the database failed":  {broken, false},
	} {
		t.Run(name, func(t *testing.T) {
			err := copyRaced(tc.numbering)
			if got := errors.Is(err, capture.ErrBusinessReplyCopyRaced); got != tc.raced {
				t.Fatalf("copy race = %v, want %v (err %v)", got, tc.raced, err)
			}
			if !errors.Is(err, tc.numbering) {
				t.Fatalf("the numbering error %v was lost: %v", tc.numbering, err)
			}
		})
	}
}
