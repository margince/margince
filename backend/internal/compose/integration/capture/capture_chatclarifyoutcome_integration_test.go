// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
)

// A due question is not sent once the company is archived. The clarification
// sweep sends messages, so it needs a live installation like any other pass.
func TestAnArchivedCompanysDueClarificationsSendNothing(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		a := c.forward("f1", "price for 20 seats?")
		c.settle(a)
		if _, err := c.e.Owner.Exec(context.Background(), `DELETE FROM installation_state WHERE key = 'installation_company'`); err != nil {
			t.Fatal(err)
		}
		// A pool of its own. Handles on one pool trust a proof of the live
		// company for a short window, and this pool has just been used.
		sweep := c.n.sweep(c.e, c.n.vault)
		sweep.Pool = integration.SchemaPool(t)
		err := sweep.Workspace(context.Background(), c.e.WS)
		if !errors.Is(err, database.ErrNotBootstrapped) {
			t.Fatalf("sweep with no live company = %v, want ErrNotBootstrapped", err)
		}
		if got, calls := c.n.provider2.messages(), c.n.provider2.callCount(); len(got) != 0 || calls != 0 {
			t.Fatalf("a question went out for an archived company: %v (%d calls)", got, calls)
		}
	})
}

func TestAHeldForwardFiledOnANewCustomerQueuesTheSameNameForReview(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		store := contacts.NewStore(compose.InstallationDB(c.e.Pool))
		if _, err := store.CreateContact(c.e.AsFullUser(), contacts.CreateContactInput{FullName: c.n.card.DisplayName, Source: "manual"}); err != nil {
			t.Fatal(err)
		}
		a := c.forward("f1", "price for 20 seats?")
		c.settle(a)
		c.sweep()
		if err := c.reply("r1", c.n.askID(1), "[contacts]", c.n.card); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
			t.Fatalf("filing the answer = %v, want it consumed", err)
		}
		if !c.filedOnCustomer(a) {
			t.Fatal("the forward is not filed on the customer the colleague named")
		}
		if n := wsCount(t, c.e, `SELECT count(*) FROM dedupe_candidate WHERE entity_type = 'contact' AND disposition = 'open'`); n != 1 {
			t.Fatalf("%d open review pairs for two contacts named %q, want 1", n, c.n.card.DisplayName)
		}
	})
}
