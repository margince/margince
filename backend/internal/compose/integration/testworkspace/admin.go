// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testworkspace

import "github.com/margince/margince/backend/internal/shared/kernel/principal"

// AdminPerms excludes signal access so the harness can exercise sections hidden from an admin.
var AdminPerms = principal.Permissions{
	RoleKeys: []string{"admin"},
	Objects: map[string]principal.ObjectGrant{
		"report_definition":     {Create: true, Read: true, Update: true, Delete: true},
		"report_schedule":       {Create: true, Read: true, Update: true, Delete: true},
		"report_edition":        {Create: true, Read: true, Update: true},
		"sales_target":          {Create: true, Read: true, Update: true},
		"reporting_framework":   {Read: true, Update: true},
		"reporting_credit":      {Read: true},
		"sales_initiative":      {Create: true, Read: true, Update: true, Delete: true},
		objContact:              {Create: true, Read: true, Update: true, Delete: true},
		objCompany:              {Create: true, Read: true, Update: true, Delete: true},
		objDeal:                 {Create: true, Read: true, Update: true, Delete: true},
		"contract":              {Create: true, Read: true, Update: true, Delete: true},
		"introduction":          {Create: true, Read: true, Update: true},
		"legal_entity":          {Create: true, Read: true, Update: true, Delete: true},
		"lead":                  {Create: true, Read: true, Update: true, Delete: true},
		objActivity:             {Create: true, Read: true, Update: true, Delete: true},
		objPipeline:             {Create: true, Read: true, Update: true, Delete: true},
		"computed_field":        {Read: true},
		"offer_template":        {Create: true, Read: true, Update: true, Delete: true},
		"weekly_plan":           {Create: true, Read: true, Update: true, Delete: true},
		"fx_rate":               {Create: true, Read: true, Update: true, Delete: true},
		"ai_model_rate":         {Create: true, Read: true, Update: true, Delete: true},
		"ai_budget":             {Read: true, Update: true},
		"ai_routing":            {Read: true, Update: true},
		"ai_team_rules":         {Read: true, Update: true},
		"capture_settings":      {Create: true, Read: true, Update: true},
		objInstallationSettings: {Read: true, Update: true},
		"project":               {Create: true, Read: true, Update: true, Delete: true},
		objRelationship:         {Create: true, Read: true, Update: true, Delete: true},
		"tag":                   {Create: true, Read: true, Update: true, Delete: true},
		"list":                  {Create: true, Read: true, Update: true, Delete: true},
		"forecast":              {Create: true, Read: true, Update: true},
		"data_coverage":         {Read: true},
		"user_admin":            {Create: true, Read: true, Update: true, Delete: true},
		"role_admin":            {Create: true, Read: true, Update: true, Delete: true},
		"team_admin":            {Create: true, Read: true, Update: true},
		"privacy_request":       {Read: true, Update: true},
		"audit_log":             {Read: true},
		"job_health":            {Read: true},
		"extension_access":      {Read: true},
		"system_reset":          {Delete: true},
		"ai_diagnostics":        {Read: true},
		"consent_config":        {Create: true, Read: true, Update: true, Delete: true},
		"authentication_policy": {Read: true, Update: true},
		"oauth_application":     {Create: true, Read: true, Update: true, Delete: true},
		"agent_client":          {Create: true, Read: true, Update: true, Delete: true},
		"seat_usage":            {Read: true},
		"team_oversight":        {Read: true},
		"team_lead":             {Create: true, Read: true},
	},
	RowScope: principal.RowScopeAll,
}
