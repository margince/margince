// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package mailcapture checks which mailbox and participants a captured message names.
package mailcapture

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// MailboxOwnerCtx carries the granting human on the connector principal.
// The participant writer reads the mailbox owner from that principal.
func MailboxOwnerCtx(owner ids.UUID) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:gmail",
		UserID: owner, OnBehalfOf: owner,
		Permissions: principal.Permissions{
			Objects: map[string]principal.ObjectGrant{
				"activity": {Create: true, Read: true},
				"contact":  {Create: true, Read: true, Update: true},
				"company":  {Create: true, Read: true, Update: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
}

// CaptureMail lands one mail through the real sink under the mailbox owner's
// connector principal.
func CaptureMail(t *testing.T, e *integration.Env, owner ids.UUID, sourceID, direction, counterparty string) ids.UUID {
	t.Helper()
	sink := capture.NewSink(e.DB())
	ref, err := sink.Upsert(MailboxOwnerCtx(owner), connector.NormalizedRecord{
		EntityType:   "activity",
		NaturalKey:   connector.NaturalKey{SourceSystem: connector.EmailSourceSystem, SourceID: sourceID},
		Counterparty: connector.Counterparty{Email: counterparty, DisplayName: "Pat Counterparty"},
		Fields: capture.ActivityFields{
			Kind: "email", Subject: "Angebot", Body: "Anbei.", Direction: direction,
		},
		Source: "gmail:" + sourceID, CapturedBy: "connector:gmail",
	})
	if err != nil {
		t.Fatalf("capturing %s: %v", sourceID, err)
	}
	return ref.ID
}
