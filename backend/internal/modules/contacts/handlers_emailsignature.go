// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The caller's own sign-off, over HTTP. Both operations resolve the subject
// from the session rather than a path parameter, which is what makes "always
// your own, never anybody else's" a property of the surface rather than a rule
// somebody has to remember to check.

import (
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

// GetMyEmailSignature implements GET /me/email-signature.
func (h Handlers) GetMyEmailSignature(w http.ResponseWriter, r *http.Request) {
	signature, err := h.store.GetMyEmailSignature(r.Context())
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, emailSignatureWire(signature))
}

// SaveMyEmailSignature implements PUT /me/email-signature.
func (h Handlers) SaveMyEmailSignature(w http.ResponseWriter, r *http.Request) {
	var body contactsapi.SaveEmailSignatureRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	// Empty text clears the signature; a missing or null body is a client that
	// forgot the field, and must not clear it.
	for _, err := range []error{
		httperr.RequireSent(r, "body", "body is required: send the signature, or empty text to clear it"),
		httperr.RefuseNull(r, "body"),
		httperr.RefuseNull(r, "html"),
	} {
		if err != nil {
			writeStoreErr(w, r, err)
			return
		}
	}
	signature, err := h.store.SaveMyEmailSignature(r.Context(), SaveSignatureInput{Body: body.Body, Title: body.Title, Phone: body.Phone, HTML: body.Html})
	if err != nil {
		// No branch for SignatureTooLongError: it implements
		// apperrors.FieldFault, so every surface renders the same 422 from the
		// error itself rather than from a transport that has to remember.
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, emailSignatureWire(signature))
}

func emailSignatureWire(signature EmailSignature) commonapi.EmailSignature {
	return commonapi.EmailSignature{
		Body:           signature.Body,
		Html:           signature.HTML,
		Title:          signature.Title,
		Phone:          signature.Phone,
		TemplateActive: signature.TemplateActive,
		UpdatedAt:      signature.UpdatedAt,
	}
}
