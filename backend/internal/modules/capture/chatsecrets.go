// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (s *ChannelStore) replaceWhatsAppCredentials(ctx context.Context, id ids.UUID, accessToken, appSecret string) (WhatsAppConnection, error) {
	var out WhatsAppConnection
	err := s.rotateChatCredentials(ctx, whatsapp.Provider, id, func(original []byte) (string, string, error) {
		if strings.TrimSpace(accessToken) == "" || strings.TrimSpace(appSecret) == "" {
			return "", "", apperrors.ErrInvalidArgument
		}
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

func (s *ChannelStore) replaceZaloCredentials(ctx context.Context, id ids.UUID, pair zaloTokens, secrets zaloSecrets) (ZaloOAConnection, error) {
	var out ZaloOAConnection
	err := s.rotateChatCredentials(ctx, zalo.Provider, id, func([]byte) (string, string, error) {
		for _, value := range []string{pair.AccessToken, pair.RefreshToken, secrets.AppSecret, secrets.OASecretKey} {
			if strings.TrimSpace(value) == "" {
				return "", "", apperrors.ErrInvalidArgument
			}
		}
		token, err := json.Marshal(pair) // #nosec G117 -- Encoded only for encrypted credential storage.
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
	return out, err
}
