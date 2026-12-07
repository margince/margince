// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package zaloedge_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/zaloedge"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/zalo/zalotest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	appID     = "1111222233334444"
	timestamp = "1764070000123"
)

type env struct {
	owner *pgx.Conn
	db    *database.DB
	pool  *pgxpool.Pool
	ws    ids.UUID
	vault keyvault.Vault
	// hook runs once before the next secret is sealed, as a writer racing a
	// rotation would land.
	hook  *hookVault
	store *capture.ChannelStore
	// zalo answers the credential check of every connect.
	zalo     *zalotest.Zalo
	handlers capture.ZaloEventHandlers
	admin    context.Context
	rep      context.Context
	team     ids.UUID
	anon     context.Context
}

func human(ctx context.Context, ws, user ids.UUID, grant principal.ObjectGrant) context.Context {
	ctx = principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RoleKeys: []string{"role"}, RowScope: principal.RowScopeAll,
			Objects: map[string]principal.ObjectGrant{"channel_connection": grant},
		},
	})
	return principal.WithCorrelationID(ctx, ids.NewV7())
}

func setup(t *testing.T) *env {
	t.Helper()
	ownerDSN, appDSN := os.Getenv("MARGINCE_TEST_DSN"), os.Getenv("MARGINCE_TEST_APP_DSN")
	if ownerDSN == "" || appDSN == "" {
		t.Fatal("MARGINCE_TEST_DSN / MARGINCE_TEST_APP_DSN not set — run `make db-up` (integration tests fail loudly, they never skip)")
	}
	ctx := context.Background()
	owner, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := owner.Close(context.Background()); err != nil {
			t.Errorf("closing owner connection: %v", err)
		}
	})
	if err := testdb.EnsureSchema(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if err := testdb.Reset(ctx, owner); err != nil {
		t.Fatal(err)
	}
	e := &env{owner: owner, ws: ids.NewV7(), hook: &hookVault{Vault: keyvault.NewMemory()}, team: ids.NewV7()}
	e.vault = e.hook
	adminID, repID := ids.NewV7(), ids.NewV7()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO installation_state (key, value) VALUES ('installation_company', jsonb_build_object('id', $1::uuid)) ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, []any{e.ws}},
		{`INSERT INTO app_user (id, email, display_name) VALUES ($1, 'admin@zalo.test', 'Admin')`, []any{adminID}},
		{`INSERT INTO app_user (id, email, display_name) VALUES ($1, 'rep@zalo.test', 'Rep')`, []any{repID}},
		{`INSERT INTO team (id, name) VALUES ($1, 'Front desk')`, []any{e.team}},
		{`INSERT INTO team_membership (team_id, user_id) VALUES ($1, $2)`, []any{e.team, adminID}},
	} {
		if _, err := owner.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	if e.pool, err = testdb.Pool(ctx, appDSN); err != nil {
		t.Fatal(err)
	}
	testdb.AssertPoolsQuiesced(t)
	e.db = database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))
	fake, client := zalotest.New(t)
	// A connect seals a pair that is already due, so the renewal tests find work.
	fake.ExpiresIn = 3600
	e.zalo = fake
	e.store = capture.NewChannelStore(e.db, e.vault, telegram.NewAPI(nil, ""), nil).WithZaloClient(client)
	inserter, err := jobs.NewInserter(e.pool, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	e.handlers = capture.NewZaloEventHandlers(&zaloedge.Receiver{
		Endpoints: capture.NewZaloEdge(e.db, func() keyvault.Vault { return e.vault }, slog.Default()),
		DB:        e.db,
		Inserter:  inserter,
		Job: func(ws, connection, raw ids.UUID) river.JobArgs {
			return compose.ZaloOAIngestArgs{ConnectionID: connection, RawCaptureID: raw}
		},
		MaxAttempts: 3,
		Log:         slog.Default(),
	})
	e.admin = human(ctx, e.ws, adminID, principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true})
	e.rep = human(ctx, e.ws, repID, principal.ObjectGrant{Read: true})
	e.anon = ctx
	return e
}

type account struct {
	oaID, secret string
	conn         capture.ZaloOAConnection
}

// grant makes access and refresh the pair the OA admin pastes for oaID.
func (e *env) grant(oaID, appSecret, access, refresh string) {
	e.zalo.Grant(zalotest.Grant{OAID: oaID, AppID: appID, AppSecret: appSecret}, access, refresh)
}

func (e *env) connect(t *testing.T, oaID, secret string) account {
	t.Helper()
	e.grant(oaID, "app-secret-"+oaID, "access-"+oaID, "refresh-"+oaID)
	conn, err := e.store.ConnectZaloOA(e.admin, capture.ConnectZaloOARequest{
		OAID: oaID, AppID: appID, DisplayName: "OA " + oaID, AppSecret: "app-secret-" + oaID, OASecretKey: secret,
		AccessToken: "access-" + oaID, RefreshToken: "refresh-" + oaID, ReaderTeam: e.team,
	})
	if err != nil {
		t.Fatalf("ConnectZaloOA(%s): %v", oaID, err)
	}
	return account{oaID: oaID, secret: secret, conn: conn}
}

func (e *env) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.owner.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) rawRows(t *testing.T) int {
	return e.count(t, `SELECT count(*) FROM raw_capture WHERE source_system = 'zalo_oa'`)
}

func (e *env) ingestJobs(t *testing.T) int {
	return e.count(t, `SELECT count(*) FROM river_job WHERE kind = 'zalo_oa_ingest'`)
}

func sign(secret string, body []byte) string { return signFor(appID, secret, body) }

func signFor(app, secret string, body []byte) string {
	sum := sha256.Sum256([]byte(app + string(body) + timestamp + secret))
	return "mac=" + hex.EncodeToString(sum[:])
}

func inbound(oaID, user, msgID, text string) []byte {
	return []byte(fmt.Sprintf(`{"app_id":%q,"event_name":"user_send_text","timestamp":%q,"sender":{"id":%q},"recipient":{"id":%q},"message":{"msg_id":%q,"text":%q}}`,
		appID, timestamp, user, oaID, msgID, text))
}

func (e *env) post(body []byte, signature string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/channel-events/zalo-oa", strings.NewReader(string(body))).WithContext(e.anon)
	if signature != "" {
		req.Header.Set("X-ZEvent-Signature", signature)
	}
	rec := httptest.NewRecorder()
	e.handlers.ReceiveZaloOAWebhook(rec, req)
	return rec
}

// hookVault is the memory vault with one hook run before the next Put and one
// before the next Delete.
type hookVault struct {
	keyvault.Vault
	beforePut, beforeDelete func()
}

func (h *hookVault) Delete(ctx context.Context, ws ids.WorkspaceID, ref keyvault.Ref) error {
	if hook := h.beforeDelete; hook != nil {
		h.beforeDelete = nil
		hook()
	}
	return h.Vault.Delete(ctx, ws, ref)
}

func (h *hookVault) Put(ctx context.Context, ws ids.WorkspaceID, secret []byte) (keyvault.Ref, error) {
	if hook := h.beforePut; hook != nil {
		h.beforePut = nil
		hook()
	}
	return h.Vault.Put(ctx, ws, secret)
}

func (h *hookVault) Count() int {
	counted, ok := h.Vault.(interface{ Count() int })
	if !ok {
		return 0
	}
	return counted.Count()
}
