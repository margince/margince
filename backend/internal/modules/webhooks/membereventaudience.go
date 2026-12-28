// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

// Who receives an event that names a member and carries more than a reference.

import (
	"context"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// memberAdminEvents say what an administrator did to a member's account. They
// name entity "user" and carry more than a reference: a reason in free text, a
// role, how long a password link stays open. The API shows that to member
// administration and in the audit trail, so an owner needs one of those grants.
var memberAdminEvents = map[string]struct{}{
	"user.invited":              {},
	"user.password_link_issued": {},
	"user.mfa_removed":          {},
	"user.deactivated":          {},
	"user.reactivated":          {},
	"role.changed":              {},
}

// memberAdminReadable reports whether ctx's principal may read what
// administrators do to members, in either of the two places the API shows it.
func memberAdminReadable(ctx context.Context) (bool, error) {
	readable, err := objectReadable(ctx, "user_admin")
	if err != nil || readable {
		return readable, err
	}
	return objectReadable(ctx, "audit_log")
}

// forecastEvents name the member who acted and carry facts of the forecast, so
// an owner needs the read grant on it.
var forecastEvents = map[string]struct{}{
	"forecast.created":            {},
	"forecast.exception_resolved": {},
}

// forecastEventReadable reports whether ctx's principal may read a forecast
// event about author. A recorded call carries an amount and does not say whose
// deals it covers. So it goes to its author, or to a reader of every record.
func forecastEventReadable(ctx context.Context, eventType string, author ids.UUID) (bool, error) {
	readable, err := objectReadable(ctx, "forecast")
	if err != nil || !readable || eventType != "forecast.created" {
		return readable, err
	}
	actor, ok := principal.Actor(ctx)
	return ok && (auth.Unbounded(actor) || actor.UserID == author), nil
}
