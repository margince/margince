// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package webhooks

// A receiver's address and body template can carry the receiver's credential, so
// the subscription reads hand them only to a caller who could change the
// subscription. Everyone else lists subscriptions by origin.

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestSubscriptionReadsWithholdTheReceiversCredentialFromWhoCannotManageIt(t *testing.T) {
	t.Parallel()
	e := setupContractVis(t)
	const target = "https://hooks.example.com/services/stands-in-for-a-token?key=stands-in-for-a-key"
	id := ids.NewV7()
	if _, err := e.owner.Exec(context.Background(), `
		INSERT INTO webhook_subscription (id, owner_id, target_url, event_types, signing_secret_ref, body_template)
		VALUES ($1, $2, $3, ARRAY['deal.created'], 'sealed', '{"token":"stands-in-for-a-token"}')`,
		id, e.user, target); err != nil {
		t.Fatalf("seeding the subscription: %v", err)
	}
	reader := e.asHolding(map[string]principal.ObjectGrant{rbacObject: {Read: true}})
	manager := principal.WithActor(principal.WithCorrelationID(context.Background(), ids.NewV7()), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.user.String(), UserID: e.user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"admin"}, RowScope: principal.RowScopeAll,
			Objects: map[string]principal.ObjectGrant{rbacObject: {Read: true, Update: true}},
		},
	})

	for name, read := range map[string]func(context.Context) (Subscription, error){
		"get": func(ctx context.Context) (Subscription, error) { return e.store.GetSubscription(ctx, id) },
		"list": func(ctx context.Context) (Subscription, error) {
			all, err := e.store.ListSubscriptions(ctx, storekit.LiveOnly)
			if err != nil || len(all) != 1 {
				t.Fatalf("list: %v, %d rows, want one", err, len(all))
			}
			return all[0], nil
		},
	} {
		seen, err := read(reader)
		if err != nil {
			t.Fatalf("%s as reader: %v", name, err)
		}
		if seen.TargetURL != "https://hooks.example.com" || seen.BodyTemplate != nil {
			t.Errorf("%s as reader: target %q template %v, want the origin and no template", name, seen.TargetURL, seen.BodyTemplate)
		}
		full, err := read(manager)
		if err != nil {
			t.Fatalf("%s as manager: %v", name, err)
		}
		if full.TargetURL != target || full.BodyTemplate == nil {
			t.Errorf("%s as manager: target %q template %v, want both whole", name, full.TargetURL, full.BodyTemplate)
		}
	}
}
