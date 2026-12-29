// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

// Credential checks name the company on the transaction they already hold. A
// pool of one connection shows it: a second request to the pool never returns.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// onOneConnection is e's service over a pool of one connection, on a handle
// that proves the company again every time it is asked.
func (e *revocationEnv) onOneConnection(t *testing.T) (*Service, context.Context) {
	t.Helper()
	cfg := e.pool.Config().Copy()
	cfg.MaxConns, cfg.MinConns, cfg.MinIdleConns = 1, 0, 0
	pool, err := testdb.OwnPoolFromConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("opening a pool of one: %v", err)
	}
	t.Cleanup(pool.Close)
	ctx, cancel := context.WithTimeout(e.wsCtx(e.member), 10*time.Second)
	t.Cleanup(cancel)
	return NewServiceFor(database.ForInstallation(pool).Rechecking(0)).WithConfig(unlockedConfig(t, pool)), ctx
}

func TestAnAgentTokenIsCheckedOnOneConnection(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "one-connection-agent")
	issued, err := e.svc.IssuePassport(e.wsCtx(e.member), e.member, IssuePassportInput{Label: new(testPassportLabel), Scopes: []string{"read"}})
	if err != nil {
		t.Fatalf("minting a passport: %v", err)
	}
	svc, ctx := e.onOneConnection(t)

	if _, err := svc.AuthenticateAgent(ctx, passportTokenPrefix+"names-no-passport"); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("an unknown token answered %v, want ErrNotFound", err)
	}
	agent, err := svc.AuthenticateAgent(ctx, issued.Token)
	if err != nil {
		t.Fatalf("a live passport was refused: %v", err)
	}
	if agent.WorkspaceID != e.ws || agent.PassportID != issued.ID {
		t.Errorf("resolved company %s passport %s, want %s and %s", agent.WorkspaceID, agent.PassportID, e.ws, issued.ID)
	}
}

func TestAConnectionIsRenewedOnOneConnection(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "one-connection-renewal")
	held := e.connectOAuth(t)
	svc, ctx := e.onOneConnection(t)

	issued, _, err := svc.rotateRefreshToken(ctx, refreshRequest{Token: held.refresh, ClientID: held.clientID})
	if err != nil {
		t.Fatalf("renewing on one connection: %v", err)
	}
	if issued.Token == "" {
		t.Error("the renewal carried no passport")
	}
}

func TestAnUnknownAuthorizationCodeIsRefusedOnOneConnection(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "one-connection-code")
	svc, ctx := e.onOneConnection(t)
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil).WithContext(ctx)

	err := svc.db.Tx(ctx, func(tx pgx.Tx) error {
		_, err := (Handlers{svc: svc}).consumeAuthCode(r, tx, "client", "names-no-code", "verifier")
		return err
	})
	if !errors.Is(err, errCodeSpent) {
		t.Errorf("an unknown code answered %v, want errCodeSpent", err)
	}
}
