// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// serverSecretPrefix marks a secret this installation minted, so one pasted
// into the wrong settings field is recognisable.
const serverSecretPrefix = "mwf_"

// mintFormKey answers 192 random bits as 32 base64url characters. The key is
// unguessable, so a paused or archived form cannot be found by walking keys.
func mintFormKey() (string, error) {
	var buf [24]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("webforms: minting a form key: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf[:]), nil
}

func mintSigningSecret() (string, error) {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("webforms: minting a signing secret: %w", err)
	}
	return serverSecretPrefix + base64.RawURLEncoding.EncodeToString(buf[:]), nil
}

// workspaceOf names the company a signing secret is sealed under. A request
// with no live company is refused, as one with no standing is.
func (s *Store) workspaceOf(ctx context.Context) (ids.WorkspaceID, error) {
	ws, err := s.db.Workspace(ctx)
	if err != nil {
		return ids.WorkspaceID{}, fmt.Errorf("this installation has no live company: %w", apperrors.ErrPermissionDenied)
	}
	return ws, nil
}

// storeSecret seals the secret a signed sender needs and answers its ref. A
// secret it minted is answered too, to be shown once. A browser form stores
// nothing. Nor does a Webflow form until its secret is pasted, since its
// webhook needs the form's address first; an unsigned post is refused.
func (s *Store) storeSecret(ctx context.Context, sender string, pasted *string) (ref *string, minted string, err error) {
	if !signedSender(sender) {
		return nil, "", nil
	}
	if s.vault == nil {
		return nil, "", badInput("sender", "this installation has no secret store, so only a browser form can be set up")
	}
	mint := MintsSecret(sender, pasted)
	if !mint && (pasted == nil || *pasted == "") {
		return nil, "", nil
	}
	if err := auth.RequireRecentSignIn(ctx); err != nil {
		return nil, "", err
	}
	secret := ""
	if mint {
		if secret, err = mintSigningSecret(); err != nil {
			return nil, "", err
		}
	} else {
		secret = *pasted
	}
	ws, err := s.workspaceOf(ctx)
	if err != nil {
		return nil, "", err
	}
	stored, err := s.vault.Put(ctx, ws, []byte(secret))
	if err != nil {
		return nil, "", fmt.Errorf("webforms: sealing the form's secret: %w", err)
	}
	out := string(stored)
	if mint {
		minted = secret
	}
	return &out, minted, nil
}

// openSecret answers the secret a signed form verifies against.
func (s *Store) openSecret(ctx context.Context, f Form) ([]byte, error) {
	if f.SecretRef == nil || s.vault == nil {
		return nil, errUnverified
	}
	ws, err := s.workspaceOf(ctx)
	if err != nil {
		return nil, err
	}
	return s.vault.Get(ctx, ws, keyvault.Ref(*f.SecretRef))
}

// The lifecycles name why a form's secret is destroyed, in the credential queue and its log lines.
const (
	secretReplaced = "web form secret replaced"
	secretRotated  = "web form secret rotated"
	formArchived   = "web form archived"
)

// retireSecret queues a secret for deletion in the transaction that stops naming it.
func retireSecret(ctx context.Context, tx pgx.Tx, ref *string, lifecycle string) error {
	if ref == nil {
		return nil
	}
	return keyvault.Retire(ctx, tx, keyvault.Ref(*ref), lifecycle)
}

// dropSecret destroys a secret retireSecret queued. It runs after the change
// that orphaned it is settled, and never fails that change.
func (s *Store) dropSecret(ctx context.Context, ref *string, lifecycle string) {
	if ws, ok := s.cleanupCompany(ctx, ref); ok {
		keyvault.DeleteDetached(ctx, s.vault, s.log, ws, keyvault.Ref(*ref), lifecycle)
	}
}

// discardSecret destroys a secret sealed for a change that did not commit.
func (s *Store) discardSecret(ctx context.Context, cause error, ref *string, lifecycle string) {
	if ws, ok := s.cleanupCompany(ctx, ref); ok {
		keyvault.Discard(ctx, cause, s.db.Tx, s.vault, s.log, ws, lifecycle, keyvault.Ref(*ref))
	}
}

// cleanupCompany names the company a secret is destroyed under, or reports
// that there is nothing to destroy or no company to name.
func (s *Store) cleanupCompany(ctx context.Context, ref *string) (ids.UUID, bool) {
	if ref == nil {
		return ids.UUID{}, false
	}
	ws, err := s.db.Workspace(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "a signing secret was not destroyed, because no live company could be named", "err", err)
		return ids.UUID{}, false
	}
	return ws.UUID, true
}
