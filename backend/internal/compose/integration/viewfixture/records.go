// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package viewfixture binds contact and company reads to one fixture clock.
package viewfixture

import (
	"time"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// FixedNow pins the clock so a decayed strength score cannot flake between
// seeding and reading.
var FixedNow = time.Date(2026, 8, 4, 12, 0, 0, 0, time.UTC)

// Ago measures the age of a record against the same clock as its reader.
func Ago(d time.Duration) time.Time { return FixedNow.Add(-d) }

// Tomorrow falls within the meeting preparation window.
var Tomorrow = FixedNow.Add(24 * time.Hour)

// TeamGrants grants every section with team scope, so row-scope clauses remain exercised.
var TeamGrants = principal.Permissions{
	RoleKeys: []string{"rep"},
	Objects: map[string]principal.ObjectGrant{
		"contact":               {Create: true, Read: true, Update: true},
		"company":               {Read: true},
		"relationship":          {Read: true},
		"activity":              {Create: true, Read: true, Update: true},
		"deal":                  {Read: true},
		"project":               {Read: true},
		"privacy_request":       {Read: true},
		"installation_settings": {Read: true},
	},
	RowScope: principal.RowScopeTeam,
}

// WithoutGrant copies the grants so a denial cannot strip access from another test.
func WithoutGrant(perms principal.Permissions, object string) principal.Permissions {
	objects := make(map[string]principal.ObjectGrant, len(perms.Objects))
	for name, grant := range perms.Objects {
		if name != object {
			objects[name] = grant
		}
	}
	perms.Objects = objects
	return perms
}

// Contact builds a contact view that shares its clock with the account.
func Contact(e *recordfixture.Env) *contact360.Service {
	return contact360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects, consent.NewStore(e.DB()),
		comms.NewStore(e.DB(), func() time.Time { return FixedNow }, activities.NewStore(e.DB())), ai.NewFeedbackStore(e.DB()), func() time.Time { return FixedNow })
}

// Company builds the account view over the same stores as the contact view.
func Company(e *recordfixture.Env, decisions *approvals.Service) *company360.Service {
	return company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects, decisions,
		func() time.Time { return FixedNow })
}
