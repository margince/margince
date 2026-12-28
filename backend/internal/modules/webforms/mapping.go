// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	openapi_types "github.com/oapi-codegen/runtime/types"

	webformsapi "github.com/margince/margince/backend/internal/contracts/webforms"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// WireForm turns a stored form into its API shape.
func WireForm(f Form) webformsapi.WebForm {
	fieldMap := f.FieldMap
	if fieldMap == nil {
		fieldMap = map[string]string{}
	}
	origins := f.AllowedOrigins
	if origins == nil {
		origins = []string{}
	}
	var idle *[]openapi_types.UUID
	if len(f.IdleIDs) > 0 {
		idle = wireUUIDs(f.IdleIDs)
	}
	return webformsapi.WebForm{
		Id:                   openapi_types.UUID(f.ID),
		Name:                 f.Name,
		FormKey:              f.Key,
		Sender:               webformsapi.WebFormSender(f.Sender),
		AllowedOrigins:       origins,
		SecretConfigured:     f.SecretConfigured(),
		LeadOrigin:           f.LeadOrigin,
		OwnerId:              wireUUID(f.OwnerID),
		ClaimTeamId:          wireUUID(f.ClaimTeamID),
		ClaimantIds:          wireUUIDs(f.ClaimantIDs),
		IdleOwnerIds:         idle,
		HandlingAutomationId: wireUUID(f.HandlingAutomationID),
		HandlingCutoverAt:    f.HandlingCutoverAt,
		ProductId:            wireUUID(f.ProductID),
		FieldMap:             fieldMap,
		ConsentRequired:      f.ConsentRequired,
		NotifyOwner:          new(f.NotifyOwner),
		ConsentPolicyVersion: f.ConsentPolicyVersion,
		ConsentWording:       f.ConsentWording,
		PrivacyNotice:        f.PrivacyNotice,
		PrivacyNoticeUrl:     f.PrivacyNoticeURL,
		RedirectUrl:          f.RedirectURL,
		SuccessMessage:       f.SuccessMessage,
		State:                webformsapi.WebFormState(f.State),
		Version:              f.Version,
		CreatedAt:            f.CreatedAt,
		UpdatedAt:            f.UpdatedAt,
		ArchivedAt:           f.ArchivedAt,
		LastPostAt:           f.LastPostAt,
	}
}

// wireCreated is the form plus a server form's secret, which the caller sees
// this once.
func wireCreated(f Form, secret string) webformsapi.WebFormCreated {
	w := WireForm(f)
	out := webformsapi.WebFormCreated{
		Id: w.Id, Name: w.Name, FormKey: w.FormKey, Sender: w.Sender, AllowedOrigins: w.AllowedOrigins,
		HandlingAutomationId: w.HandlingAutomationId, HandlingCutoverAt: w.HandlingCutoverAt,
		SecretConfigured: w.SecretConfigured, LeadOrigin: w.LeadOrigin, OwnerId: w.OwnerId, ClaimTeamId: w.ClaimTeamId, ClaimantIds: w.ClaimantIds, ProductId: w.ProductId, FieldMap: w.FieldMap,
		ConsentRequired: w.ConsentRequired, NotifyOwner: w.NotifyOwner, ConsentPolicyVersion: w.ConsentPolicyVersion,
		ConsentWording: w.ConsentWording, PrivacyNotice: w.PrivacyNotice, PrivacyNoticeUrl: w.PrivacyNoticeUrl,
		RedirectUrl: w.RedirectUrl, SuccessMessage: w.SuccessMessage,
		State: webformsapi.WebFormCreatedState(w.State), Version: w.Version,
		CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt, ArchivedAt: w.ArchivedAt,
	}
	if secret != "" {
		out.SigningSecret = &secret
	}
	return out
}

func wireUUID(id *ids.UUID) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	v := openapi_types.UUID(*id)
	return &v
}

// wireUUIDs is never null, so a reader can tell a form that names nobody from a
// server that does not know the field.
func wireUUIDs(named []ids.UUID) *[]openapi_types.UUID {
	out := make([]openapi_types.UUID, 0, len(named))
	for _, id := range named {
		out = append(out, openapi_types.UUID(id))
	}
	return &out
}

func uuidsOf(named *[]openapi_types.UUID) *[]ids.UUID {
	if named == nil {
		return nil
	}
	out := make([]ids.UUID, 0, len(*named))
	for _, id := range *named {
		out = append(out, ids.UUID(id))
	}
	return &out
}

func uuidOf(id *openapi_types.UUID) *ids.UUID {
	if id == nil {
		return nil
	}
	v := ids.UUID(*id)
	return &v
}

// refusal states the module's own errors in the wire taxonomy. A bad field is
// a 422 naming it. A signature that did not verify is one opaque 401. A
// website not on the list is a 403, and a paused form a 410.
func refusal(err error) error {
	if bad, ok := errors.AsType[*BadInputError](err); ok {
		return httperr.Validation(bad.Field, "invalid", bad.Reason)
	}
	if refused, ok := errors.AsType[*colleagueRefusedError](err); ok {
		named := map[string]string{"name": refused.name}
		if refused.inactive {
			return httperr.Validation(refused.field, codeNotActive, refused.Error()).WithParams(named)
		}
		return httperr.Validation(refused.field, codeNoLeadRights, refused.Error()).WithParams(named)
	}
	if errors.Is(err, errTooManyClaimants) {
		return httperr.Validation(colClaimantIDs, codeTooManyClaimants, fmt.Sprintf("may name at most %d colleagues", maxClaimants)).
			WithParams(map[string]string{"limit": strconv.Itoa(maxClaimants)})
	}
	if throttled, ok := errors.AsType[*throttledError](err); ok {
		return &httperr.DetailedError{
			Status: http.StatusTooManyRequests, Code: "rate_limited", RetryAfterSeconds: throttled.wait,
			Detail: fmt.Sprintf("This form receives too many submissions right now. Wait %d seconds and send it again.", throttled.wait),
		}
	}
	switch {
	case errors.Is(err, errUnverified):
		return &httperr.DetailedError{Status: http.StatusUnauthorized, Code: "unauthorized", Detail: "the submission's signature did not verify"}
	case errors.Is(err, errForeignOrigin):
		return &httperr.DetailedError{
			Status: http.StatusForbidden, Code: "origin_not_allowed",
			Detail: "this form does not take posts from this website; add it to the form's websites in Settings",
		}
	case errors.Is(err, ErrHandlingBusy):
		return HandlingUnavailable()
	case errors.Is(err, ErrPaused):
		return &httperr.DetailedError{Status: http.StatusGone, Code: "form_paused", Detail: "this form is not taking submissions right now"}
	case errors.Is(err, errMalformedText):
		return httperr.Validation("body", "malformed_json", err.Error())
	case errors.Is(err, errUnreadable), errors.Is(err, errBodyTooLarge):
		return httperr.Validation("body", "unreadable", err.Error())
	}
	return err
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	ratelimit.SetRefusalHeaders(w.Header(), err)
	httperr.Write(w, r, refusal(err))
}
