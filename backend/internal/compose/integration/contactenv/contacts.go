// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package contactenv binds contact and activity stores for workspace tests.
package contactenv

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/activityfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Env adds contact and activity writes without installing the deal merge graph.
type Env struct {
	testworkspace.Fixture
	Contacts   *contacts.Store
	Activities *activities.Store
}

// Setup binds both sides of captured mail to one test database.
func Setup(t *testing.T) *Env {
	t.Helper()
	ws := testworkspace.Setup(t)
	db := ws.DB()
	return &Env{
		Fixture: *ws,
		Contacts: contacts.NewStore(db).WithConsumerMail(capture.MatcherTx).
			WithSenderStamp(activities.StampProvenSendersTx).
			WithParticipantRosterReader(activities.EnsureParticipantRosterVisibleTx),
		Activities: activityfixture.Store(db),
	}
}

// ConnectorOwnerCtx acts as the connector on behalf of the seat that owns the calendar.
func (e *Env) ConnectorOwnerCtx(owner ids.UUID, connectorName string) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:" + connectorName,
		UserID: owner, OnBehalfOf: owner,
		Permissions: principal.Permissions{
			Objects: map[string]principal.ObjectGrant{
				"activity": {Create: true, Read: true, Update: true},
				"contact":  {Create: true, Read: true, Update: true},
				"company":  {Create: true, Read: true, Update: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
}
