// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"errors"
	"net/http"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// LookupWhatsAppPhoneNumbers lists the numbers Meta shows for an account and token.
func (h ChannelHandlers) LookupWhatsAppPhoneNumbers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.composed(w, r) {
		return
	}
	var req crmcontracts.LookupWhatsAppPhoneNumbersRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	numbers, err := h.store.LookupWhatsAppNumbers(r.Context(), req.WabaId, req.AccessToken)
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	data := make([]crmcontracts.WhatsAppPhoneNumber, 0, len(numbers))
	for _, n := range numbers {
		data = append(data, wirePhoneNumber(n))
	}
	httperr.WriteJSON(w, http.StatusOK, crmcontracts.WhatsAppPhoneNumberList{Data: data})
}

// CheckWhatsAppConnectionSetup checks a connected number with Meta again.
func (h ChannelHandlers) CheckWhatsAppConnectionSetup(w http.ResponseWriter, r *http.Request, id crmcontracts.Id) {
	if !h.composed(w, r) {
		return
	}
	_, setup, err := h.store.CheckWhatsAppSetup(r.Context(), ids.UUID(id))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireWhatsAppSetup(setup))
}

func wireWhatsAppSetup(s WhatsAppSetup) crmcontracts.WhatsAppSetupResult {
	return crmcontracts.WhatsAppSetupResult{SubscribedNow: s.SubscribedNow, Number: wirePhoneNumber(s.Number)}
}

func wirePhoneNumber(n whatsapp.PhoneNumber) crmcontracts.WhatsAppPhoneNumber {
	return crmcontracts.WhatsAppPhoneNumber{
		Id: n.ID, DisplayPhoneNumber: n.DisplayPhoneNumber, VerifiedName: optionalString(n.VerifiedName),
		CodeVerificationStatus: optionalString(n.CodeVerificationStatus), PlatformType: optionalString(n.PlatformType),
		Status: optionalString(n.Status),
	}
}

// writeWhatsAppSetupErr answers a refused setup step with its code and remedy.
func writeWhatsAppSetupErr(w http.ResponseWriter, r *http.Request, err error) bool {
	var setup *WhatsAppSetupError
	if !errors.As(err, &setup) {
		return false
	}
	httperr.Write(w, r, &httperr.DetailedError{Status: setup.Status, Code: setup.Code, Detail: setup.Detail})
	return true
}
