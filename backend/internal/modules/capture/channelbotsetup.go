// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TelegramBotSetup is what Telegram answered about a connected bot. A refused
// token is a finding, not a failure, so the other fields are then zero.
type TelegramBotSetup struct {
	TokenAccepted bool
	BotUsername   string
	BusinessMode  bool
	Webhook       telegram.WebhookInfo
}

// CheckTelegramBotSetup asks Telegram about a connected bot with its sealed
// token. It clears no webhook and reads no updates, because the poller owns
// both. A check that took a batch would take the customer's messages with it.
func (s *ChannelStore) CheckTelegramBotSetup(ctx context.Context, id ids.UUID) (TelegramBotSetup, error) {
	if err := requireBusinessAdmin(ctx, principal.ActionUpdate); err != nil {
		return TelegramBotSetup{}, err
	}
	if s.vault == nil || s.telegram == nil {
		return TelegramBotSetup{}, ErrChannelWiringIncomplete
	}
	company, err := s.db.Workspace(ctx)
	if err != nil {
		return TelegramBotSetup{}, err
	}
	current, err := s.readChannelRow(ctx, id)
	if err != nil {
		return TelegramBotSetup{}, err
	}
	if current.Provider != ProviderTelegram {
		return TelegramBotSetup{}, fmt.Errorf("only a Telegram bot has a setup check: %w", apperrors.ErrInvalidArgument)
	}
	token, err := s.vault.Get(ctx, ids.From[ids.WorkspaceKind](company.UUID), current.refs.token)
	if err != nil {
		return TelegramBotSetup{}, fmt.Errorf("capture: reading the sealed token of channel connection %s: %w", id, err)
	}
	setup, err := askTelegramAboutBot(ctx, s.telegram, string(token))
	if err != nil || !setup.TokenAccepted {
		return setup, err
	}
	return setup, s.db.Tx(ctx, func(tx pgx.Tx) error {
		// The bot row is locked before its seats, in the order a token
		// replacement takes them. A row replaced since the read keeps its state.
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM channel_connection
 WHERE id=@id AND version=@version AND archived_at IS NULL FOR UPDATE`,
			pgx.NamedArgs{"id": id, sqlArgVersion: current.Version}).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("capture: locking channel connection %s: %w", id, err)
		}
		if err := forgetCredentialFailureAtTx(ctx, tx, id, &current.Version, classAuth); err != nil {
			return err
		}
		// The poller parks a bot whose token Telegram refused; the token it
		// accepts now puts the bot back in the poll rotation.
		if status != channelStatusReauthRequired {
			return nil
		}
		return restoreAcceptedTokenTx(ctx, tx, id, ProviderTelegram, current.Version)
	})
}

// askTelegramAboutBot reads getMe and then getWebhookInfo. A token revoked
// between the two calls is still a refused token, so either refusal is a finding.
func askTelegramAboutBot(ctx context.Context, api telegram.API, token string) (TelegramBotSetup, error) {
	bot, err := api.GetMe(ctx, token)
	if err == nil {
		var webhook telegram.WebhookInfo
		webhook, err = api.WebhookInfo(ctx, token)
		if err == nil {
			return TelegramBotSetup{TokenAccepted: true, BotUsername: bot.Username, BusinessMode: bot.CanConnectToBusiness, Webhook: webhook}, nil
		}
	}
	if errors.Is(err, telegram.ErrTokenRejected) {
		return TelegramBotSetup{}, nil
	}
	return TelegramBotSetup{}, err
}
