// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package chatmembers answers the capture sink's two questions about a member's
// chat account from the identity module. Who owns this account? Is this message
// the code that confirms it?
package chatmembers

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Members answers both questions from the members' verified accounts.
type Members struct {
	Identity *identity.Service
}

// New is Members over the installation's identity service, judging grants
// under rbac, the composition's RBAC vocabulary.
func New(pool *pgxpool.Pool, rbac identity.RbacObjects) Members {
	return Members{Identity: identity.NewService(pool).WithRbacObjects(rbac)}
}

// network names the provider's chat network. A provider with no verified
// accounts, and a WhatsApp sender with no phone number, answer false.
func network(provider, scope string) (identity.ChatNetwork, bool) {
	switch provider {
	case "telegram", "telegram_business":
		return identity.ChatTelegram, true
	case "whatsapp":
		return identity.ChatWhatsApp, scope == ""
	case "zalo_oa":
		return identity.ChatZalo, true
	}
	return "", false
}

// MemberOf is the member who verified the account.
func (m Members) MemberOf(ctx context.Context, tx pgx.Tx, provider, scope, account string) (ids.UUID, bool, error) {
	n, ok := network(provider, scope)
	if !ok {
		return ids.Nil, false, nil
	}
	return identity.ChatMemberTx(ctx, tx, n, scope, account)
}

// RedeemCodeTx verifies the account when text is a pending code. An account
// another member already verified still consumes the message, so the code is
// not filed as correspondence, and verifies nothing. It names no member then.
func (m Members) RedeemCodeTx(ctx context.Context, tx pgx.Tx, provider, scope, account, text string) (ids.UUID, bool, error) {
	n, ok := network(provider, scope)
	if !ok {
		return ids.Nil, false, nil
	}
	if provider == telegram.Provider {
		text = telegram.StartPayload(text)
	}
	member, redeemed, err := identity.RedeemChatCodeTx(ctx, tx, n, scope, account, text)
	if errors.Is(err, identity.ErrChatIdentityTaken) {
		return ids.Nil, true, nil
	}
	return member, redeemed, err
}

// AccountOf is the account the member verified on the provider's network, with
// the language the member reads Margince in.
func (m Members) AccountOf(ctx context.Context, tx pgx.Tx, provider string, member ids.UUID) (capture.MemberAccount, bool, error) {
	n, ok := network(provider, "")
	if !ok {
		return capture.MemberAccount{}, false, nil
	}
	account, found, err := identity.ChatAccountTx(ctx, tx, n, member)
	if err != nil || !found {
		return capture.MemberAccount{}, false, err
	}
	return capture.MemberAccount{Scope: account.Scope, ID: account.ID, Locale: account.Locale}, true, nil
}

// CompanyAccounts reads the company accounts a member's code can be sent to.
func CompanyAccounts(db *database.DB) identity.CompanyChatAccounts {
	return func(ctx context.Context) ([]identity.CompanyChatAccount, error) {
		destinations, err := capture.ChatDestinations(ctx, db)
		if err != nil {
			return nil, err
		}
		accounts := make([]identity.CompanyChatAccount, 0, len(destinations))
		for _, d := range destinations {
			if n, ok := network(d.Provider, ""); ok {
				accounts = append(accounts, identity.CompanyChatAccount{Network: n, Label: d.Label})
			}
		}
		return accounts, nil
	}
}
