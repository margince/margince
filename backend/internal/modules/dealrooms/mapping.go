// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealrooms

import (
	"slices"
	"strings"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// CreateRoomInput opens a room on a deal.
type CreateRoomInput struct {
	DealID         ids.DealID
	Title          string
	WelcomeMessage *string
	StewardUserID  *ids.UserID
	ExpiresAt      *time.Time
	Source         string
	SourceRoomID   *ids.DealRoomID
	// WelcomeCleared is a welcome sent as null; a copy then takes none.
	WelcomeCleared bool
}

// createInput maps the create request onto the store's input, refusing what the
// store should never have to re-check. cleared names the fields sent as null.
func createInput(req dealsapi.CreateDealRoomRequest, cleared []string) (CreateRoomInput, error) {
	if err := httperr.RequireBodyID("deal_id", ids.UUID(req.DealId)); err != nil {
		return CreateRoomInput{}, err
	}
	title := ""
	if req.Title != nil && strings.TrimSpace(*req.Title) != "" {
		title = *req.Title
	}
	if title == "" && req.SourceRoomId == nil {
		return CreateRoomInput{}, &fieldError{field: columnTitle, code: codeRequired, msg: "title is required"}
	}
	if err := httperr.RequireWithin(columnTitle, title, values.TextLabelCharacters); err != nil {
		return CreateRoomInput{}, err
	}
	source, err := httperr.RequireNonBlank("source", req.Source)
	if err != nil {
		return CreateRoomInput{}, err
	}
	req.Source = source
	if err := provenance.RefuseSource(req.Source); err != nil {
		return CreateRoomInput{}, err
	}
	in := CreateRoomInput{
		DealID:         ids.From[ids.DealKind](ids.UUID(req.DealId)),
		Title:          title,
		WelcomeMessage: req.WelcomeMessage,
		ExpiresAt:      req.ExpiresAt,
		Source:         req.Source,
		WelcomeCleared: slices.Contains(cleared, "welcome_message"),
	}
	if req.SourceRoomId != nil {
		if err := httperr.RequireBodyID("source_room_id", ids.UUID(*req.SourceRoomId)); err != nil {
			return CreateRoomInput{}, err
		}
		source := ids.From[ids.DealRoomKind](ids.UUID(*req.SourceRoomId))
		in.SourceRoomID = &source
	}
	if req.StewardUserId != nil {
		u := ids.From[ids.UserKind](ids.UUID(*req.StewardUserId))
		in.StewardUserID = &u
	}
	return in, nil
}

// updateInput maps the patch request. The double pointers carry the difference
// between "leave this alone" (outer nil) and "clear it" (inner nil), which a
// single pointer cannot express and which matters for every nullable column
// here — a steward and an expiry are both legitimately set back to nothing.
// updateInput maps the request onto the store's three-state fields.
//
// The store already tells absent from null through a double pointer. The outer
// one says the caller named the field, the inner carries the value.
//
// Only the mapping was missing the null case, so a cleared field arrived as a
// nil request pointer and read as "leave it alone".
func updateInput(req dealsapi.UpdateDealRoomRequest, cleared []string, ifVersion *int64) (UpdateRoomInput, error) {
	if req.Title != nil {
		if err := httperr.RequireWithin(columnTitle, *req.Title, values.TextLabelCharacters); err != nil {
			return UpdateRoomInput{}, err
		}
	}
	in := UpdateRoomInput{Title: req.Title, IfVersion: ifVersion}
	if req.WelcomeMessage != nil {
		in.WelcomeMessage = &req.WelcomeMessage
	}
	if slices.Contains(cleared, "welcome_message") {
		var none *string
		in.WelcomeMessage = &none
	}
	if req.StewardUserId != nil {
		u := ids.From[ids.UserKind](ids.UUID(*req.StewardUserId))
		p := &u
		in.StewardUserID = &p
	}
	if slices.Contains(cleared, "steward_user_id") {
		var none *ids.UserID
		in.StewardUserID = &none
	}
	return in, nil
}

// inviteInput maps the invite request, defaulting the capability to the least
// that lets somebody read the room.
func inviteInput(req dealsapi.InviteDealRoomParticipantRequest) (InviteInput, error) {
	source, err := httperr.RequireNonBlank("source", req.Source)
	if err != nil {
		return InviteInput{}, err
	}
	req.Source = source
	if err := provenance.RefuseSource(req.Source); err != nil {
		return InviteInput{}, err
	}
	// Validated HERE rather than trusted from the binding: openapi_types.Email
	// is a bare string alias with no unmarshal check, so a malformed address
	// would otherwise take the one live seat its room allows for that address,
	// fail every send, and — once somebody has signed in — become uncorrectable.
	// The identity module validates its own credential-bearing invite the same
	// way and for the same reason.
	email, err := values.ParseEmail(string(req.Email))
	if err != nil {
		return InviteInput{}, err
	}
	if err := refuseOverlongName(req.FullName); err != nil {
		return InviteInput{}, err
	}
	in := InviteInput{
		FullName:   req.FullName,
		Email:      email.String(),
		Capability: capabilityView,
		Source:     req.Source,
	}
	if req.Capability != nil {
		if err := refuseUnknownCapability(*req.Capability); err != nil {
			return InviteInput{}, err
		}
		in.Capability = *req.Capability
	}
	return in, nil
}

// participantUpdateInput maps the correction request. Validation of the
// capability happens in the store rather than here, because an omitted field and
// an invalid one are different answers and only the store sees which arrived.
func participantUpdateInput(req dealsapi.UpdateDealRoomParticipantRequest) (UpdateParticipantInput, error) {
	in := UpdateParticipantInput{
		FullName:   req.FullName,
		Capability: req.Capability,
	}
	if req.FullName != nil {
		if err := refuseOverlongName(*req.FullName); err != nil {
			return UpdateParticipantInput{}, err
		}
	}
	if req.Email != nil {
		// A correction is exactly where a malformed address does the most harm,
		// so it takes the same validator the invite does.
		email, err := values.ParseEmail(string(*req.Email))
		if err != nil {
			return UpdateParticipantInput{}, err
		}
		normalized := email.String()
		in.Email = &normalized
	}
	return in, nil
}

// nameLimit bounds a participant's display name, matching what the member
// invite allows. Unbounded, it is a row somebody else has to read.
const nameLimit = 255

func refuseOverlongName(name string) error {
	if strings.TrimSpace(name) == "" {
		return &fieldError{field: "full_name", code: codeRequired, msg: "full_name is required"}
	}
	if len([]rune(name)) > nameLimit {
		return &fieldError{
			field: "full_name",
			code:  codeTooLong,
			max:   nameLimit,
			msg:   "full_name is longer than 255 characters",
		}
	}
	return nil
}

// The capabilities a participant may hold, spelled here because the contract
// carries them as a plain string — an inline enum would generate package-scope
// Go constants named View and Comment in the shared contracts package and
// silently rename any other schema declaring the same values.
const (
	capabilityView    = "view"
	capabilityComment = "comment"
)

// refuseUnknownCapability names the closed set rather than letting the schema
// CHECK answer: a constraint violation surfaces as a 500 with a table name in
// it, and the caller learns nothing about which values are legal.
func refuseUnknownCapability(capability string) error {
	switch capability {
	case capabilityView, capabilityComment:
		return nil
	}
	return &fieldError{
		field: fieldCapability,
		code:  "unknown_capability",
		msg:   "capability must be view or comment",
	}
}

// listInput maps the list query parameters.
func listInput(params dealsapi.ListDealRoomsParams) ListRoomsInput {
	in := ListRoomsInput{
		Limit:  limitArg(params.Limit),
		Cursor: cursorArg(params.Cursor),
		Sort:   params.Sort,
	}
	if params.IncludeArchived != nil {
		in.IncludeArchived = bool(*params.IncludeArchived)
	}
	if params.DealId != nil {
		d := ids.From[ids.DealKind](ids.UUID(*params.DealId))
		in.DealID = &d
	}
	if params.State != nil {
		s := string(*params.State)
		in.State = &s
	}
	if params.ParticipantEmail != nil {
		email := correspondence.Fold(string(*params.ParticipantEmail))
		in.ParticipantEmail = &email
	}
	return in
}

func limitArg(l *commonapi.Limit) *int {
	if l == nil {
		return nil
	}
	v := int(*l)
	return &v
}

func cursorArg(c *commonapi.Cursor) *string {
	if c == nil {
		return nil
	}
	v := string(*c)
	return &v
}

func pageInfo(p storekit.Page) commonapi.PageInfo {
	out := commonapi.PageInfo{HasMore: p.HasMore}
	if p.NextCursor != "" {
		out.NextCursor = &p.NextCursor
	}
	return out
}
