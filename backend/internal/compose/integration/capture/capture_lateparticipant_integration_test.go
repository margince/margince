// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestRecipientFilingDoesNotDependOnWhenTheContactWasCreated(t *testing.T) {
	t.Parallel()
	for _, role := range []string{"to", "cc"} {
		for _, first := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/contact-first=%t", role, first), func(t *testing.T) {
				t.Parallel()
				env := newCaptureEnv(t)
				store := contacts.NewStore(env.e.DB())
				var recipient ids.UUID
				create := func() {
					var err error
					recipient, err = store.EnsureContactByEmail(contactCreator(env.e), "Later Buyer", "later@partner.example", "manual", storekit.RefuseErased)
					if err != nil {
						t.Fatal(err)
					}
				}
				if first {
					create()
				}
				to, cc := captureOwner, "later@partner.example"
				if role == "to" {
					to, cc = captureOwner+", later@partner.example", "known@partner.example"
				}
				env.sync(t, emailCC("sender@partner.example", "Sender", to, cc, "late-party@partner.example"))
				if !first {
					create()
				}
				if err := compose.NewLinkReconcileWorkspaceWorkerForTest(env.e.Pool).ReconcileWorkspaceForTest(context.Background(), env.e.WS); err != nil {
					t.Fatal(err)
				}
				if !filedUnder(contactsFiledUnder(t, env.e, "late-party@partner.example"), recipient) {
					t.Fatal("recipient's captured mail is missing from their timeline")
				}
			})
		}
	}
}

func TestASuppressedMailIsNotFiledWhenItsCopiedContactArrivesLater(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	env.sync(t, emailCC("dse@eu.docusign.net", "DocuSign EU", captureOwner, "later@partner.example", "late-suppressed@docusign.net"))
	contact, err := contacts.NewStore(env.e.DB()).EnsureContactByEmail(contactCreator(env.e), "Later Buyer", "later@partner.example", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatal(err)
	}
	worker := compose.NewLinkReconcileWorkspaceWorkerForTest(env.e.Pool)
	for range 2 {
		if err := worker.ReconcileWorkspaceForTest(context.Background(), env.e.WS); err != nil {
			t.Fatal(err)
		}
	}
	if filedUnder(contactsFiledUnder(t, env.e, "late-suppressed@docusign.net"), contact) {
		t.Fatal("suppressed mail was filed under its copied recipient")
	}
	owed, err := contacts.NewStore(env.e.DB()).ContactsOwedACohortRepair(env.e.Admin(), 50)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(owed, ids.From[ids.ContactKind](contact)) {
		t.Fatal("refused recipient is offered again after promotion")
	}
}

func TestACopiedRecipientIsNotAnInboundConsentSender(t *testing.T) {
	t.Parallel()
	env := newCaptureEnv(t)
	env.sync(t, emailCC("sender@partner.example", "Sender", captureOwner, "later@partner.example", "copied-consent@partner.example"))
	contact, err := contacts.NewStore(env.e.DB()).EnsureContactByEmail(contactCreator(env.e), "Later Buyer", "later@partner.example", "manual", storekit.RefuseErased)
	if err != nil {
		t.Fatal(err)
	}
	if err := compose.NewLinkReconcileWorkspaceWorkerForTest(env.e.Pool).ReconcileWorkspaceForTest(context.Background(), env.e.WS); err != nil {
		t.Fatal(err)
	}
	if !filedUnder(contactsFiledUnder(t, env.e, "copied-consent@partner.example"), contact) {
		t.Fatal("missing recipient link, so the consent test proves nothing")
	}
	ctx := principal.WithActor(contactCreator(env.e), principal.Principal{Type: principal.PrincipalHuman, ID: "human:" + env.e.Rep1.String(), UserID: env.e.Rep1, SeatType: principal.SeatFull, Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"activity": {Read: true}, "contact": {Read: true}}, RowScope: principal.RowScopeAll}})
	err = database.WithTx(ctx, env.e.Pool, func(tx pgx.Tx) error {
		if err := consent.SeedPurposesTx(ctx, tx, nil); err != nil {
			return err
		}
		purposes, err := consent.PurposesForGuard(ctx, tx)
		if err != nil {
			return err
		}
		checked := false
		for _, purpose := range purposes {
			if purpose.Class != consent.ClassBusinessCorrespondence {
				continue
			}
			checked = true
			verdict, err := consent.GuardVerdictForContact(ctx, tx, contact.String(), purpose, captureNow.Add(-7*24*time.Hour), captureNow, consent.MarketingContext{})
			if err != nil {
				return err
			}
			if verdict.Qualifying != nil {
				t.Errorf("copied recipient gained a qualifying event: %+v", verdict.Qualifying)
			}
		}
		if !checked {
			t.Fatal("fixture has no business-correspondence purpose")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
