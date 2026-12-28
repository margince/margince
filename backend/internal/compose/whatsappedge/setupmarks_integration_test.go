// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package whatsappedge_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/lastseen"
	"github.com/margince/margince/backend/internal/platform/redistest"
)

// A number connected by Embedded Signup is offered no Callback URL guide. So
// Meta's own check of the override, on the real route during the connect,
// must leave the number verified.
func TestASignupNumberIsVerifiedByMetasCheckDuringTheConnect(t *testing.T) {
	t.Parallel()
	e := setup(t)
	withSignup(t, e)
	checkedAt := clocktest.Now(t).Truncate(time.Millisecond) // a mark keeps milliseconds
	marks := lastseen.New(redistest.Client(t))
	checks := capture.NewSetupChecks(func() capture.SetupMarks { return marks }, func() time.Time { return checkedAt }, slog.Default())
	e.handlers = e.handlers.WithSetupChecks(checks)

	conn, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, e.signupGrant(t, "code-a"),
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p2", ReaderTeam: e.team}, signupWebhook)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/channel-connections/whatsapp", nil).WithContext(e.admin)
	capture.NewChannelHandlers(e.store).WithSetupChecks(checks).ListWhatsAppConnections(rec, req)
	var list connectorsapi.WhatsAppConnectionListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Data) != 1 {
		t.Fatalf("the list answered %d %s (%v), want the one signup number", rec.Code, rec.Body, err)
	}
	got := list.Data[0]
	if got.Id != openapi_types.UUID(conn.ID) || got.WebhookVerifiedAt == nil || !got.WebhookVerifiedAt.Equal(checkedAt) {
		t.Errorf("the signup number answered webhookVerifiedAt %v, want Meta's check at %v", got.WebhookVerifiedAt, checkedAt)
	}
}
