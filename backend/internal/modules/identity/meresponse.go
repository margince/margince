// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// What /me says about the caller, and the three mappings that render it.
//
// Split out of handlers.go, which had grown to hold both the HTTP verbs and the
// projection they answer with. The verbs are about a request — cookies,
// statuses, which capability a caller may ask for; this is about one struct's
// shape on the wire, and a reader asking either question was reading past the
// other.

import (
	"context"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TeamWeekOf answers which teams' frozen weeks the caller may open, on the
// predicate the week is served on. /me and /worklist both carry it, so a screen
// that needs only this answer never assembles the day to read it.
func TeamWeekOf(ctx context.Context) commonapi.TeamWeekReach {
	switch auth.TeamWeekReachOf(ctx) {
	case auth.ReachesEveryTeam:
		return commonapi.TeamWeekReachEveryTeam
	case auth.ReachesTeamsLed:
		return commonapi.TeamWeekReachTeamsLed
	default:
		return commonapi.TeamWeekReachNone
	}
}

// meResponse renders /me for one principal. It is a method rather than a
// function because every posture it reports beyond the identity itself — the
// deployment posture, whether this caller may issue set-password links — is
// wiring the composition root injected onto Handlers, so passing them
// alongside would be a row of anonymous booleans at each call site.
func (h Handlers) meResponse(ctx context.Context, id Identity) identityapi.MeResponse {
	adminPasswordLink := h.canIssuePasswordLink(ctx, id)
	confirmRequests := h.canRequestConfirmation(ctx, id)
	readerContext := actorCtx(ctx, id)
	readerRendering := h.readerRenderingAvailable && auth.RequireHuman(readerContext) == nil && auth.Require(readerContext, "activity", principal.ActionRead) == nil
	reportingAvailable := h.coreFeatures.Enabled(commonapi.CoreFeatureAnalytics)
	disabledFeatures := h.coreFeatures.Disabled()
	roles := id.Roles
	if roles == nil {
		roles = []string{}
	}
	teams := make([]openapi_types.UUID, len(id.Teams))
	for i, t := range id.Teams {
		teams[i] = openapi_types.UUID(t.UUID)
	}
	lock := h.lockForMe(ctx)
	return identityapi.MeResponse{
		User: identityapi.User{
			Id:           openapi_types.UUID(id.UserID.UUID),
			Email:        openapi_types.Email(id.Email),
			DisplayName:  id.DisplayName,
			AvatarUrl:    AvatarURL(id.UserID.UUID, id.AvatarKey),
			GreetingName: id.GreetingName,
			Status:       "active",
			Locale:       contractLocale(id.Locale),
			// The round trip was built at both ends and severed here. Signup
			// captures the browser's zone, ParseTimezone validates it, and the
			// row stores it — and this response then dropped it, so nothing
			// downstream could localize an instant to the reader reading it.
			// The twelve hard-coded "Europe/Berlin" literals on the frontend
			// are what a caller does when no correct answer is served.
			// margince/margince#26.
			Timezone:       optionalString(id.Timezone),
			TimezoneChosen: timezoneChosenFlag(id.Timezone, id.TimezoneChosen),
			TimezoneSetBy:  id.TimezoneSetBy,
		},
		Roles:                      roles,
		Teams:                      teams,
		TeamWeek:                   new(TeamWeekOf(actorCtx(ctx, id))),
		WorkspaceName:              id.WorkspaceName,
		NonProduction:              h.nonProduction,
		DataResetAvailable:         &h.dataResetAvailable,
		AdminPasswordLink:          adminPasswordLink,
		ConfirmRequestsSendable:    &confirmRequests,
		ReaderRenderingAvailable:   &readerRendering,
		SignedInWithProvider:       &id.SignedInWithProvider,
		HomeReviewDefaultAvailable: new(lock.trialEnded == nil && lock.licenseLapsed == nil && h.homeDefaultAvailable(readerContext, id)),
		TrialEnded:                 lock.trialEnded,
		LicenseLapsed:              lock.licenseLapsed,
		LicenseReadOnlyUntil:       lock.readOnlyUntil,
		Authorization: &identityapi.Authorization{
			SeatType: contractSeatType(id.SeatType),
			Objects:  contractObjectGrants(id.Permissions.Objects),
			RowScope: contractRowScope(id.Permissions.RowScope),
		},
		SettingsAvailability: &identityapi.SettingsAvailability{
			DisabledFeatures: &disabledFeatures,
			CompanyContext:   h.companyContextAvailable,
			EmbeddingReindex: h.EmbedReindexAvailable(),
			Lists:            &h.listsAvailable,
			Reporting:        &reportingAvailable,
			VatRegister:      &h.vatRegisterAvailable,
		},
	}
}

// heldRoleNames names each of the caller's live roles by key. Nil when the
// caller holds none, so /me omits it.
func (s *Service) heldRoleNames(ctx context.Context, held []string) (*map[string]string, error) {
	if len(held) == 0 {
		return nil, nil //nolint:nilnil // no role to name, which /me says by omitting it
	}
	live, err := s.liveRoleNames(ctx)
	if err != nil {
		return nil, err
	}
	names := namesOfRoles(live, held)
	return &names, nil
}

// liveRoleNames is the name an admin gave each live role, keyed by role key.
// It skips the role directory's own gate: a name is shown only beside a role
// key the reader was already allowed to see.
func (s *Service) liveRoleNames(ctx context.Context) (map[string]string, error) {
	names := map[string]string{}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		live, err := liveRolesTx(ctx, tx)
		for _, r := range live {
			names[r.key] = r.name
		}
		return err
	})
	return names, err
}

// namesOfRoles picks from live the name of each held role. A held key that
// names no live role is left out, and a client shows it by its key.
func namesOfRoles(live map[string]string, held []string) map[string]string {
	names := make(map[string]string, len(held))
	for _, key := range held {
		if name, ok := live[key]; ok {
			names[key] = name
		}
	}
	return names
}

// optionalString omits an empty value rather than sending it.
//
// The zone is `omitempty` in the contract, and absent has to stay
// distinguishable from chosen: UTC is a zone somebody can pick, so a seat that
// never stated one must not arrive as "UTC" — the client falls back to the
// browser only when the field is absent, and a default sent as a value takes
// that decision away from it.
func optionalString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// contractSeatType maps the stored seat onto the contract enum through the
// kernel's own predicate rather than a cast. Two properties follow that a cast
// would not give: the response can only ever carry a value the enum declares,
// and a seat the kernel does not recognize reports the ceiling that denies
// instead of the one that admits.
func contractSeatType(seat string) identityapi.AuthorizationSeatType {
	if principal.SeatType(seat).CanMutate() {
		return identityapi.AuthorizationSeatTypeFull
	}
	return identityapi.AuthorizationSeatTypeRead
}

// contractRowScope maps the merged row scope onto the contract enum, failing
// closed on anything it does not recognize.
//
// The zero value is the reason this is a function. principal.RowScope is a
// string, and a principal whose scope never got resolved carries "" — which a
// cast would put on the wire as an empty enum value the client reads as absent.
// Absent is the client's cue to assume `own`, so the two agree in the end; but
// they agree by accident, through a value the contract does not declare, and the
// next reader has no way to tell an unresolved scope from a deliberate one. Any
// unrecognized value therefore becomes `own` HERE, so what the server sends is
// always a value the enum names.
func contractRowScope(scope principal.RowScope) identityapi.AuthorizationRowScope {
	switch scope {
	case principal.RowScopeAll:
		return identityapi.AuthorizationRowScopeAll
	case principal.RowScopeTeam:
		return identityapi.AuthorizationRowScopeTeam
	default:
		return identityapi.AuthorizationRowScopeOwn
	}
}

// accessPreviewRowScope is contractRowScope for the access-preview enum, which
// oapi-codegen renders as a separate Go type over the same three values.
//
// The two spellings are the reason this is a second function rather than a
// second cast: the preview used to cast, so a principal whose scope never
// resolved previewed as an empty enum value the contract does not declare. One
// column, one mapping, and both readers narrow the same way.
func accessPreviewRowScope(scope principal.RowScope) identityapi.AccessPreviewRowScope {
	switch contractRowScope(scope) {
	case identityapi.AuthorizationRowScopeAll:
		return identityapi.AccessPreviewRowScopeAll
	case identityapi.AuthorizationRowScopeTeam:
		return identityapi.AccessPreviewRowScopeTeam
	default:
		return identityapi.AccessPreviewRowScopeOwn
	}
}

// contractObjectGrants maps the merged permissions onto the wire shape.
//
// The field-by-field mapping is deliberate: principal.ObjectGrant carries no
// JSON tags, so handing it to the encoder would emit Create/Read/Update/Delete
// and every client check — which asks for the lowercase names the contract
// declares — would read absent and silently deny. That failure looks exactly
// like a correctly withheld permission, so it is worth the explicit copy.
func contractObjectGrants(objects map[string]principal.ObjectGrant) map[string]identityapi.RbacObjectGrant {
	grants := make(map[string]identityapi.RbacObjectGrant, len(objects))
	for object, grant := range objects {
		grants[object] = identityapi.RbacObjectGrant{
			Create: grant.Create,
			Read:   grant.Read,
			Update: grant.Update,
			Delete: grant.Delete,
		}
	}
	return grants
}
