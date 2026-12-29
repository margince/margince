// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
)

// SaveMyGreetingName implements PUT /me/greeting-name.
//
// Human-only and self-scoped inside the service, like SaveMyDisplayName. An
// over-long name is a 422 through InvalidGreetingNameError's FieldFault.
func (h Handlers) SaveMyGreetingName(w http.ResponseWriter, r *http.Request) {
	var body identityapi.SaveMyGreetingNameRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	if err := httperr.RequireSent(r, greetingNameField, "send greeting_name: a name, or null to clear it"); err != nil {
		httperr.Write(w, r, err)
		return
	}
	seat, err := h.svc.SaveMyGreetingName(r.Context(), body.GreetingName)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, SeatUser(seat))
}

// SeatUser answers a write to the caller's own seat with the seat as it now
// stands. One mapping for every self-service save, so none of them drops
// a field the others send.
func SeatUser(seat Seat) identityapi.User {
	return identityapi.User{
		Id:           openapi_types.UUID(seat.UserID.UUID),
		Email:        openapi_types.Email(seat.Email),
		DisplayName:  seat.DisplayName,
		AvatarUrl:    AvatarURL(seat.UserID.UUID, seat.AvatarKey),
		GreetingName: seat.GreetingName,
		Status:       "active",
		Locale:       contractLocale(seat.Locale),
		// Absent when never stated: the client falls back to the browser's zone only then.
		Timezone: optional.NonEmpty(seat.Timezone),
		// The flag rides only with the zone it describes.
		TimezoneChosen: timezoneChosenFlag(seat.Timezone, seat.TimezoneChosen),
		TimezoneSetBy:  seat.TimezoneSetBy,
	}
}

// timezoneChosenFlag is nil when no zone is sent, so the flag never describes
// a zone the answer does not carry.
func timezoneChosenFlag(zone string, chosen bool) *bool {
	if zone == "" {
		return nil
	}
	return &chosen
}
