// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"context"
	"net/http"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	webformsapi "github.com/margince/margince/backend/internal/contracts/webforms"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// InquirySettings joins policy and form writes without either module owning the other's rows.
type InquirySettings interface {
	HandleExisting(context.Context, ids.UUID, webformsapi.WebsiteInquiryExistingRequest) (webformsapi.WebsiteInquiryHandlingResults, error)
	Preview(context.Context, ids.UUID, webformsapi.WebsiteInquiryPreviewRequest, time.Time) (webformsapi.WebsiteInquiryHandlingPreview, error)
	Save(context.Context, ids.UUID, int64, webformsapi.WebsiteInquiryHandlingRequest) (webformsapi.WebsiteInquiryHandling, error)
	SwitchOff(ctx context.Context, automationID ids.UUID) error
}

// WithInquirySettings is a copy of the store that saves and runs inquiry
// policies through settings.
func (s *Store) WithInquirySettings(settings InquirySettings) *Store {
	clone := *s
	clone.settings = settings
	return &clone
}

// SaveHandling stores the inquiry policy of form id. The policy must name the
// same form.
func (s *Store) SaveHandling(ctx context.Context, id ids.UUID, version int64, in webformsapi.WebsiteInquiryHandlingRequest) (webformsapi.WebsiteInquiryHandling, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionUpdate); err != nil {
		return webformsapi.WebsiteInquiryHandling{}, err
	}
	if ids.UUID(in.Policy.FormId) != id {
		return webformsapi.WebsiteInquiryHandling{}, badInput("policy.form_id", "must name this website form")
	}
	if s.settings == nil {
		return webformsapi.WebsiteInquiryHandling{}, apperrors.ErrNotFound
	}
	return s.settings.Save(ctx, id, version, in)
}

// SaveWebFormHandling serves a form's inquiry policy save. It needs If-Match.
func (h Handlers) SaveWebFormHandling(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ webformsapi.SaveWebFormHandlingParams) {
	version, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	if version == nil {
		httperr.Write(w, r, httperr.Validation("If-Match", "missing_if_match", "saving the handling needs the form version you last read"))
		return
	}
	var request webformsapi.WebsiteInquiryHandlingRequest
	if !httperr.Decode(w, r, &request) {
		return
	}
	out, err := h.store.SaveHandling(r.Context(), ids.UUID(id), *version, request)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// PreviewHandling shows what an inquiry policy would do on form id, and writes
// nothing.
func (s *Store) PreviewHandling(ctx context.Context, id ids.UUID, in webformsapi.WebsiteInquiryPreviewRequest, now time.Time) (webformsapi.WebsiteInquiryHandlingPreview, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionRead); err != nil {
		return webformsapi.WebsiteInquiryHandlingPreview{}, err
	}
	if ids.UUID(in.Policy.FormId) != id {
		return webformsapi.WebsiteInquiryHandlingPreview{}, badInput("policy.form_id", "must name this website form")
	}
	if s.settings == nil {
		return webformsapi.WebsiteInquiryHandlingPreview{}, apperrors.ErrNotFound
	}
	return s.settings.Preview(ctx, id, in, now)
}

// PreviewWebFormHandling serves a form's inquiry policy preview.
func (h Handlers) PreviewWebFormHandling(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var request webformsapi.WebsiteInquiryPreviewRequest
	if !httperr.Decode(w, r, &request) {
		return
	}
	out, err := h.store.PreviewHandling(r.Context(), ids.UUID(id), request, h.now().UTC())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// HandleExisting runs the saved policy of form id over submissions accepted
// earlier.
func (s *Store) HandleExisting(ctx context.Context, id ids.UUID, in webformsapi.WebsiteInquiryExistingRequest) (webformsapi.WebsiteInquiryHandlingResults, error) {
	if err := auth.Require(ctx, rbacObject, principal.ActionUpdate); err != nil {
		return webformsapi.WebsiteInquiryHandlingResults{}, err
	}
	if s.settings == nil {
		return webformsapi.WebsiteInquiryHandlingResults{}, apperrors.ErrNotFound
	}
	return s.settings.HandleExisting(ctx, id, in)
}

// HandleExistingWebFormInquiries serves the run over a form's earlier submissions.
func (h Handlers) HandleExistingWebFormInquiries(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var request webformsapi.WebsiteInquiryExistingRequest
	if !httperr.Decode(w, r, &request) {
		return
	}
	out, err := h.store.HandleExisting(r.Context(), ids.UUID(id), request)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
