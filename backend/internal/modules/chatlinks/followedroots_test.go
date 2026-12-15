// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type unreadableTx struct{ pgx.Tx }

func (unreadableTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("links unreadable")
}

func TestFollowedRootsReturnsTheFaultOfTheLinksRead(t *testing.T) {
	if _, err := FollowedRootsTx(context.Background(), unreadableTx{}, ids.UUID{}, "TEAM/CHANNEL", []string{"R1"}); err == nil {
		t.Error("a failed links read was reported as no followed roots")
	}
}
