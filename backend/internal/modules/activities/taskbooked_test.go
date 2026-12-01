// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A meeting whose links cannot be read must fail the run. Read as no links, it
// would close no task and say nothing about why.
func TestAMeetingWhoseLinksCannotBeReadFailsTheRule(t *testing.T) {
	links, err := meetingRecordLinks(context.Background(), nil, ids.From[ids.ActivityKind](ids.NewV7()))
	if err == nil || errors.Is(err, apperrors.ErrNotFound) {
		t.Fatalf("links = %v, err = %v; want the read's own error", links, err)
	}
}
