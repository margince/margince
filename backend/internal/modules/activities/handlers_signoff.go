// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"net/http"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/signature"
)

// WithSignatureImages wires the drawing of a preview's https images. Only this
// preview uses it; the send path never does.
func (h Handlers) WithSignatureImages(images signature.PreviewImages) Handlers {
	h.signatureImages = images
	return h
}

// PreviewEmailSignOff implements POST /emails:sign-off.
//
// It answers through Store.signOff, which runs signOffAs as PrepareSend does,
// so the block a composer draws under the body is the block the send appends.
func (h Handlers) PreviewEmailSignOff(w http.ResponseWriter, r *http.Request) {
	var req activitiesapi.EmailSignOffRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// The contract requires the key; an empty string is a blank composer.
	if err := httperr.RequireSent(r, fieldBody, fieldBody+" is required"); err != nil {
		httperr.Write(w, r, err)
		return
	}
	var subject string
	if req.Subject != nil {
		subject = *req.Subject
	}
	var draft signatureDraft
	if req.Draft != nil {
		draft = signatureDraft{Template: req.Draft.Template, Title: req.Draft.Title, Phone: req.Draft.Phone, HTML: req.Draft.Html}
	}
	sign, err := h.store.previewSignOff(r.Context(), req.Body, subject, draft)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	out := activitiesapi.EmailSignOff{
		Text: sign.Text,
		Kind: activitiesapi.EmailSignOffKind(sign.Kind),
	}
	if sign.HTML != "" {
		if h.signatureImages != nil {
			sign.HTML = h.signatureImages.Inline(r.Context(), sign.HTML)
		}
		out.Html = &sign.HTML
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
