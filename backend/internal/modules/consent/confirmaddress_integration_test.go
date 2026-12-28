// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package consent

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func TestAConfirmLinkDiesWithTheAddressItWasMailedTo(t *testing.T) {
	t.Parallel()
	e := setupResolve(t)
	token := e.issueLinkRow(t, LinkRecordConfirmation, clocktest.Now(t).Add(72*time.Hour), nil).String()
	spend := func() error {
		return e.store.db.Tx(e.ctx, func(tx pgx.Tx) error {
			_, _, _, err := e.store.subjectOfConfirmTokenTx(e.ctx, tx, token)
			if err != nil {
				return err
			}
			_, err = e.store.spendConfirmTokenTx(e.ctx, tx, token)
			return err
		})
	}

	if _, err := e.store.ResolveConfirmToken(e.ctx, token, FetchByAHuman); err != nil {
		t.Fatalf("the link does not open while the address is held: %v", err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE contact_email SET archived_at = now() WHERE contact_id = $1`, e.contact); err != nil {
		t.Fatal(err)
	}

	if _, err := e.store.ResolveConfirmToken(e.ctx, token, FetchByAHuman); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("opening after the address was removed = %v, want ErrNotFound", err)
	}
	if err := spend(); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("answering after the address was removed = %v, want ErrNotFound", err)
	}
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE contact_email SET archived_at = NULL WHERE contact_id = $1`, e.contact); err != nil {
		t.Fatal(err)
	}
	if err := spend(); err != nil {
		t.Errorf("answering with the address held again = %v, want success", err)
	}
}
