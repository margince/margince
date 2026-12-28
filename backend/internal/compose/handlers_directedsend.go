// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The door a designated human sends a refused message through.
//
// Thin transport. Every rule lives behind it: consent owns who may decide and
// what a decision must say, activities owns the send, and directedsend.go holds
// the order between them. This decodes, calls, and writes what came back.
//
// AT THIS LAYER because the operation spans two modules that may not import
// each other. A consent handler could record the decision and would have no way
// to send; an activities handler could send and would have no way to know
// anybody had decided.

import (
	"net/http"

	"github.com/margince/margince/backend/internal/compose/bounceresend"
	"github.com/margince/margince/backend/internal/compose/sendlater"
	"github.com/margince/margince/backend/internal/compose/sendmetrics"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	communicationapi "github.com/margince/margince/backend/internal/contracts/communication"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// directedSendHandlers is the transport for a recorded decision being carried
// out.
type directedSendHandlers struct {
	// directed is nil in a composition with no send path wired, and then this
	// route answers not-implemented like every other unwired surface rather
	// than panicking on a message nobody can send.
	directed *directedSendService
	bounceresend.Handlers
}

func (h directedSendHandlers) CorrectCommunicationWording(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if h.directed == nil {
		httperr.NotImplemented(w, r, "CorrectCommunicationWording")
		return
	}
	var body communicationapi.CorrectCommunicationWordingRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	version, err := h.directed.CorrectWording(r.Context(), ids.UUID(id), commsauthz.WordingCorrection{
		Subject: body.Subject, Body: body.Body, HTMLBody: body.HtmlBody,
		ExpectedWording: body.ExpectedWording, Version: body.Version, MeaningUnchanged: body.MeaningUnchanged,
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, communicationapi.WordingCorrectionResult{Version: version})
}

// DirectCommunicationSend records the decision and sends the message it was
// about.
func (h directedSendHandlers) DirectCommunicationSend(
	w http.ResponseWriter, r *http.Request, id commonapi.Id, _ communicationapi.DirectCommunicationSendParams,
) {
	if h.directed == nil {
		httperr.NotImplemented(w, r, "DirectCommunicationSend")
		return
	}
	var body communicationapi.DirectCommunicationSendRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	in := sendlater.DecisionOf(body)
	if h.directed.later.Serve(w, r, ids.UUID(id), in, body) {
		return
	}
	sent, err := h.directed.DirectAndSend(r.Context(), ids.UUID(id), in)
	sendmetrics.ObserveSendAnyway(r.Context(), err)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusCreated, sent)
}
