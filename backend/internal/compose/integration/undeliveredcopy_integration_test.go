// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// presentedCopy is what the message drawer reads for our saved copy of a mail.
func (p *preflightEnv) presentedCopy(t *testing.T, activity string) commonapi.EmailSummary {
	t.Helper()
	var read activitiesapi.EmailPresentation
	if status := p.Call(t, "GET", "/v1/activities/"+activity+"/email-presentation", nil, nil, &read); status != http.StatusOK {
		t.Fatalf("reading the saved copy = %d", status)
	}
	return read.Summary
}

// contactMoment is the rule of the contact page's lead moment, or "" for none.
func (p *preflightEnv) contactMoment(t *testing.T) commonapi.ContactMomentRule {
	t.Helper()
	var page contactsapi.Contact360
	if status := p.Call(t, "GET", "/v1/contacts/"+p.contactID+"/360", nil, nil, &page); status != http.StatusOK {
		t.Fatalf("reading the contact page = %d", status)
	}
	if page.Moment == nil {
		return ""
	}
	return page.Moment.Rule
}

// sendCopying sends the buyer an answer with cc on copy, and answers the
// saved copy's id. A copied address is the buyer's own, so consent holds.
func (p *preflightEnv) sendCopying(t *testing.T, cc []string) ids.UUID {
	t.Helper()
	var sent struct {
		ID     string `json:"id"`
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if status := p.Call(t, "POST", "/v1/activities/"+p.activityID+"/send-email", AnyMap{
		"subject": "Re: Inbound question", "body": "As discussed.", "to": []string{"buyer@preflight.test"},
		"cc": cc, "consent_purpose": "transactional",
	}, nil, &sent); status != http.StatusAccepted {
		t.Fatalf("the send → %d %s %s, want 202", status, sent.Code, sent.Detail)
	}
	return ids.MustParse(sent.ID)
}

// A mail the delivery parked never left: here the contact objected while it
// waited for the wire. Its copy says so and waits for no reply. A copy that
// was delivered waits as before.
func TestAParkedMailReadsNotDeliveredAndWaitsForNoReply(t *testing.T) {
	t.Parallel()
	p := setupPreflight(t)
	p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
	p.grantMarketingConsent(t)

	delivered := p.sendExpectingAcceptance(t, "marketing_email", "Spring pricing", "Here is what changed.")
	deliveredID, _ := p.deliveryFor(t, delivered)
	p.transmit(t, deliveredID, "")
	if saved := p.presentedCopy(t, delivered.String()); saved.Move != commonapi.EmailSummaryMoveWaitingForThem {
		t.Fatalf("a delivered mail reads %q, want it waiting for their reply", saved.Move)
	}
	if rule := p.contactMoment(t); rule != commonapi.ContactMomentRuleAwaitingReply {
		t.Fatalf("after a delivered mail the contact page leads with %q, want awaiting_reply", rule)
	}

	parked := p.sendExpectingAcceptance(t, "marketing_email", "Summer pricing", "One more change.")
	parkedID, _ := p.deliveryFor(t, parked)
	outcome, _, _ := p.dispatchOnceWith(t, parkedID, "", []comms.SendPolicy{&objectionDuringPacing{t: t, p: p}})
	if outcome != comms.OutcomeParked {
		t.Fatalf("dispatch after the objection → %q, want parked", outcome)
	}
	saved := p.presentedCopy(t, parked.String())
	if saved.Delivery == nil || saved.Delivery.State != commonapi.EmailDeliveryStateParked || saved.Delivery.Reason == nil {
		t.Fatalf("the parked copy's delivery is %+v, want parked with its reason", saved.Delivery)
	}
	if saved.Move != commonapi.EmailSummaryMoveNone {
		t.Errorf("the parked copy reads %q, want it waiting on nobody", saved.Move)
	}
	if rule := p.contactMoment(t); rule == commonapi.ContactMomentRuleAwaitingReply {
		t.Errorf("the contact page awaits a reply to a mail that never left")
	}
}

// A mail the recipient's system handed back hard never reached them, so it
// waits for no reply. A soft bounce may still arrive, and a mail still on its
// way may too, so both wait. So does a mail whose other addressee got it.
func TestOnlyAHardBounceStopsTheWait(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		transmit bool
		bounce   connector.BounceKind
		cc       []string
		want     commonapi.EmailSummaryMove
	}{
		"bounced hard, copy reached": {
			transmit: true, bounce: connector.BounceHard, cc: []string{"desk@preflight.test"},
			want: commonapi.EmailSummaryMoveWaitingForThem,
		},
		"bounced hard": {transmit: true, bounce: connector.BounceHard, want: commonapi.EmailSummaryMoveNone},
		"bounced soft": {transmit: true, bounce: connector.BounceSoft, want: commonapi.EmailSummaryMoveWaitingForThem},
		"on its way":   {want: commonapi.EmailSummaryMoveWaitingForThem},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := setupPreflight(t)
			p.connect(t, apptest.GmailReadonlyScope, apptest.GmailSendScope)
			p.stakeADeal(t)
			for _, address := range c.cc {
				if _, err := p.Owner.Exec(t.Context(), `INSERT INTO contact_email (contact_id, email, email_type, is_primary, source, captured_by)
					VALUES ($1, $2, 'work', false, 'manual', 'human:x')`, p.contactID, address); err != nil {
					t.Fatal(err)
				}
			}

			sent := p.sendCopying(t, c.cc)
			delivery, messageID := p.deliveryFor(t, sent)
			if c.transmit {
				p.transmit(t, delivery, "")
				p.reportBounce(t, messageID, c.bounce)
			}
			if move := p.presentedCopy(t, sent.String()).Move; move != c.want {
				t.Errorf("the copy reads %q, want %q", move, c.want)
			}
			awaits := p.contactMoment(t) == commonapi.ContactMomentRuleAwaitingReply
			if awaits != (c.want == commonapi.EmailSummaryMoveWaitingForThem) {
				t.Errorf("the contact page awaits a reply: %v, want %v", awaits, !awaits)
			}
		})
	}
}
