// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testworkspace

import (
	"maps"

	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	roleRep                 = "rep"
	objContact              = "contact"
	objCompany              = "company"
	objDeal                 = "deal"
	objActivity             = "activity"
	objPipeline             = "pipeline"
	objRelationship         = "relationship"
	objInstallationSettings = "installation_settings"
)

// RepPerms limits record access to the representative’s team.
var RepPerms = principal.Permissions{
	RoleKeys: []string{roleRep},
	Objects: map[string]principal.ObjectGrant{
		objContact:              {Create: true, Read: true, Update: true},
		objDeal:                 {Create: true, Read: true, Update: true},
		objPipeline:             {Read: true},
		objRelationship:         {Create: true, Read: true, Update: true},
		objInstallationSettings: {Read: true},
	},
	RowScope: principal.RowScopeTeam,
}

// AccountRepPerms adds account reads without granting signal access.
var AccountRepPerms = principal.Permissions{
	RoleKeys: []string{roleRep},
	Objects: map[string]principal.ObjectGrant{
		objCompany:              {Read: true},
		objContact:              {Create: true, Read: true, Update: true},
		objDeal:                 {Create: true, Read: true, Update: true},
		objActivity:             {Create: true, Read: true, Update: true},
		objPipeline:             {Read: true},
		objRelationship:         {Create: true, Read: true, Update: true},
		"tag":                   {Read: true},
		"list":                  {Read: true},
		objInstallationSettings: {Read: true},
	},
	RowScope: principal.RowScopeTeam,
}

// ActivityReadOnly takes the activity write grants out of perms, so the actor
// still sees and changes every row perms reaches and may write no activity.
func ActivityReadOnly(perms principal.Permissions) principal.Permissions {
	perms.Objects = maps.Clone(perms.Objects)
	perms.Objects[objActivity] = principal.ObjectGrant{Read: true}
	return perms
}
