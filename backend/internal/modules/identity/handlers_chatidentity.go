// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"net/http"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// chatHintDigits is how many trailing characters of an account the list shows.
const chatHintDigits = 4

// chatHint hides all but the last characters of an account.
func chatHint(account string) string {
	if len(account) <= chatHintDigits {
		return "…" + account
	}
	return "…" + account[len(account)-chatHintDigits:]
}

// CompanyChatAccount is a company account that takes a member's code, by the
// label customers know it by.
type CompanyChatAccount struct {
	Network ChatNetwork
	Label   string
}

// CompanyChatAccounts reads the company accounts a code can be sent to now. The
// capture module owns them, so the composition root injects the read.
type CompanyChatAccounts func(context.Context) ([]CompanyChatAccount, error)

// WithCompanyChatAccounts binds the read behind company_accounts. Without it no
// network has an account to send a code to.
func (h Handlers) WithCompanyChatAccounts(read CompanyChatAccounts) Handlers {
	h.companyChatAccounts = read
	return h
}

func wireChatIdentity(row ChatIdentity) identityapi.ChatIdentity {
	item := identityapi.ChatIdentity{
		Network: identityapi.ChatNetwork(row.Network), VerifiedAt: row.VerifiedAt, ExpiresAt: row.CodeExpiresAt,
	}
	if row.Account != "" {
		hint := chatHint(row.Account)
		item.AccountHint = &hint
	}
	return item
}

// ListMyChatIdentities implements GET /me/chat-identities.
func (h Handlers) ListMyChatIdentities(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.MyChatIdentities(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	var accounts []CompanyChatAccount
	if h.companyChatAccounts != nil {
		if accounts, err = h.companyChatAccounts(r.Context()); err != nil {
			httperr.Write(w, r, err)
			return
		}
	}
	out := identityapi.ChatIdentityList{
		Data:            make([]identityapi.ChatIdentity, 0, len(rows)),
		CompanyAccounts: make([]identityapi.ChatCompanyAccount, 0, len(accounts)),
	}
	for _, row := range rows {
		out.Data = append(out.Data, wireChatIdentity(row))
	}
	for _, account := range accounts {
		out.CompanyAccounts = append(out.CompanyAccounts, identityapi.ChatCompanyAccount{
			Network: identityapi.ChatNetwork(account.Network), Label: account.Label,
		})
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// StartMyChatVerification implements POST /me/chat-identities/{network}.
func (h Handlers) StartMyChatVerification(w http.ResponseWriter, r *http.Request, network string) {
	code, expires, err := h.svc.StartChatVerification(r.Context(), ChatNetwork(network))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, identityapi.ChatVerificationStarted{Network: identityapi.ChatNetwork(network), Code: code, ExpiresAt: expires})
}

// RemoveMyChatIdentity implements DELETE /me/chat-identities/{network}.
func (h Handlers) RemoveMyChatIdentity(w http.ResponseWriter, r *http.Request, network string) {
	if err := h.svc.RemoveChatIdentity(r.Context(), ChatNetwork(network)); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CancelMyChatVerification implements DELETE /me/chat-identities/{network}/code.
func (h Handlers) CancelMyChatVerification(w http.ResponseWriter, r *http.Request, network string) {
	left, err := h.svc.CancelChatVerification(r.Context(), ChatNetwork(network))
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireChatIdentity(left))
}
