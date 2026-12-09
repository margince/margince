// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The check of a Zalo Official Account's credentials before they are saved.
// The refresh token must renew with the app id and app secret, and the pair it
// renews must read the OA being connected. A refresh token is single use. So
// the pasted access token reads the OA first, and an access token of another
// OA is refused before Zalo spends the refresh token.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The codes of the Zalo checks. writeZaloSetupErr gives each its status and
// the admin's remedy.
const (
	ZaloOAMismatch   = "zalo_oa_mismatch"
	ZaloGrantRefused = "zalo_grant_refused"
	ZaloUnreachable  = "zalo_unreachable"
	// ZaloTokenSpent is a connect or replacement that ended after Zalo may
	// have renewed the pasted refresh token, which then no longer works.
	ZaloTokenSpent = "zalo_token_spent" //nolint:gosec // G101: an error code, not a credential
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

// requireZaloWiring refuses a connect or a replacement this installation could
// neither check with Zalo nor seal.
func (s *ChannelStore) requireZaloWiring() error {
	if s.zalo == nil || s.vault == nil {
		return fmt.Errorf("configure a credential store for this installation, so the secrets can be sealed: %w", ErrChannelWiringIncomplete)
	}
	return nil
}

// zaloSaveTimeout bounds the save of a renewed pair: a few vault seals and one
// transaction.
const zaloSaveTimeout = 30 * time.Second

// saveRenewedZaloPair runs save after Zalo spent the pasted refresh token. The
// save outlives the request, and a failure is ZaloTokenSpent: the pasted pair
// no longer works, so the admin must create a new one.
func (s *ChannelStore) saveRenewedZaloPair(ctx context.Context, save func(context.Context) error) error {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), zaloSaveTimeout)
	defer cancel()
	err := save(saveCtx)
	if err == nil {
		return nil
	}
	s.log.ErrorContext(ctx, "capture: zalo renewed a pasted grant that could not be saved", "error", err)
	return &ZaloSetupError{Code: ZaloTokenSpent, cause: err}
}

// zaloGrant is what the admin pasted for one OA.
type zaloGrant struct {
	App                       zalo.App
	OAID                      string
	AccessToken, RefreshToken string
}

// checkZaloGrant renews the grant and confirms the renewed pair reads OAID. It
// returns that pair to seal in place of the pasted one, whose refresh token
// Zalo has spent, and the OA the pair reads. The renewed pair is read even when
// the pasted access token read OAID, since the refresh token may belong to
// another OA.
func (s *ChannelStore) checkZaloGrant(ctx context.Context, grant zaloGrant) (zaloTokens, zalo.OA, error) {
	oa, err := s.zalo.OAProfile(ctx, grant.AccessToken)
	switch {
	case err == nil && oa.ID != grant.OAID:
		return zaloTokens{}, zalo.OA{}, &ZaloSetupError{Code: ZaloOAMismatch}
	case err != nil && !errors.Is(err, zalo.ErrReauthRequired):
		// An expired access token is normal here: the refresh below renews it.
		return zaloTokens{}, zalo.OA{}, zaloFailure(err)
	}
	pair, err := s.zalo.Refresh(ctx, grant.App, grant.RefreshToken)
	if errors.Is(err, zalo.ErrUnreachable) {
		// Zalo may have renewed the pair and lost the answer.
		return zaloTokens{}, zalo.OA{}, &ZaloSetupError{Code: ZaloTokenSpent, cause: err}
	}
	if err != nil {
		return zaloTokens{}, zalo.OA{}, zaloFailure(err)
	}
	renewed := zaloTokens{AccessToken: pair.AccessToken, RefreshToken: pair.RefreshToken, ExpiresAt: time.Now().Add(pair.ExpiresIn).UTC()}
	// A read that fails after Zalo spent the pasted refresh token is ZaloTokenSpent.
	oa, err = s.confirmZaloOA(ctx, pair.AccessToken, grant.OAID, func(err error) error {
		return &ZaloSetupError{Code: ZaloTokenSpent, cause: err}
	})
	if err != nil {
		return zaloTokens{}, zalo.OA{}, err
	}
	return renewed, oa, nil
}

// confirmZaloOA reads the Official Account a renewed access token opens and
// refuses one other than oaID. failed turns a failed read into the caller's
// refusal, since what was saved by then differs between the callers.
func (s *ChannelStore) confirmZaloOA(ctx context.Context, accessToken, oaID string, failed func(error) error) (zalo.OA, error) {
	oa, err := s.zalo.OAProfile(ctx, accessToken)
	if err != nil {
		return zalo.OA{}, failed(err)
	}
	if oa.ID != oaID {
		return zalo.OA{}, &ZaloSetupError{Code: ZaloOAMismatch}
	}
	return oa, nil
}

// ZaloSetup is what Check setup confirmed: the OA the renewed pair opens and
// when its access token expires.
type ZaloSetup struct {
	OA        zalo.OA
	ExpiresAt time.Time
}

// CheckZaloSetup runs the connect's check on the pair a connected OA holds. It
// renews the pair now through the renewal pass's own locked step. That step
// keeps the new pair and records a refusal as a pass does. The check then
// confirms that the renewed access token opens the OA.
func (s *ChannelStore) CheckZaloSetup(ctx context.Context, id ids.UUID) (ZaloSetup, error) {
	if err := requireBusinessAdmin(ctx, principal.ActionUpdate); err != nil {
		return ZaloSetup{}, err
	}
	if err := s.requireZaloWiring(); err != nil {
		return ZaloSetup{}, err
	}
	current, err := s.liveZaloOA(ctx, id)
	if err != nil {
		return ZaloSetup{}, err
	}
	// The pair of an account that needs new credentials no longer renews.
	if current.Status != channelStatusConnected {
		return ZaloSetup{}, &ZaloSetupError{Code: ZaloGrantRefused}
	}
	company, err := s.db.Workspace(ctx)
	if err != nil {
		return ZaloSetup{}, err
	}
	renewer := &ZaloRenewer{Pool: s.db.Pool(), Vault: s.vault, Client: s.zalo, Log: s.log, Now: s.now, Tx: s.db.Tx}
	done, err := renewer.renewOne(ctx, company.UUID, id, renewNow)
	switch {
	case done.refused:
		return ZaloSetup{}, &ZaloSetupError{Code: ZaloGrantRefused}
	case err != nil && done.spent:
		return ZaloSetup{}, &ZaloSetupError{Code: ZaloTokenSpent, cause: err}
	case err != nil && zaloAnswered(err):
		return ZaloSetup{}, zaloFailure(err)
	case err != nil:
		return ZaloSetup{}, err
	case done.access == "":
		// Between the read and the lock the account was disconnected or parked.
		return ZaloSetup{}, apperrors.ErrNotFound
	}
	oa, err := s.confirmZaloOA(ctx, done.access, current.OAID, zaloFailure)
	if err != nil {
		return ZaloSetup{}, err
	}
	return ZaloSetup{OA: oa, ExpiresAt: done.expiresAt}, nil
}

// zaloAnswered says err is Zalo's answer or its absence, not a failure of
// Margince's own, which stays a 500.
func zaloAnswered(err error) bool {
	return errors.Is(err, zalo.ErrUnreachable) || errors.Is(err, zalo.ErrRateLimited) || errors.Is(err, zalo.ErrRejected)
}
