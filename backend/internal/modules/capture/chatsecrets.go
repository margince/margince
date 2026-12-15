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
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ReplaceWhatsAppCredentials checks the token and app secret with Meta, then
// seals them in place of the number's own. The verify token is kept. A missing
// subscription is made to webhookURL, as CheckWhatsAppSetup makes it. Margince
// does not track when a pasted token ends, so the number keeps no expiry. It
// keeps no signup's app id or kind either, so it counts as entered by hand from then on.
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
	return s.rotateWhatsAppCredentials(ctx, id, whatsappRotation{AccessToken: accessToken, AppSecret: appSecret}, nil)
}

// whatsappRotation is what a rotation seals in place of a number's own. It holds
// the token Meta accepted, when it ends, the app's secret and the signup's app id.
// SignupKind is the kind of number the signup connected, nil for a pasted token.
type whatsappRotation struct {
	AccessToken, AppSecret, AppID string
	ExpiresAt                     *time.Time
	SignupKind                    *WhatsAppSignupKind
}

// rotateWhatsAppCredentials seals next in place of the number's own. The verify
// token is kept. guard sees the row and its sealed secrets as the commit finds them.
func (s *ChannelStore) rotateWhatsAppCredentials(ctx context.Context, id ids.UUID, next whatsappRotation,
	guard func(WhatsAppConnection, whatsappSecrets) error,
) (WhatsAppConnection, error) {
	var out WhatsAppConnection
	var stored whatsappSecrets
	err := s.rotateChatCredentials(ctx, whatsapp.Provider, id, func(_ connectionRefs, original []byte) (string, string, error) {
		if err := json.Unmarshal(original, &stored); err != nil {
			return "", "", err
		}
		secrets := stored
		secrets.AppSecret, secrets.AppID = next.AppSecret, next.AppID
		encoded, err := json.Marshal(secrets)
		return next.AccessToken, string(encoded), err
	}, func(tx pgx.Tx) (rotationDetail, error) {
		prior, err := readWhatsApp(ctx, tx, id)
		if err != nil {
			return rotationDetail{}, err
		}
		// The commit refuses refs other than the ones build read, so stored is
		// the row's own here and a refusal rolls the rotation back.
		if guard != nil {
			if err := guard(prior, stored); err != nil {
				return rotationDetail{}, err
			}
		}
		if err := recordWhatsAppTokenTx(ctx, tx, id, next.ExpiresAt, next.SignupKind); err != nil {
			return rotationDetail{}, err
		}
		out, err = readWhatsApp(ctx, tx, id)
		return rotationDetail{
			before: map[string]any{columnTokenExpiresAt: prior.TokenExpiresAt, columnSignupKind: prior.SignupKind},
			after:  map[string]any{columnTokenExpiresAt: out.TokenExpiresAt, columnSignupKind: out.SignupKind},
		}, err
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
	renewed, _, err := s.checkZaloGrant(ctx, zaloGrant{
		App: zalo.App{ID: current.AppID, Secret: secrets.AppSecret}, OAID: current.OAID, AccessToken: pair.AccessToken, RefreshToken: pair.RefreshToken,
	})
	if err != nil {
		return ZaloOAConnection{}, err
	}
	var out ZaloOAConnection
	err = s.saveRenewedZaloPair(ctx, func(ctx context.Context) error {
		var secretsBefore keyvault.Ref
		rotate := func() error {
			return s.rotateChatCredentials(ctx, zalo.Provider, id, func(prior connectionRefs, _ []byte) (string, string, error) {
				// The commit refuses refs other than prior, so this check holds at commit:
				// a retry never seals over webhook secrets another admin replaced.
				if secretsBefore == "" {
					secretsBefore = prior.events
				} else if prior.events != secretsBefore {
					return "", "", apperrors.ErrVersionSkew
				}
				token, err := json.Marshal(renewed) // #nosec G117 -- Encoded only for encrypted credential storage.
				if err != nil {
					return "", "", err
				}
				events, err := json.Marshal(secrets)
				return string(token), string(events), err
			}, func(tx pgx.Tx) (rotationDetail, error) {
				if err := recordZaloPairTx(ctx, tx, id, renewed); err != nil {
					return rotationDetail{}, err
				}
				var err error
				out, err = readZaloOA(ctx, tx, id)
				return rotationDetail{}, err
			})
		}
		// The renewer may have rotated the token pair meanwhile; the renewed pair
		// is still good, so it is sealed again over the renewer's.
		if err := rotate(); !errors.Is(err, apperrors.ErrVersionSkew) {
			return err
		}
		return rotate()
	})
	return out, err
}

// liveZaloOA reads one live Official Account, or ErrNotFound.
func (s *ChannelStore) liveZaloOA(ctx context.Context, id ids.UUID) (ZaloOAConnection, error) {
	var out ZaloOAConnection
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = scanZaloConnection(tx.QueryRow(ctx, `SELECT `+zaloColumns+` FROM channel_connection
			 WHERE `+zaloRow+` AND id = $2 AND archived_at IS NULL`, zalo.Provider, id))
		if err != nil {
			return err
		}
		return hideUnseenFailedMedia(ctx, tx, &out.ChatHealth)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ZaloOAConnection{}, apperrors.ErrNotFound
	}
	return out, err
}
