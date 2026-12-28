// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// SecurityMonitoring leaves enforcement in place when an admin stops recording requests.
var SecurityMonitoring = config.DefineStored(config.Spec[bool]{
	Key: "installation.security_monitoring", Env: "MARGINCE_INSTALLATION_SECURITY_MONITORING",
	Type: config.Bool, Default: config.Some(true),
	Doc: "Record sign-ins, session addresses and browsers, and HTTP access lines. Credential changes and account locks remain active when off.",
}, config.Store{RBACObject: installationSettingsObject, AuditVerb: installationAuditVerb, SurvivesDataReset: true, MachineryApplied: true})

func securityMonitoring(ctx context.Context, tx pgx.Tx) (bool, error) {
	return config.StoredApplyTx(ctx, tx, config.Bound(ctx), SecurityMonitoring)
}

func (in InstallationPatch) monitoringWrites() ([]pendingWrite, error) {
	value, err := encodeStoredField(SecurityMonitoring, in.SecurityMonitoring)
	if err != nil {
		return nil, err
	}
	return []pendingWrite{value}, nil
}

// LogRequests reads the current setting so a change needs no restart.
func (s *InstallationSettingsStore) LogRequests(ctx context.Context) (bool, error) {
	ctx = s.asInstallation(ctx)
	if err := auth.Require(ctx, installationSettingsObject, principal.ActionRead); err != nil {
		return false, err
	}
	return config.StoredVal(ctx, s.config, SecurityMonitoring)
}

func (s *InstallationSettingsStore) installationPreferences(ctx context.Context) (bool, int, error) {
	monitoring, err := config.StoredVal(ctx, s.config, SecurityMonitoring)
	if err != nil {
		return false, 0, err
	}
	days, err := config.StoredVal(ctx, s.config, PaymentLongOverdueDays)
	return monitoring, days, err
}
