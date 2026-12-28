// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"testing"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const colleagueAddress = "colleague@customer.example"

func TestAReviewOnTheThreadLeavesAnsweredContactTasksToClose(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name              string
		otherThread, edit bool
		toColleague       bool
	}{
		{name: "control: mail on another thread", otherThread: true, toColleague: true},
		{name: "mail on the thread to the colleague", toColleague: true},
		{name: "mail on the thread after the review was edited", edit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			o := seedOfferReview(t)
			e := o.e
			contact, address := o.buyer, proposalAddress
			if tc.toColleague {
				contact, address = e.SeedContact(t, "Colleague", &e.Rep1), colleagueAddress
				e.WsExec(t, `INSERT INTO contact_email(contact_id,email,email_type,is_primary,source,captured_by)
 VALUES (@contact,@address,'work',true,'manual','human:x')`, pgx.NamedArgs{"contact": contact, "address": address})
			}
			if tc.edit {
				if _, err := e.Activities.UpdateActivity(e.Admin(), ids.From[ids.ActivityKind](ids.UUID(o.review.Id)), activities.UpdateActivityInput{
					IfVersion: o.review.Version, Subject: new("Call after the board meeting"),
				}); err != nil {
					t.Fatal(err)
				}
			}
			manual, _, err := e.Activities.LogActivity(o.seller, activities.LogActivityInput{
				Kind: "task", TaskType: new(commonapi.TaskTypeReachOut), Subject: new("Write to them"), Source: "manual",
				AssigneeID: new(ids.From[ids.UserKind](e.Rep1)), Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
			})
			if err != nil {
				t.Fatal(err)
			}
			e.WsExec(t, `UPDATE activity SET created_at=created_at-interval '2 days' WHERE id=@task`, pgx.NamedArgs{"task": manual.Id})
			thread := o.thread
			if tc.otherThread {
				thread = ids.NewV7().String() + "@example.test"
			}
			sent, _, err := e.Activities.LogActivity(o.seller, activities.LogActivityInput{
				Kind: "email", Direction: new("outbound"), Subject: new("Re: Proposal"), Source: "manual", SourceSystem: new("email"),
				SourceID: new(ids.NewV7().String() + "@example.test"), ThreadKey: thread, EmailFrom: "seller@team.example",
				EmailTo: []string{address}, CounterpartyOutboundAttested: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			system := principal.SystemActing(o.seller, "system:completion-test")
			if err := e.DB().Tx(system, func(tx pgx.Tx) error {
				_, err := e.Activities.CompleteContactTasksAnsweredByTx(system, tx, ids.From[ids.ActivityKind](ids.UUID(sent.Id)))
				return err
			}); err != nil {
				t.Fatal(err)
			}
			if n := e.WsCount(t, `SELECT count(*) FROM activity WHERE id=@task AND is_done`, pgx.NamedArgs{"task": manual.Id}); (n == 1) == tc.edit {
				t.Errorf("manual task done count %d with edited review %t", n, tc.edit)
			}
			if o.reviewDone(t) {
				t.Error("the deal review closed on a mail it does not accept")
			}
		})
	}
}
