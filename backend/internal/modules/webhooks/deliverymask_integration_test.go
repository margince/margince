// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webhooks

// A delivery body withholds what its owner's field masks hide on the record.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
)

type maskResolver struct{ masks []principal.FieldMask }

func (r maskResolver) EffectiveRBAC(context.Context, ids.UUID) (authz.RBAC, error) {
	return authz.RBAC{Permissions: principal.Permissions{
		RowScope:   principal.RowScopeOwn,
		Objects:    map[string]principal.ObjectGrant{"deal": {Read: true}},
		FieldMasks: r.masks,
	}}, nil
}

func (maskResolver) SeatType(context.Context, ids.UUID) (principal.SeatType, error) {
	return principal.SeatFull, nil
}

func (r maskResolver) AdmittedAuthority(ctx context.Context, human, _ ids.UUID) (authz.RBAC, principal.SeatType, error) {
	rbac, err := r.EffectiveRBAC(ctx, human)
	return rbac, principal.SeatFull, err
}

func TestADeliveryBodyHidesTheMoneyItsOwnerMayNotRead(t *testing.T) {
	t.Parallel()
	e := setupContractVis(t)
	e.seedDealAndContract(t)
	wire := crmcontracts.PublicEventEnvelope{
		Type:   "deal.stage_changed",
		Entity: crmcontracts.PublicEventEntityRef{Type: "deal", Id: openapi_types.UUID(e.deal)},
		Data:   json.RawMessage(`{"amount_minor_at_change":9007199254740993,"currency_at_change":"EUR","to_status":"open"}`),
	}
	body, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())

	open := NewDeliverer(e.store, nil, nil, maskResolver{}, nil)
	got, err := open.bodyForOwner(ctx, wire, body, e.user)
	if err != nil || string(got) != string(body) {
		t.Fatalf("an unmasked owner's body = %s, %v; want it unchanged", got, err)
	}

	masked := NewDeliverer(e.store, nil, nil, maskResolver{masks: []principal.FieldMask{
		{Object: "deal", Field: "amount_minor", Condition: principal.MaskAlways},
	}}, nil)
	got, err = masked.bodyForOwner(ctx, wire, body, e.user)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "amount_minor") || strings.Contains(string(got), "EUR") ||
		!strings.Contains(string(got), `"to_status":"open"`) {
		t.Fatalf("a masked owner's body = %s, want the money gone and the rest kept", got)
	}
}
