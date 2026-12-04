// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The check of a Zalo Official Account's credentials before they are saved.
// The pasted access token must read the OA being connected, and the refresh
// token must renew with the app id and app secret. A refresh token is single
// use, so the OA is checked with the pasted access token first: tokens of
// another OA are then refused before Zalo spends them.

import (
	"context"
	"errors"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/zalo"
)

// The codes of the Zalo checks. writeZaloSetupErr gives each its status and
// the admin's remedy.
const (
	ZaloOAMismatch   = "zalo_oa_mismatch"
	ZaloGrantRefused = "zalo_grant_refused"
	ZaloUnreachable  = "zalo_unreachable"
	// ZaloTokenSpent is a check that ended after Zalo may have renewed the
	// pasted refresh token, which then no longer works.
	ZaloTokenSpent = "zalo_token_spent"
	ZaloRefused    = "zalo_setup_refused"
)

// ZaloSetupError is a check Zalo refused. Code is one of the Zalo codes; the
// cause stays in the log and never reaches the client.
type ZaloSetupError struct {
	Code  string
	cause error
}

func (e *ZaloSetupError) Error() string { return "capture: zalo setup: " + e.Code }

func (e *ZaloSetupError) Unwrap() error { return e.cause }

// zaloFailure turns a Zalo client error into the check's code.
func zaloFailure(err error) error {
	code := ZaloRefused
	switch {
	case errors.Is(err, zalo.ErrReauthRequired):
		code = ZaloGrantRefused
	case errors.Is(err, zalo.ErrUnreachable), errors.Is(err, zalo.ErrRateLimited):
		code = ZaloUnreachable
	}
	return &ZaloSetupError{Code: code, cause: err}
}

// WithZaloClient returns a copy of the store that checks Official Accounts
// through client.
func (s *ChannelStore) WithZaloClient(client *zalo.Client) *ChannelStore {
	next := *s
	next.zalo = client
	return &next
}

// zaloGrant is what the admin pasted for one OA.
type zaloGrant struct {
	App                       zalo.App
	OAID                      string
	AccessToken, RefreshToken string
}

// checkZaloGrant confirms the grant reads OAID and renews, and returns the
// renewed pair to seal in place of the pasted one, whose refresh token Zalo
// has spent.
func (s *ChannelStore) checkZaloGrant(ctx context.Context, grant zaloGrant) (zaloTokens, error) {
	if s.zalo == nil {
		return zaloTokens{}, ErrChannelWiringIncomplete
	}
	oa, err := s.zalo.OAProfile(ctx, grant.AccessToken)
	confirmed := err == nil
	switch {
	case confirmed && oa.ID != grant.OAID:
		return zaloTokens{}, &ZaloSetupError{Code: ZaloOAMismatch}
	case err != nil && !errors.Is(err, zalo.ErrReauthRequired):
		// An expired access token is normal here: the refresh below renews it.
		return zaloTokens{}, zaloFailure(err)
	}
	pair, err := s.zalo.Refresh(ctx, grant.App, grant.RefreshToken)
	if errors.Is(err, zalo.ErrUnreachable) {
		// Zalo may have renewed the pair and lost the answer.
		return zaloTokens{}, &ZaloSetupError{Code: ZaloTokenSpent, cause: err}
	}
	if err != nil {
		return zaloTokens{}, zaloFailure(err)
	}
	renewed := zaloTokens{AccessToken: pair.AccessToken, RefreshToken: pair.RefreshToken, ExpiresAt: time.Now().Add(pair.ExpiresIn).UTC()}
	if confirmed {
		return renewed, nil
	}
	oa, err = s.zalo.OAProfile(ctx, pair.AccessToken)
	if err != nil {
		return zaloTokens{}, &ZaloSetupError{Code: ZaloTokenSpent, cause: err}
	}
	if oa.ID != grant.OAID {
		return zaloTokens{}, &ZaloSetupError{Code: ZaloOAMismatch}
	}
	return renewed, nil
}
