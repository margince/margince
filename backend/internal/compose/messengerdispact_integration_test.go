// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/messengeraccounts"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/chatlinks"
	"github.com/margince/margince/backend/internal/modules/chatlinks/messaging"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestDispactPersonalConsentVerifiesIdentityAndCannotFollowAnotherInstallation(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	ctx := integration.OnSeat(e.Admin(), principal.SeatFull)
	calls := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/auth/me" || r.Header.Get("Authorization") != "Bearer pat_synthetic" {
			t.Error("consent used another identity or API")
		}
		if _, err := w.Write([]byte(`{"id":"REP","workspace_id":"TEAM","display_name":"Rita","is_active":true,"email":"rita@example.test"}`)); err != nil {
			t.Error(err)
		}
	}))
	defer provider.Close()
	installation := capture.LiveBot{ConnectionID: ids.NewV7(), TeamID: "TEAM", Address: provider.URL}
	binding := func(context.Context) (capture.LiveBot, error) { return installation, nil } //nolint:unparam // The resolver keeps the production error-returning callback signature.
	vault := keyvault.NewMemory()
	store := chatlinks.NewStore(e.DB(), nil, nil, nil).WithMessenger(func() keyvault.Vault { return vault }, messengeraccounts.Clients(true, func(ctx context.Context, _ string) (capture.LiveBot, error) { return binding(ctx) })).WithMemberAuthority(messengeraccounts.MemberAuthority(identity.RbacObjects{}))
	handlers := messengerOAuthHandlers{store: store, http: provider.Client(), dispact: binding}
	server := Server{messengerOAuthHandlers: handlers}
	request := httptest.NewRequest(http.MethodPost, "/v1/messenger/dispact/credential", strings.NewReader(`{"personal_token":"pat_synthetic"}`)).WithContext(ctx)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	server.ConnectDispactParticipant(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("connect: %d %s", response.Code, response.Body.String())
	}
	grant, _, err := store.OpenMember(ctx, "dispact")
	if err != nil || grant.Member != "REP" || grant.Workspace != "TEAM" {
		t.Fatalf("verified grant: %+v %v", grant, err)
	}
	if e.WsScalar(t, `SELECT count(*)::text FROM audit_log WHERE after::text LIKE '%pat_synthetic%'`) != "0" {
		t.Fatal("personal token entered the audit log")
	}
	beforeCalls := calls
	installation.ConnectionID = ids.NewV7()
	if _, _, err := store.OpenMember(ctx, "dispact"); !errors.Is(err, messaging.ErrUnauthorized) {
		t.Fatalf("old personal grant followed another installation: %v", err)
	}
	if calls != beforeCalls {
		t.Fatal("retired installation sent a personal credential to a new connection")
	}
}

func TestOutcomeHTTPRequiresTheLinkedChannelAndPersonalConsent(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	company := e.SeedCompany(t, "Pilot", &e.AdminUser)
	s := Server{vault: keyvault.NewMemory()}
	WithChannelSurface()(&s, e.Pool)
	WithChatLinks(nil, true, nil)(&s, e.Pool)
	ctx := integration.OnSeat(e.Admin(), principal.SeatFull)
	check := func(wantStatus int, wantCode string) {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"conversation_id":"PRIVATE","message_ids":["M1"]}`)).WithContext(ctx)
		response := httptest.NewRecorder()
		s.DraftMessengerOutcome(response, request, commonapi.MessengerProvider("slack"), connectorsapi.ChannelLinkRecordType("company"), commonapi.Id(company))
		if response.Code != wantStatus || !strings.Contains(response.Body.String(), wantCode) {
			t.Fatalf("outcome: got %d %s, want %d %s", response.Code, response.Body.String(), wantStatus, wantCode)
		}
	}
	check(http.StatusNotFound, "channel_link_not_found")
	connection := ids.NewV7()
	e.WsExec(t, `INSERT INTO channel_connection (id, provider, channel_id, channel_label, credential_ref, status, connected_by)
		VALUES (@id, 'slack', 'TEAM', 'Sales team', 'fixture', 'connected', @admin)`,
		pgx.StrictNamedArgs{"id": connection, "admin": e.AdminUser})
	e.WsExec(t, `INSERT INTO chat_link (id, connection_id, provider, channel_slug, channel_name, company_id, linked_by)
		VALUES (@id, @connection, 'slack', 'PRIVATE', 'Pilot', @company, @admin)`,
		pgx.StrictNamedArgs{"id": ids.NewV7(), "connection": connection, "company": company, "admin": e.AdminUser})
	check(http.StatusConflict, "messenger_consent_required")
}
