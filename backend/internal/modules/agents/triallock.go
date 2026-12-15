// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import (
	"context"
	"errors"

	"github.com/margince/margince/backend/internal/platform/licensecheck"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// WithInstallationLock refuses tool calls while the installation is locked.
// lock answers apperrors.ErrTrialEnded or apperrors.ErrLicenseLapsed when
// locked. In the read-only period a tool that only reads still answers, the
// same split the HTTP doors make. Under every other lock no tool runs.
func WithInstallationLock(lock func(context.Context) error) RegistryOption {
	return func(r *Registry) { r.installationLock = lock }
}

// refuseWhenLocked answers the lock's error for a call it stops. spec is the
// tool's registered spec, and false for a name no tool answers to, which the
// lock refuses like a write.
func (r *Registry) refuseWhenLocked(ctx context.Context, spec mcp.ToolSpec, registered bool) error {
	if r.installationLock == nil {
		return nil
	}
	err := r.installationLock(ctx)
	if _, readOnly := errors.AsType[*licensecheck.ReadOnlyPeriod](err); readOnly && registered && spec.ReadOnly() {
		return nil
	}
	return err
}
