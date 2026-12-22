// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/mailmap"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type promiseSource struct {
	name string
	to   []string
	cc   []string
	// logged writes the source by hand, linked to these contacts, for a mail
	// capture would skip because everyone on it is ours.
	linked []ids.UUID
	logged bool
}

var promiseAsOf = time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)

func capturedSource(t *testing.T, e *integration.Env, src promiseSource) ids.UUID {
	t.Helper()
	if src.logged {
		at, direction, quote := promiseAsOf.AddDate(0, 0, -2), "outbound", "I will send the pricing."
		links := make([]activities.ActivityLinkInput, 0, len(src.linked))
		for _, contact := range src.linked {
			links = append(links, activities.ActivityLinkInput{EntityType: "contact", EntityID: contact})
		}
		row, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
			Kind: "email", Body: &quote, Direction: &direction, OccurredAt: &at, Source: "manual", ThreadKey: src.name, Links: links,
		})
		if err != nil {
			t.Fatalf("%s: logging the mail: %v", src.name, err)
		}
		return ids.UUID(row.Id)
	}
	seat := seatAddress(t, e, e.Rep1)
	lines := []string{
		"From: Rep <" + seat + ">",
		"Subject: " + src.name,
		"Date: Fri, 16 Oct 2026 10:00:00 +0000",
		"Message-ID: <" + strings.ReplaceAll(src.name, " ", "-") + "@promise.example>",
		"Content-Type: text/plain; charset=utf-8",
	}
	if len(src.to) > 0 {
		lines = append(lines, "To: "+strings.Join(src.to, ", "))
	}
	if len(src.cc) > 0 {
		lines = append(lines, "Cc: "+strings.Join(src.cc, ", "))
	}
	raw := []byte(strings.Join(lines, "\r\n") + "\r\n\r\nI will send the pricing.\r\n")
	message, err := mailmap.Parse(raw, seat)
	if err != nil {
		t.Fatal(err)
	}
	record := message.ToRecord("gmail", raw)
	record.ProviderReceivedAt = promiseAsOf.Add(-time.Hour)
	source, err := newCaptureSink(e.Pool, CaptureConfig{}).Upsert(threadConnectorCtx(e, e.Rep1), record)
	if err != nil {
		t.Fatalf("%s: capturing the source: %v", src.name, err)
	}
	return source.ID
}

func stageCommitmentOn(t *testing.T, e *integration.Env, src promiseSource) ids.UUID {
	t.Helper()
	source := capturedSource(t, e, src)
	quote := "I will send the pricing."
	c := Commitment{
		Meaning: openCommitmentMeaning("", quote), AsOf: promiseAsOf, ReadMessages: []ids.UUID{source}, Extractor: signalScanActor,
		SourceActivityID: source, Summary: "Send the pricing " + src.name, Quote: quote, Seat: &e.Rep1, Confidence: 0.95,
		NeedsConfirmation: true, Evidence: approvals.Evidence{Snippet: quote, SourceType: "activity", SourceID: source}, Locator: commitmentLocator(source, claimKindOurs, e.Rep1.String(), quote), Body: quote,
	}
	ctx := withTranscriptReader(context.Background(), "human:"+e.Rep1.String(), ids.NewV7())
	dispatcher := NewCommitmentDispatcher(e.Pool, approvals.NewService(e.DB()))
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		outcome, _, err := dispatcher.DispatchTx(ctx, tx, c, ids.NewV7())
		if err == nil && outcome != CommitmentProposed {
			t.Fatalf("%s: outcome %q, want a proposal", src.name, outcome)
		}
		return err
	})
	if err != nil {
		t.Fatalf("%s: staging the proposal: %v", src.name, err)
	}
	return source
}

func blockedCustomerWork(t *testing.T, e *integration.Env, summary string) bool {
	t.Helper()
	reader := e.As(e.Rep1, nil, integration.AdminPerms)
	svc := newAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return promiseAsOf })
	page, err := svc.Worklist(reader, "mine", "", ids.Nil, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range page.Queue {
		if item.Source != crmcontracts.WorklistItemSourceApproval || item.Title == nil || *item.Title != summary {
			continue
		}
		for _, why := range item.Because {
			if why.Kind == crmcontracts.WorklistReasonKindBlocksCustomerWork {
				return true
			}
		}
		return false
	}
	t.Fatalf("no decision titled %q on the Worklist", summary)
	return false
}

func TestAPromiseRanksAsCustomerWorkOnlyWhenItsSourceNamesSomeoneOutside(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	if _, err := capture.NewOwnDomainStore(e.DB()).Add(e.Admin(), "colleagues.example"); err != nil {
		t.Fatal(err)
	}
	contactWith := func(name, email string) ids.UUID {
		made, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{
			FullName: name, Source: "manual", Emails: []contacts.ContactEmailInput{{Email: email, EmailType: "work", IsPrimary: true}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids.UUID(made.Id)
	}
	sam := contactWith("Sam Colleague", "sam@colleagues.example")
	contactWith("Pat Buyer", "pat@customer.example")
	contactWith("Lee Copied", "lee@customer.example")
	cases := []struct {
		src  promiseSource
		want bool
	}{
		{promiseSource{name: "colleague contact", logged: true, linked: []ids.UUID{sam}}, false},
		{promiseSource{name: "customer contact", to: []string{"pat@customer.example"}}, true},
		{promiseSource{name: "role mailbox", to: []string{"sales@vendor.example"}}, true},
		{promiseSource{name: "copied contact", to: []string{"sam@colleagues.example"}, cc: []string{"lee@customer.example"}}, false},
		{promiseSource{name: "no recipients", logged: true}, false},
	}
	for _, tc := range cases {
		stageCommitmentOn(t, e, tc.src)
	}
	for _, tc := range cases {
		if got := blockedCustomerWork(t, e, "Send the pricing "+tc.src.name); got != tc.want {
			t.Errorf("%s: ranks as customer work = %v, want %v", tc.src.name, got, tc.want)
		}
	}
}
