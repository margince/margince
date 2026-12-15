// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"maps"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// A WhatsApp number whose token Meta refused is a System finding. It is a Home
// System issue for a reader of job health too.
func TestARefusedWhatsAppNumberIsAHomeSystemIssueForAJobHealthReader(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	adminPerms := integration.AdminPerms
	adminPerms.Objects = maps.Clone(adminPerms.Objects)
	adminPerms.Objects["channel_connection"] = principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true}
	admin := principal.WithCorrelationID(e.As(e.AdminUser, nil, adminPerms), ids.NewV7())
	number, _, err := capture.NewChannelStore(e.DB(), keyvault.NewMemory(), telegram.NewAPI(nil, ""), quietTestLogger()).
		ConnectWhatsApp(admin, capture.ConnectWhatsAppRequest{
			WABAID: "waba-home", PhoneNumberID: "7300", DisplayPhone: "+49 30 7300",
			AccessToken: "EAAG-token-home", AppSecret: "secret-home", ReaderTeam: e.Team1,
		})
	if err != nil {
		t.Fatalf("connecting the number: %v", err)
	}
	if err := database.WithTx(admin, e.Pool, func(tx pgx.Tx) error {
		return capture.RecordChatResultTx(admin, tx, number.ID, connector.ErrAuthRejected)
	}); err != nil {
		t.Fatalf("recording the refused token: %v", err)
	}

	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects["job_health"] = principal.ObjectGrant{Read: true}
	seen := homeSystemFor(e.As(e.Rep2, []ids.UUID{e.Team1}, perms), t, e)
	issue, ok := systemIssueIDs(seen)[number.ID.String()]
	if !ok {
		t.Fatalf("the refused number is not a Home System issue: %+v", seen.System.Issues)
	}
	if issue.Kind != crmcontracts.HomeSystemIssueKindMessaging || issue.Fix.Screen != crmcontracts.HomeSystemFixScreenMessagingAccounts ||
		issue.Fix.RecordId == nil || ids.UUID(*issue.Fix.RecordId) != number.ID ||
		issue.Title == nil || *issue.Title != "+49 30 7300" {
		t.Errorf("issue %+v, want a messaging issue titled with the number and fixed on its row", issue)
	}
	want := crmcontracts.HomeSystemMessaging{Provider: "whatsapp", Concern: crmcontracts.HomeSystemMessagingConcernTokenRefused}
	if issue.Messaging == nil || *issue.Messaging != want {
		t.Errorf("messaging %+v, want %+v", issue.Messaging, want)
	}
	if seen.Counts.SystemIssues != len(seen.System.Issues) {
		t.Errorf("count %d, list %d: they must agree", seen.Counts.SystemIssues, len(seen.System.Issues))
	}

	plain := homeSystemFor(e.As(e.Rep2, []ids.UUID{e.Team1}, integration.AccountRepPerms), t, e)
	if _, ok := systemIssueIDs(plain)[number.ID.String()]; ok {
		t.Error("a reader without job health sees the messaging account")
	}
}

// A number that files through its owner's own seat is named as its account on
// the owner's Home. It shows with or without job health, and only once.
func TestTheOwnerOfARefusedNumbersSeatSeesItAsTheNumberNotAsMailCapture(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	number, seat := ownerSeatedRefusedNumber(t, e)
	entitled := integration.AccountRepPerms
	entitled.Objects = maps.Clone(entitled.Objects)
	entitled.Objects["job_health"] = principal.ObjectGrant{Read: true}
	want := crmcontracts.HomeSystemMessaging{Provider: "whatsapp", Concern: crmcontracts.HomeSystemMessagingConcernTokenRefused}

	for name, perms := range map[string]principal.Permissions{"owner": integration.AccountRepPerms, "owner with job health": entitled} {
		seen := homeSystemFor(e.As(e.Rep1, []ids.UUID{e.Team1}, perms), t, e)
		var naming []crmcontracts.HomeSystemIssue
		for _, issue := range seen.System.Issues {
			if issue.Id == seat.String() || issue.Id == number.String() {
				naming = append(naming, issue)
			}
		}
		if len(naming) != 1 {
			t.Fatalf("%s: %d issues name the number, want one: %+v", name, len(naming), seen.System.Issues)
		}
		issue := naming[0]
		if issue.Kind != crmcontracts.HomeSystemIssueKindMessaging || issue.Fix.Screen != crmcontracts.HomeSystemFixScreenMessagingAccounts ||
			issue.Fix.RecordId == nil || ids.UUID(*issue.Fix.RecordId) != number || issue.Title == nil || *issue.Title != "+49 30 7301" {
			t.Errorf("%s: issue %+v, want the number by name, fixed on its row", name, issue)
		}
		if issue.Messaging == nil || *issue.Messaging != want {
			t.Errorf("%s: messaging %+v, want %+v", name, issue.Messaging, want)
		}
	}

	colleague := homeSystemFor(e.As(e.Rep2, []ids.UUID{e.Team1}, entitled), t, e)
	issue, ok := systemIssueIDs(colleague)[number.String()]
	if !ok || issue.Messaging == nil || *issue.Messaging != want || issue.Fix.RecordId == nil || ids.UUID(*issue.Fix.RecordId) != number {
		t.Errorf("the colleague sees %+v, want the same number and cause as its owner", colleague.System.Issues)
	}
}

// ownerSeatedRefusedNumber connects a number that files through Rep1's own
// seat, and has Meta refuse its token.
func ownerSeatedRefusedNumber(t *testing.T, e *integration.Env) (number, seat ids.UUID) {
	t.Helper()
	adminPerms := integration.AdminPerms
	adminPerms.Objects = maps.Clone(adminPerms.Objects)
	adminPerms.Objects["channel_connection"] = principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true}
	admin := principal.WithCorrelationID(e.As(e.AdminUser, nil, adminPerms), ids.NewV7())
	connected, _, err := capture.NewChannelStore(e.DB(), keyvault.NewMemory(), telegram.NewAPI(nil, ""), quietTestLogger()).
		ConnectWhatsApp(admin, capture.ConnectWhatsAppRequest{
			WABAID: "waba-own", PhoneNumberID: "7301", DisplayPhone: "+49 30 7301",
			AccessToken: "EAAG-token-own", AppSecret: "secret-own", ReaderTeam: e.Team1,
		})
	if err != nil {
		t.Fatalf("connecting the number: %v", err)
	}
	if err := database.WithTx(admin, e.Pool, func(tx pgx.Tx) error {
		seat, err = capture.EnsureChatSeatTx(admin, tx, capture.ChatSeat{Provider: "whatsapp", Account: "7301", Owner: e.Rep1, By: e.AdminUser})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(admin, `UPDATE channel_connection SET seat_id = $2 WHERE id = $1`, connected.ID, seat); err != nil {
			return err
		}
		return capture.RecordChatResultTx(admin, tx, connected.ID, connector.ErrAuthRejected)
	}); err != nil {
		t.Fatalf("seating the number on its owner and refusing its token: %v", err)
	}
	return connected.ID, seat
}
