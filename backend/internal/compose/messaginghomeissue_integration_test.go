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
	want := crmcontracts.HomeSystemMessaging{Provider: crmcontracts.HomeSystemMessagingProviderWhatsapp, Concern: crmcontracts.HomeSystemMessagingConcernTokenRefused}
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
