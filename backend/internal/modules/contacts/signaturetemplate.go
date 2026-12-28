// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"
	"net/http"
	"strings"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// GetSignatureTemplate reads the workspace's signature layout through the
// settings gate, so only a seat that may read installation settings sees it.
func (s *Store) GetSignatureTemplate(ctx context.Context) (string, error) {
	if err := auth.Require(ctx, installationSettingsObject, principal.ActionRead); err != nil {
		return "", err
	}
	if s.settings == nil {
		return "", errors.New("contacts: the signature template is not wired; the installation cannot read it")
	}
	return config.StoredVal(ctx, s.settings, SignatureTemplate)
}

// SaveSignatureTemplate writes the layout through the configuration, which
// gates it, refuses a boot-set value, validates and audits it. The send path
// sanitizes the markup, so what an admin types never reaches a recipient
// unchecked.
func (s *Store) SaveSignatureTemplate(ctx context.Context, template string) (string, error) {
	if err := auth.Require(ctx, installationSettingsObject, principal.ActionUpdate); err != nil {
		return "", err
	}
	if s.settings == nil {
		return "", errors.New("contacts: the signature template is not wired; the installation cannot change it")
	}
	trimmed := strings.TrimSpace(template)
	if err := config.Save(ctx, s.settings, SignatureTemplate, trimmed); err != nil {
		return "", err
	}
	return trimmed, nil
}

// GetEmailSignatureTemplate implements GET /email-signature-template.
func (h Handlers) GetEmailSignatureTemplate(w http.ResponseWriter, r *http.Request) {
	template, err := h.store.GetSignatureTemplate(r.Context())
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, contactsapi.EmailSignatureTemplate{
		Template: template, Locks: h.settingLocks(r.Context(), SignatureTemplate),
	})
}

// SaveEmailSignatureTemplate implements PUT /email-signature-template (admin/ops, human only).
func (h Handlers) SaveEmailSignatureTemplate(w http.ResponseWriter, r *http.Request) {
	var body contactsapi.EmailSignatureTemplate
	if !httperr.Decode(w, r, &body) {
		return
	}
	template, err := h.store.SaveSignatureTemplate(r.Context(), body.Template)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, contactsapi.EmailSignatureTemplate{
		Template: template, Locks: h.settingLocks(r.Context(), SignatureTemplate),
	})
}

// WithLocks binds what reports the settings a boot source sets.
func (h Handlers) WithLocks(locks func(ctx context.Context, surface []config.Any) *[]commonapi.SettingLock) Handlers {
	h.locks = locks
	return h
}

// settingLocks are the locks among surface, the settings one response carries.
func (h Handlers) settingLocks(ctx context.Context, surface ...config.Any) *[]commonapi.SettingLock {
	if h.locks == nil {
		return nil
	}
	return h.locks(ctx, surface)
}
