// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/migration"
	"github.com/margince/margince/backend/internal/platform/database/dbtest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestBindReturnsTheErrorOfAWriteThatCannotOpen(t *testing.T) {
	w := &csvWriters{pool: dbtest.ClosedPool(t), links: newTestLinkResolver(t), object: migration.ObjectCompany}
	err := w.bind(context.Background(), migration.Row{ExternalID: "CO-1"}, ids.NewV7())
	if err == nil {
		t.Fatal("bind on a closed pool = nil, want the transaction's refusal returned")
	}
}

func TestARefIsFreeToTheCompanyItAlreadyStandsForAndToAnUndoneRun(t *testing.T) {
	mine, other := ids.NewV7(), ids.NewV7()
	w := &csvWriters{bindings: map[string]migration.Binding{
		"same":   {NativeID: mine, RunStatus: migration.StatusComplete, Origin: migration.OriginCreated},
		"taken":  {NativeID: other, RunStatus: migration.StatusComplete, Origin: migration.OriginBound},
		"undone": {NativeID: other, RunStatus: migration.StatusUndone, Origin: migration.OriginBound},
	}}
	ctx := context.Background()
	if got := w.refTakenBy(ctx, "same", mine); got.Code != "" {
		t.Errorf("a ref bound to the named company again = %v, want free", got)
	}
	if got := w.refTakenBy(ctx, "undone", mine); got.Code != "" {
		t.Errorf("a ref of an undone run = %v, want free", got)
	}
	if got := w.refTakenBy(ctx, "unseen", mine); got.Code != "" {
		t.Errorf("an unmapped ref = %v, want free", got)
	}
	if got := w.refTakenBy(ctx, "", mine); got.Code != "" {
		t.Errorf("a row without a ref = %v, want free", got)
	}
	if got := w.refTakenBy(ctx, "taken", mine); got.Code == "" {
		t.Error("a ref mapped to another company is free, want a reason")
	}
}

func TestAnUndoneRunsBoundRefDoesNotResolve(t *testing.T) {
	w := &csvWriters{
		object: migration.ObjectCompany, nativeIDs: map[string]ids.UUID{},
		bindings: map[string]migration.Binding{
			"c1": {NativeID: ids.NewV7(), RunStatus: migration.StatusUndone, Origin: migration.OriginBound},
		},
	}
	if _, found, err := w.lookup(context.Background(), migration.ObjectCompany, "c1"); err != nil || found {
		t.Fatalf("lookup = found %v, err %v; want the key free", found, err)
	}
}

// A run asked about a type it carries no file for answers a conflict, wherever
// it picks that type's writer or source.
func TestAnImportRefusesATypeItCarriesNoFileFor(t *testing.T) {
	ctx := context.Background()
	for name, pick := range map[string]func() error{
		"archived read": func() error { _, err := (&csvWriters{}).isArchived(ctx, "note", ids.NewV7()); return err },
		"writer":        func() error { _, err := (&bundleWriters{}).part(migration.ObjectDeal); return err },
		"source":        func() error { _, err := partSourceOf(nil, migration.ObjectDeal); return err },
	} {
		if err := pick(); !errors.Is(err, apperrors.ErrConflict) {
			t.Errorf("%s: %v, want ErrConflict", name, err)
		}
	}
}
