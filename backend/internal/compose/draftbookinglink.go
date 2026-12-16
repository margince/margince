// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// draftBookingLink reads the booking link of the sender a draft is written as: the
// caller, or the human an agent acts for. It answers the same "is the page
// paused" question as the guest page, through the same store method.
//
// The send settings are read when a draft is written. The options that set the
// public origin and the calendar run after the drafters are built.
func (s *Server) draftBookingLink(pool *pgxpool.Pool) draftfloor.BookingLink {
	return func(ctx context.Context) string {
		calendar := draftCalendar(pool, s.send.Calendar)
		origin := SendOrigin{PublicBaseURL: s.send.PublicBaseURL, Environment: s.send.Environment}
		return readBookingLink(ctx, pool, origin, calendar, s.log)
	}
}

// bookingLinkAt is the booking link read for a role that holds its public
// origin as a value: the worker's workflows and the agent tool surface.
func bookingLinkAt(pool *pgxpool.Pool, origin SendOrigin, calendar activities.SchedulingCalendar, log *slog.Logger) draftfloor.BookingLink {
	calendar = draftCalendar(pool, calendar)
	return func(ctx context.Context) string { return readBookingLink(ctx, pool, origin, calendar, log) }
}

// draftCalendar is the configured calendar, else one that reads the stored
// grant. Only a page that is really paused leaves the link out.
func draftCalendar(pool *pgxpool.Pool, configured activities.SchedulingCalendar) activities.SchedulingCalendar { //nolint:ireturn // the configured calendar is any implementation
	if configured != nil {
		return configured
	}
	return bookingReadCalendar(pool, InstallationDB(pool))
}

// readBookingLink is the one read behind both. A failed read leaves the link
// out, so the draft asks for a time instead.
func readBookingLink(ctx context.Context, pool *pgxpool.Pool, origin SendOrigin, calendar activities.SchedulingCalendar, log *slog.Logger) string {
	host := identity.ActingHuman(ctx)
	if host.IsZero() {
		return ""
	}
	store := activities.NewStore(InstallationDB(pool)).
		WithPublicBaseURL(origin.PublicBaseURL).
		WithRuntimeEnvironment(origin.Environment).
		WithSchedulingCalendar(calendar)
	link, err := store.BookingLink(ctx, ids.From[ids.UserKind](host))
	if err != nil {
		if log == nil {
			log = slog.Default()
		}
		log.WarnContext(ctx, "the sender's booking link could not be read; the draft carries none", "err", err)
		return ""
	}
	return link
}
