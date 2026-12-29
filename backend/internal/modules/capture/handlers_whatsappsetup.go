// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"errors"
	"log/slog"
	"net/http"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// LookupWhatsAppPhoneNumbers lists the numbers Meta shows for an account and token.
func (h ChannelHandlers) LookupWhatsAppPhoneNumbers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.composed(w, r) {
		return
	}
	var req connectorsapi.LookupWhatsAppPhoneNumbersRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	numbers, err := h.store.LookupWhatsAppNumbers(r.Context(), req.WabaId, req.AccessToken)
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	data := make([]connectorsapi.WhatsAppPhoneNumber, 0, len(numbers))
	for _, n := range numbers {
		data = append(data, wirePhoneNumber(n))
	}
	httperr.WriteJSON(w, http.StatusOK, connectorsapi.WhatsAppPhoneNumberList{Data: data})
}

// CheckWhatsAppConnectionSetup checks a connected number with Meta again.
func (h ChannelHandlers) CheckWhatsAppConnectionSetup(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if !h.composed(w, r) {
		return
	}
	_, setup, err := h.store.CheckWhatsAppSetup(r.Context(), ids.UUID(id), optional.OrEmpty(h.webhookURL(whatsappWebhookPath)))
	if err != nil {
		writeChannelErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, wireWhatsAppSetup(setup))
}

func wireWhatsAppSetup(s WhatsAppSetup) connectorsapi.WhatsAppSetupResult {
	return connectorsapi.WhatsAppSetupResult{
		SubscribedNow: s.SubscribedNow, Number: wirePhoneNumber(s.Number),
		Platform: connectorsapi.WhatsAppSetupResultPlatform(s.Platform),
	}
}

func wirePhoneNumber(n whatsapp.PhoneNumber) connectorsapi.WhatsAppPhoneNumber {
	return connectorsapi.WhatsAppPhoneNumber{
		Id: n.ID, DisplayPhoneNumber: n.DisplayPhoneNumber, VerifiedName: optional.NonEmpty(n.VerifiedName),
		CodeVerificationStatus: optional.NonEmpty(n.CodeVerificationStatus), PlatformType: optional.NonEmpty(n.PlatformType),
		IsOnBizApp: &n.IsOnBizApp, Status: optional.NonEmpty(n.Status),
	}
}

// writeWhatsAppSetupErr answers a refused setup step with its code and the
// admin's remedy. Meta's own text never reaches the client.
func writeWhatsAppSetupErr(w http.ResponseWriter, r *http.Request, err error) bool {
	refused, ok := errors.AsType[*WhatsAppSetupError](err)
	if !ok {
		return false
	}
	if refused.cause != nil {
		// GraphError's Error names only the codes; Meta's reason is its Message.
		var metaMessage string
		if graph, isGraph := errors.AsType[*whatsapp.GraphError](refused.cause); isGraph {
			metaMessage = graph.Message
		}
		slog.WarnContext(r.Context(), "whatsapp setup refused", "code", refused.Code, "err", refused.cause, "meta_message", metaMessage)
	}
	unprocessable := http.StatusUnprocessableEntity
	switch refused.Code {
	case SetupTokenRejected:
		writeSetupProblem(w, r, unprocessable, SetupTokenRejected,
			"Meta rejected the access token: it is wrong, expired or revoked. Create a new system-user token and try again.")
	case SetupAppSecretMismatch:
		writeSetupProblem(w, r, unprocessable, SetupAppSecretMismatch,
			"The app secret does not belong to the app that issued the access token. Copy the app secret of that app from the Meta App Dashboard.")
	case SetupPermissionMissing:
		writeSetupProblem(w, r, unprocessable, SetupPermissionMissing,
			"The access token lacks a permission for this account. Grant whatsapp_business_management and whatsapp_business_messaging for this WhatsApp Business Account, then try again.")
	case SetupAccountNotReadable:
		writeSetupProblem(w, r, unprocessable, SetupAccountNotReadable,
			"This access token cannot read that WhatsApp Business Account. Check the account id, and that the token belongs to the business that owns the account.")
	case SetupNumberNotInAccount:
		writeSetupProblem(w, r, unprocessable, SetupNumberNotInAccount,
			"That phone number is not in this WhatsApp Business Account for this token. Find the numbers again and pick one from the list.")
	case SetupSubscriptionUnconfirmed:
		writeSetupProblem(w, r, http.StatusBadGateway, SetupSubscriptionUnconfirmed,
			"Meta accepted the subscription but does not list it yet. Try again in a minute.")
	case SetupAccountReceivedElsewhere:
		writeSetupProblem(w, r, http.StatusConflict, SetupAccountReceivedElsewhere,
			"Another installation receives this WhatsApp Business Account's events, and only one can. Connect the number there, or pick a number of another account. Nothing was connected.")
	case SetupAccountTakenOver:
		writeSetupProblem(w, r, http.StatusConflict, SetupAccountTakenOver,
			"Another installation now receives this WhatsApp Business Account's events, so its numbers get no messages here. Decide which installation keeps it, and disconnect its numbers in the other.")
	case SetupEchoesOff:
		writeSetupProblem(w, r, unprocessable, SetupEchoesOff,
			"This number stays in the WhatsApp Business app, but the Meta app's webhook does not take the field smb_message_echoes, so replies typed in the app never reach Margince. Turn the field on in the Meta app's WhatsApp webhook settings, then check again.")
	case SetupNumberOnOwnApp:
		writeSetupProblem(w, r, http.StatusConflict, SetupNumberOnOwnApp,
			"This number was connected through another Meta app, so Connect with Meta cannot renew it and its stored credentials stay as they were. Use Replace credentials on its row instead.")
	case SetupNumberEnteredByHand:
		writeSetupProblem(w, r, http.StatusConflict, SetupNumberEnteredByHand,
			"This number was entered by hand with its own token, so Connect with Meta does not renew it: a signup's token ends on a date Meta sets. Its stored credentials stay as they were. Use Replace credentials on its row to change its token.")
	case SetupSelectionChanged:
		writeSetupProblem(w, r, http.StatusConflict, SetupSelectionChanged,
			"Another admin connected or disconnected this number after the list loaded. Pick it again from the refreshed list. Nothing was changed.")
	case SetupTwoStepPINSet:
		writeSetupProblem(w, r, unprocessable, SetupTwoStepPINSet,
			"This number already has a two-step verification PIN. Turn off two-step verification for the number in WhatsApp Manager, then connect it again. Nothing stays connected.")
	case SetupUnreachable:
		writeSetupProblem(w, r, http.StatusBadGateway, SetupUnreachable,
			"Meta could not be reached, and may keep a subscription it accepted before. Try again in a minute.")
	default:
		writeSetupProblem(w, r, unprocessable, SetupRefused,
			"Meta refused the setup request. Check the account id and the token's permissions, then try again.")
	}
	return true
}

func writeSetupProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	httperr.Write(w, r, &httperr.DetailedError{Status: status, Code: code, Detail: detail})
}

// writeZaloCheckProblem answers Check setup on a connected OA, or reports
// false for a code that is not one of its own. Each detail says what happened
// to the account Margince already holds.
func writeZaloCheckProblem(w http.ResponseWriter, r *http.Request, code string) bool {
	switch code {
	case ZaloCheckNeedsCredentials:
		writeSetupProblem(w, r, http.StatusUnprocessableEntity, ZaloCheckNeedsCredentials,
			"Zalo no longer renews this account's tokens, so it needs new credentials. Choose Replace credentials and paste a new token pair from the Zalo developer console.")
	case ZaloCheckOAMismatch:
		writeSetupProblem(w, r, http.StatusUnprocessableEntity, ZaloCheckOAMismatch,
			"Zalo renewed this account's tokens, but they open another Official Account. Choose Replace credentials and paste a token pair for this Official Account.")
	case ZaloCheckRenewalRunning:
		writeSetupProblem(w, r, http.StatusConflict, ZaloCheckRenewalRunning,
			"Margince is renewing this account's tokens right now. Check again in a minute.")
	case ZaloCheckNotRenewed:
		writeSetupProblem(w, r, http.StatusBadGateway, ZaloCheckNotRenewed,
			"Zalo did not answer or asked Margince to wait, so the tokens were not renewed. The account keeps its tokens. Check again in a few minutes.")
	case ZaloCheckOAUnread:
		writeSetupProblem(w, r, http.StatusBadGateway, ZaloCheckOAUnread,
			"Margince keeps this account's tokens, but Zalo did not say which Official Account they open. Check again in a minute.")
	case ZaloCheckUnsettled:
		writeSetupProblem(w, r, http.StatusBadGateway, ZaloCheckUnsettled,
			"Zalo renewed this account's tokens, and Margince could not confirm that it kept them. Open the page again: if the account needs attention, choose Replace credentials.")
	default:
		return false
	}
	return true
}

// writeZaloSetupErr answers a refused Zalo check with its code and the value
// the admin fixes. Only ZaloTokenSpent can follow a save that committed.
func writeZaloSetupErr(w http.ResponseWriter, r *http.Request, err error) bool {
	refused, ok := errors.AsType[*ZaloSetupError](err)
	if !ok {
		return false
	}
	if refused.cause != nil {
		slog.WarnContext(r.Context(), "zalo setup refused", "code", refused.Code, "err", refused.cause)
	}
	if writeZaloCheckProblem(w, r, refused.Code) {
		return true
	}
	unprocessable := http.StatusUnprocessableEntity
	switch refused.Code {
	case ZaloOAMismatch:
		writeSetupProblem(w, r, unprocessable, ZaloOAMismatch,
			"This token pair is not for this Official Account. Nothing was saved, but Zalo may have used up its refresh token: create a new pair in the Zalo developer console.")
	case ZaloGrantRefused:
		writeSetupProblem(w, r, unprocessable, ZaloGrantRefused,
			"Zalo refused the refresh token with this app id and app secret. Check the app secret, or create a new token pair. Nothing was saved.")
	case ZaloTokenSpent:
		writeSetupProblem(w, r, http.StatusBadGateway, ZaloTokenSpent,
			"Zalo may have used up the refresh token before the save finished, so the change may or may not be saved. Create a new token pair and try again; it is safe to repeat.")
	case ZaloUnreachable:
		writeSetupProblem(w, r, http.StatusBadGateway, ZaloUnreachable,
			"Zalo could not be reached. Nothing was saved. Try again in a minute.")
	default:
		writeSetupProblem(w, r, unprocessable, ZaloRefused,
			"Zalo refused the check. Check the values you entered, then try again. Nothing was saved.")
	}
	return true
}
