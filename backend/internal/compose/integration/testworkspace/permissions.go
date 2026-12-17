// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testworkspace

import (
	"maps"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

var RepPerms = principal.Permissions{
	RoleKeys: []string{"rep"},
	Objects: map[string]principal.ObjectGrant{
		"contact":               {Create: true, Read: true, Update: true},
		"deal":                  {Create: true, Read: true, Update: true},
		"pipeline":              {Read: true},
		"relationship":          {Create: true, Read: true, Update: true},
		"installation_settings": {Read: true},
	},
	RowScope: principal.RowScopeTeam,
}

var AccountRepPerms = principal.Permissions{
	RoleKeys: []string{"rep"},
	Objects: map[string]principal.ObjectGrant{
		"company":               {Read: true},
		"contact":               {Create: true, Read: true, Update: true},
		"deal":                  {Create: true, Read: true, Update: true},
		"activity":              {Create: true, Read: true, Update: true},
		"pipeline":              {Read: true},
		"relationship":          {Create: true, Read: true, Update: true},
		"tag":                   {Read: true},
		"list":                  {Read: true},
		"installation_settings": {Read: true},
	},
	RowScope: principal.RowScopeTeam,
}

// ActivityReadOnly takes the activity write grants out of perms, so the actor
// still sees and changes every row perms reaches and may write no activity.
func ActivityReadOnly(perms principal.Permissions) principal.Permissions {
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects["activity"] = principal.ObjectGrant{Read: true}
	return perms
}
