// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Zalo Official Account connections, on the steps in chataccount.go. The row is
// `connected` from the start, and a reader team's seat takes the OA's messages.
// account_id is the OA id, channel_id the Zalo app id and channel_label the
// display name. The token pair is sealed behind credential_ref and replaced on
// every renewal. The app secret and the OA secret key are sealed behind
// events_credential_ref.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/pendingforward"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// zaloRow selects the Zalo connections, each of which names its OA. The provider
// is bound as $1 where this is used.
const zaloRow = chatAccountRow

var zaloColumns = `id, account_id, channel_id, channel_label, status, created_at, seat_id,
	(SELECT s.reader_team_id FROM capture_connection s WHERE s.id = channel_connection.seat_id),
	(SELECT s.mail_posture FROM capture_connection s WHERE s.id = channel_connection.seat_id)` + chatHealthColumns + chatEchoColumn + zaloHealthColumns

// zaloHealthColumns reads ZaloHealth after chatEchoColumn.
var zaloHealthColumns = `, token_expires_at, token_renewed_at, token_renewal_refusal, ` + colleagueBatchCounts(zalo.Provider)

// colleagueBatchCounts reads the connection's batches of held colleague
// forwards as [held, expired] in one pass. A batch is held while it was asked
// about, or the asker can still ask. The asker can ask while attempts are
// left (DueClarifyBatchesTx) and the reply window is open (pastReplyWindow). A claimed question whose
// delivery is unknown counts as asked, as the answer's match does.
func colleagueBatchCounts(provider string) string {
	askable := `b.asked OR (b.attempts < ` + strconv.Itoa(clarifyMaxAttempts) + ` AND NOT ` + pastReplyWindowSQL(provider, "b.last_wrote") + `)`
	return `(SELECT ARRAY[count(*) FILTER (WHERE ` + askable + `), count(*) FILTER (WHERE NOT (` + askable + `))]
 FROM (SELECT bool_or(r.ask_sent_at IS NOT NULL OR r.ask_claimed_at IS NOT NULL) AS asked, max(r.ask_attempts) AS attempts, max(a.occurred_at) AS last_wrote
 FROM raw_capture r JOIN activity a ON a.raw_capture_id = r.id
 WHERE r.held_by IS NOT NULL AND r.held_connection = channel_connection.id AND r.ask_batch_id IS NOT NULL AND ` + auth.ActivityAvailableClause("a") + ` AND ` + pendingforward.Predicate("a") + `
 GROUP BY r.ask_batch_id) b)`
}

// ZaloOAConnection is one connected Official Account as an admin reads it.
type ZaloOAConnection struct {
	ID          ids.UUID
	OAID        string
	AppID       string
	DisplayName string
	// OAName is the name Zalo answered for the OA when a connect checked its
	// tokens. Margince keeps no copy, so no column fills it and a read leaves
	// it empty.
	OAName      string `db:"-"`
	Status      string
	ConnectedAt time.Time
	// SeatID is the seat the OA's messages file through. ReaderTeam reads them,
	// and Visibility is the seat's posture, held or shared.
	SeatID     *ids.UUID
	ReaderTeam *ids.UUID
	Visibility *string
	ChatHealth
	ChatEcho
	ZaloHealth
}

// ZaloHealth is what only a Zalo OA reports. It holds the renewal of its token
// pair, and its colleague batches that wait or can no longer be asked about.
type ZaloHealth struct {
	TokenExpiresAt *time.Time
	TokenRenewedAt *time.Time
	// TokenRenewalRefusal is why the last renewal failed, nil after one kept a pair.
	TokenRenewalRefusal *string
	// ColleagueBatches is [held, expired], as colleagueBatchCounts reads them.
	ColleagueBatches []int
}

// HeldColleagueBatches counts the batches that wait for the colleague.
func (h ZaloHealth) HeldColleagueBatches() int { return h.batch(0) }

// ExpiredColleagueBatches counts the batches no longer asked about.
func (h ZaloHealth) ExpiredColleagueBatches() int { return h.batch(1) }

func (h ZaloHealth) batch(i int) int {
	if i < len(h.ColleagueBatches) {
		return h.ColleagueBatches[i]
	}
	return 0
}

// ConnectZaloOARequest is what the admin pastes from the Zalo developer console.
type ConnectZaloOARequest struct {
	OAID, AppID, DisplayName  string
	AppSecret, OASecretKey    string
	AccessToken, RefreshToken string
	// ReaderTeam reads the OA's messages. The OA's seat starts held.
	ReaderTeam ids.UUID
}

// zaloTokens is the value sealed behind credential_ref. ExpiresAt is when the
// access token stops working; the renewal reads it to decide whether to refresh.
type zaloTokens struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// zaloSecrets is the value sealed behind events_credential_ref.
type zaloSecrets struct {
	AppSecret   string `json:"app_secret"`
	OASecretKey string `json:"oa_secret_key"`
}

func scanZaloConnection(r pgx.Row) (ZaloOAConnection, error) {
	var c ZaloOAConnection
	targets := append([]any{&c.ID, &c.OAID, &c.AppID, &c.DisplayName, &c.Status, &c.ConnectedAt, &c.SeatID, &c.ReaderTeam, &c.Visibility}, c.scanTargets()...)
	targets = append(targets, &c.LastEchoAt, &c.TokenExpiresAt, &c.TokenRenewedAt, &c.TokenRenewalRefusal, &c.ColleagueBatches)
	err := r.Scan(targets...)
	return c, err
}

func readZaloOA(ctx context.Context, tx pgx.Tx, id ids.UUID) (ZaloOAConnection, error) {
	c, err := scanZaloConnection(tx.QueryRow(ctx, `SELECT `+zaloColumns+` FROM channel_connection WHERE id = $1`, id))
	if err != nil {
		return c, err
	}
	return c, hideUnseenFailedMedia(ctx, tx, &c.ChatHealth)
}

func zaloAuditImage(c ZaloOAConnection) map[string]any {
	return map[string]any{
		detailProvider: zalo.Provider,
		"oa_id":        c.OAID,
		"app_id":       c.AppID,
		"display_name": c.DisplayName,
		columnStatus:   c.Status,
		"seat_id":      c.SeatID,
	}
}

// ConnectZaloOA checks the pasted grant with Zalo, then seals the OA's secrets
// and writes its live row, its seat and its audit row. Zalo spends the pasted
// refresh token in the check. So every refusal Margince can decide comes
// before it, and the renewed pair is what is sealed.
func (s *ChannelStore) ConnectZaloOA(ctx context.Context, req ConnectZaloOARequest) (ZaloOAConnection, error) {
	account := chatAccount{
		Provider: zalo.Provider, Account: req.OAID, Channel: req.AppID, Label: req.DisplayName,
		ReaderTeam: req.ReaderTeam, Noun: "Official Account",
		Required: map[string]string{
			"the Official Account id": req.OAID, "the app id": req.AppID, "the display name": req.DisplayName,
			filledAppSecret: req.AppSecret, filledOASecretKey: req.OASecretKey,
			filledAccessToken: req.AccessToken, filledRefreshToken: req.RefreshToken,
		},
	}
	if err := s.refuseBeforeZalo(ctx, account); err != nil {
		return ZaloOAConnection{}, err
	}
	tokens, oa, err := s.checkZaloGrant(ctx, zaloGrant{
		App: zalo.App{ID: req.AppID, Secret: req.AppSecret}, OAID: req.OAID, AccessToken: req.AccessToken, RefreshToken: req.RefreshToken,
	})
	if err != nil {
		return ZaloOAConnection{}, err
	}
	var out ZaloOAConnection
	err = s.saveRenewedZaloPair(ctx, func(ctx context.Context) error {
		sealedTokens, err := json.Marshal(tokens) //nolint:gosec // G117: the pair is sealed in the vault, never logged or returned
		if err != nil {
			return fmt.Errorf("capture: encoding the zalo tokens: %w", err)
		}
		secrets, err := json.Marshal(zaloSecrets{AppSecret: req.AppSecret, OASecretKey: req.OASecretKey})
		if err != nil {
			return fmt.Errorf("capture: encoding the zalo webhook secrets: %w", err)
		}
		account.Token, account.Events = string(sealedTokens), string(secrets)
		return s.connectChatAccount(ctx, account, func(tx pgx.Tx, id ids.UUID) (map[string]any, error) {
			if err := recordZaloPairTx(ctx, tx, id, tokens); err != nil {
				return nil, err
			}
			var err error
			out, err = readZaloOA(ctx, tx, id)
			return zaloAuditImage(out), err
		})
	})
	if err != nil {
		return ZaloOAConnection{}, err
	}
	out.OAName = oa.Name
	return out, nil
}

// refuseBeforeZalo answers what Margince decides on its own, so such a refusal
// leaves the pasted refresh token unspent. The connect itself still enforces
// each rule, since another connect can land in between.
func (s *ChannelStore) refuseBeforeZalo(ctx context.Context, account chatAccount) error {
	if err := requireBusinessAdmin(ctx, principal.ActionCreate); err != nil {
		return err
	}
	if err := account.validate(); err != nil {
		return err
	}
	if err := s.requireZaloWiring(); err != nil {
		return err
	}
	if err := s.refuseLiveAccount(ctx, account); err != nil {
		return err
	}
	return s.rehearseChatSeat(ctx, account)
}

// ListZaloOAConnections returns the live Official Accounts, newest first.
func (s *ChannelStore) ListZaloOAConnections(ctx context.Context) ([]ZaloOAConnection, error) {
	return listChatAccounts[ZaloOAConnection](ctx, s, zalo.Provider, zaloColumns)
}

// DisconnectZaloOA archives the OA, ends its seat and destroys its sealed
// secrets. From the archive on the webhook route stores nothing for it.
func (s *ChannelStore) DisconnectZaloOA(ctx context.Context, id ids.UUID) error {
	return s.disconnectChatAccount(ctx, zalo.Provider, id, func(tx pgx.Tx, id ids.UUID) (map[string]any, error) {
		current, err := readZaloOA(ctx, tx, id)
		return zaloAuditImage(current), err
	})
}

// ChangeZaloOAVisibility sets who may read the messages of a connected OA, as
// ChangeWhatsAppVisibility does for a WhatsApp number.
func (s *ChannelStore) ChangeZaloOAVisibility(ctx context.Context, id ids.UUID, posture string, confirmed bool, readerTeam ids.UUID) (ZaloOAConnection, error) {
	var out ZaloOAConnection
	err := s.changeChatAccountVisibility(ctx, zalo.Provider, id, posture, confirmed, readerTeam, func(tx pgx.Tx) error {
		var err error
		out, err = readZaloOA(ctx, tx, id)
		return err
	})
	return out, err
}

// ZaloEndpoint is one live OA with the secret its webhook deliveries are signed
// with. It is what the unauthenticated webhook route reads, so it exists only
// for that route and never reaches a response body.
type ZaloEndpoint struct {
	ConnectionID ids.UUID
	OAID         string
	AppID        string
	OASecretKey  string
}

// ZaloEdge reads the live OAs' webhook secrets. It carries no principal gate
// because Zalo's call has none; the signature is what the caller checks against
// what this returns.
type ZaloEdge struct {
	db    *database.DB
	vault func() keyvault.Vault
	log   *slog.Logger
}

// NewZaloEdge reads through vault, which may be late-bound.
func NewZaloEdge(db *database.DB, vault func() keyvault.Vault, log *slog.Logger) *ZaloEdge {
	return &ZaloEdge{db: db, vault: vault, log: log}
}

// LiveEndpoints returns every OA that still receives, with its unsealed signing
// key. An OA that needs a new authorization still receives, because the
// signature does not depend on the access token.
func (e *ZaloEdge) LiveEndpoints(ctx context.Context) ([]ZaloEndpoint, error) {
	live, err := liveChatEndpoints[zaloSecrets](ctx, e.db, e.vault, e.log, zalo.Provider)
	if err != nil {
		return nil, err
	}
	out := make([]ZaloEndpoint, 0, len(live))
	for _, l := range live {
		out = append(out, ZaloEndpoint{ConnectionID: l.ConnectionID, OAID: l.Account, AppID: l.Channel, OASecretKey: l.Secrets.OASecretKey})
	}
	return out, nil
}
