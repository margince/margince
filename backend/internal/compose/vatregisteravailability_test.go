// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestMeSaysTheVatRegisterIsConsultedOnlyWhereTheCheckIsWired(t *testing.T) {
	unwired := &Server{}
	if unwired.VatRegisterAvailable() {
		t.Error("/me says vat_register on a server that wired no VAT check")
	}

	wired := &Server{contactsStore: contacts.NewStore(nil), contactsHandlers: contacts.NewHandlers(nil), queues: &storeQueues{}}
	WithVatChecking(insertOnlyRunnerForTest(t))(wired, nil)
	if !wired.VatRegisterAvailable() {
		t.Error("/me says no vat_register on a server whose VAT check is wired")
	}
}

// The approval effects build their store in newServer, before WithVatChecking
// binds the enqueue. The store still queues through the binding made later.
func TestAStoreBuiltBeforeTheVatBindingQueuesThroughIt(t *testing.T) {
	queues := &storeQueues{}
	enqueue := queues.vatCheckEnqueue()

	var queued []bool
	queues.bindVatCheck(func(_ context.Context, _ pgx.Tx, _ ids.CompanyID, requested bool) error {
		queued = append(queued, requested)
		return nil
	})
	for _, requested := range []bool{false, true} {
		if err := enqueue(context.Background(), nil, ids.CompanyID{}, requested); err != nil {
			t.Fatalf("enqueue(requested=%t) = %v, want nil", requested, err)
		}
	}
	if len(queued) != 2 || queued[0] || !queued[1] {
		t.Fatalf("queued %v, want a write's check and then a requested one", queued)
	}
}

// Unbound, a write queues nothing and a requested check is refused, as a store
// with no enqueue refuses it.
func TestAnUnboundVatEnqueueRefusesOnlyARequestedCheck(t *testing.T) {
	enqueue := (&storeQueues{}).vatCheckEnqueue()
	if err := enqueue(context.Background(), nil, ids.CompanyID{}, false); err != nil {
		t.Errorf("a write's check = %v, want nil", err)
	}
	if err := enqueue(context.Background(), nil, ids.CompanyID{}, true); !errors.Is(err, contacts.ErrNoVatRegisterConfigured) {
		t.Errorf("a requested check = %v, want ErrNoVatRegisterConfigured", err)
	}
	var none *storeQueues
	if none.vatCheckEnqueue() != nil {
		t.Error("a composition with no queues answers an enqueue, want nil")
	}
}
