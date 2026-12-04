// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Replacing a connected chat account's credentials. The new values are checked
// with the provider as a connect checks them, and a refusal leaves the account
// on the values it had.

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ReplaceWhatsAppCredentials checks the token and app secret with Meta, then
// seals them in place of the number's own. The verify token is kept. A missing
// subscription is made to webhookURL, as CheckWhatsAppSetup makes it.
func (s *ChannelStore) ReplaceWhatsAppCredentials(ctx context.Context, id ids.UUID, accessToken, appSecret, webhookURL string) (WhatsAppConnection, error) {
	if err := s.readyToSubscribe(ctx, principal.ActionUpdate); err != nil {
		return WhatsAppConnection{}, err
	}
	if err := requireFilled(map[string]string{filledAccessToken: accessToken, filledAppSecret: appSecret}); err != nil {
		return WhatsAppConnection{}, err
	}
	conn, _, hook, err := s.whatsappHook(ctx, id, webhookURL)
	if err != nil {
		return WhatsAppConnection{}, err
	}
	if _, err := s.ensureWhatsAppSetup(ctx, whatsapp.Caller{Token: accessToken, AppSecret: appSecret}, conn.WABAID, conn.PhoneNumberID, hook); err != nil {
		return WhatsAppConnection{}, err
	}
	var out WhatsAppConnection
	err = s.rotateChatCredentials(ctx, whatsapp.Provider, id, func(original []byte) (string, string, error) {
		var secrets whatsappSecrets
		if err := json.Unmarshal(original, &secrets); err != nil {
			return "", "", err
		}
		secrets.AppSecret = appSecret
		encoded, err := json.Marshal(secrets)
		return accessToken, string(encoded), err
	}, func(tx pgx.Tx) error {
		var err error
		out, err = readWhatsApp(ctx, tx, id)
		return err
	})
	return out, err
}

// ZaloReplacement is what the admin pastes to replace an OA's credentials.
type ZaloReplacement struct {
	AccessToken, RefreshToken, AppSecret, OASecretKey string
}

// ReplaceZaloCredentials checks the pasted grant with Zalo against the OA and
// app the connection already names. It then seals the renewed pair and the
// webhook secrets in place of the connection's own.
func (s *ChannelStore) ReplaceZaloCredentials(ctx context.Context, id ids.UUID, in ZaloReplacement) (ZaloOAConnection, error) {
	pair := zaloTokens{AccessToken: in.AccessToken, RefreshToken: in.RefreshToken}
	secrets := zaloSecrets{AppSecret: in.AppSecret, OASecretKey: in.OASecretKey}
	if err := requireBusinessAdmin(ctx, principal.ActionUpdate); err != nil {
		return ZaloOAConnection{}, err
	}
	if err := requireFilled(map[string]string{
		filledAccessToken: pair.AccessToken, filledRefreshToken: pair.RefreshToken,
		filledAppSecret: secrets.AppSecret, filledOASecretKey: secrets.OASecretKey,
	}); err != nil {
		return ZaloOAConnection{}, err
	}
	if err := s.requireZaloWiring(); err != nil {
		return ZaloOAConnection{}, err
	}
	current, err := s.liveZaloOA(ctx, id)
	if err != nil {
		return ZaloOAConnection{}, err
	}
	renewed, err := s.checkZaloGrant(ctx, zaloGrant{
		App: zalo.App{ID: current.AppID, Secret: secrets.AppSecret}, OAID: current.OAID, AccessToken: pair.AccessToken, RefreshToken: pair.RefreshToken,
	})
	if err != nil {
		return ZaloOAConnection{}, err
	}
	var out ZaloOAConnection
	err = s.saveRenewedZaloPair(ctx, func(ctx context.Context) error {
		secretsBefore, err := s.zaloEventsRef(ctx, id)
		if err != nil {
			return err
		}
		rotate := func() error {
			return s.rotateChatCredentials(ctx, zalo.Provider, id, func([]byte) (string, string, error) {
				token, err := json.Marshal(renewed) // #nosec G117 -- Encoded only for encrypted credential storage.
				if err != nil {
					return "", "", err
				}
				events, err := json.Marshal(secrets)
				return string(token), string(events), err
			}, func(tx pgx.Tx) error {
				var err error
				out, err = readZaloOA(ctx, tx, id)
				return err
			})
		}
		// The renewer may have rotated the token pair meanwhile; the renewed pair
		// is still good, so it is sealed again over the renewer's. Changed webhook
		// secrets are another admin's replacement, which stands.
		if err := rotate(); !errors.Is(err, apperrors.ErrVersionSkew) {
			return err
		}
		if now, err := s.zaloEventsRef(ctx, id); err != nil || now != secretsBefore {
			return errors.Join(apperrors.ErrVersionSkew, err)
		}
		return rotate()
	})
	return out, err
}

// zaloEventsRef reads the ref of an OA's sealed webhook secrets. Only an admin
// replacement changes it; the renewer rotates the token pair alone.
func (s *ChannelStore) zaloEventsRef(ctx context.Context, id ids.UUID) (string, error) {
	var ref string
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT events_credential_ref FROM channel_connection WHERE provider = $1 AND id = $2`,
			zalo.Provider, id).Scan(&ref)
	})
	return ref, err
}

// liveZaloOA reads one live Official Account, or ErrNotFound.
func (s *ChannelStore) liveZaloOA(ctx context.Context, id ids.UUID) (ZaloOAConnection, error) {
	var out ZaloOAConnection
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanZaloConnection(tx.QueryRow(ctx, `SELECT `+zaloColumns+` FROM channel_connection
			 WHERE `+zaloRow+` AND id = $2 AND archived_at IS NULL`, zalo.Provider, id))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ZaloOAConnection{}, apperrors.ErrNotFound
	}
	return out, err
}
