// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

import (
	"context"
	"testing"
	"time"

	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// choicesReadBeforeARevoke answers a pick as the reader saw it before the
// colleague's rights changed: the contact, editable.
type choicesReadBeforeARevoke struct{}

func (choicesReadBeforeARevoke) Namesakes(context.Context, ids.UUID, connector.ChannelIdentity, string, int) ([]ids.UUID, error) {
	return nil, nil
}

func (choicesReadBeforeARevoke) Chosen(_ context.Context, _, contact ids.UUID) (ids.UUID, bool, error) {
	return contact, true, nil
}

// readPicksBeforeARevoke swaps in the stale reader once the question is out.
func (c *clarifyCase) readPicksBeforeARevoke() {
	c.t.Helper()
	sink, ok := c.sink.(*capturemod.Sink)
	if !ok {
		c.t.Fatalf("the clarify case's sink is %T, want the capture sink", c.sink)
	}
	c.sink = sink.WithContactChoices(choicesReadBeforeARevoke{})
}

func TestTheFilingReadsTheColleaguesRightToChangeTheContactItself(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.e.GrantRole(t, c.e.Rep1, "read_only")
		others := c.namesake("COO", c.e.Rep3, "workspace", time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		c.readPicksBeforeARevoke()
		c.used("r2", choose, "1", nil)
		if !c.linkedTo(a, others) || !c.customerContact().IsZero() {
			t.Fatal("the account was saved on a contact the colleague may not change, because the pick was read before")
		}
	}, "whatsapp")
}

func TestTheFilingNeverLandsOnAContactHiddenFromTheColleagueSinceThePick(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		c.asColleagueWhoMayReadContacts()
		known := c.namesake("COO", c.e.Rep1, "workspace", time.Hour)
		a := c.asked("f1")
		choose := c.namedBy("r1")
		c.readPicksBeforeARevoke()
		wsExec(t, c.e, `UPDATE contact SET owner_id = $2, visibility = 'owner' WHERE id = $1`, known, c.e.Rep3)
		c.used("r2", choose, "1", nil)
		if c.linkedTo(a, known) {
			t.Fatal("the set was filed on a contact hidden from the colleague since the pick was read")
		}
		if fresh := c.customerContact(); fresh.IsZero() || !c.linkedTo(a, fresh) {
			t.Fatal("with no namesake left the set was not filed on a contact of its own")
		}
	}, "whatsapp")
}
