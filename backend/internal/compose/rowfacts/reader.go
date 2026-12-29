// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package rowfacts reads the names and activity on a Worklist page in one batch.
package rowfacts

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/activitywhen"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/contact360"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/clock"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Reader keeps the page's independent reads in one exchange. The host may
// come from the organizer query, so request the roster alongside it.
func Reader(pool *pgxpool.Pool, now clock.Clock) attention.RowBatch {
	return func(ctx context.Context, want attention.RowRequest) (attention.RowFacts, error) {
		return readPage(ctx, pool, now(), want)
	}
}

func readPage(ctx context.Context, pool *pgxpool.Pool, now time.Time, want attention.RowRequest) (attention.RowFacts, error) {
	var batch pgx.Batch
	out := attention.RowFacts{Labels: map[ids.UUID]string{}, Owners: map[ids.UUID]string{}, Rooms: map[ids.UUID]briefapi.WorklistMeetingRoom{}, DealCompanies: map[ids.UUID]attention.CompanyName{}}
	if err := contacts.QueueContactLabels(ctx, &batch, want.Unnamed, out.Labels); err != nil && !errors.Is(err, apperrors.ErrPermissionDenied) {
		return out, err
	}
	dealCompanies := map[ids.UUID]deals.DealCompany{}
	if err := deals.QueueDealCompanies(ctx, &batch, want.Deals, dealCompanies); err != nil && !errors.Is(err, apperrors.ErrPermissionDenied) {
		return out, err
	}
	var err error
	out.Organizers, err = activities.QueueMeetingOrganizers(ctx, &batch, want.Meetings)
	if err != nil {
		return out, err
	}
	rooms := map[ids.UUID]activities.MeetingRoom{}
	if len(want.Rooms) > 0 {
		rooms, err = activities.QueueMeetingRooms(ctx, &batch, want.Rooms)
		if err != nil {
			return out, err
		}
	}
	var roster identity.TeamRoster
	if want.Owners || len(want.Meetings) > 0 {
		if err := identity.QueueLiveTeammates(ctx, &batch, &roster); err != nil {
			return out, err
		}
	}
	finish, err := queueTouches(ctx, &batch, want, now, &out)
	if err != nil || batch.Len() == 0 {
		return out, err
	}
	err = database.ReuseGenericPlans(ctx, func(ctx context.Context) error {
		return database.WithTx(ctx, pool, func(tx pgx.Tx) error {
			if err := tx.SendBatch(ctx, &batch).Close(); err != nil {
				return err
			}
			return finish(tx)
		})
	})
	if err != nil {
		return attention.RowFacts{}, err
	}
	for _, member := range roster.Members {
		out.Owners[member.UserID] = member.DisplayName
	}
	for id, room := range rooms {
		out.Rooms[id] = room.Worklist()
	}
	for deal, company := range dealCompanies {
		out.DealCompanies[deal] = attention.CompanyName(company)
	}
	return out, nil
}

func queueTouches(ctx context.Context, batch *pgx.Batch, want attention.RowRequest, now time.Time, out *attention.RowFacts) (func(pgx.Tx) error, error) {
	contactTimes := map[ids.ContactID]contact360.LastTouch{}
	accounts := map[ids.CompanyID]company360.LastTouch{}
	var older func(pgx.Tx) error
	if len(want.Contacts) > 0 {
		var err error
		older, err = contact360.QueueLastTouches(ctx, batch, typedIDs[ids.ContactKind](want.Contacts), contactTimes)
		if err != nil && !errors.Is(err, apperrors.ErrPermissionDenied) {
			return nil, err
		}
	}
	if len(want.Companies) > 0 {
		err := company360.QueueLastTouches(ctx, batch, typedIDs[ids.CompanyKind](want.Companies), now, accounts)
		if err != nil && !errors.Is(err, apperrors.ErrPermissionDenied) {
			return nil, err
		}
	}
	return func(tx pgx.Tx) error {
		if older != nil {
			if err := older(tx); err != nil {
				return err
			}
		}
		out.Contacts = make(map[ids.UUID]attention.TouchMoments, len(contactTimes))
		out.Companies = make(map[ids.UUID]attention.TouchMoments, len(accounts))
		for id, t := range contactTimes {
			out.Contacts[id.UUID] = attention.TouchMoments{LastInbound: t.InboundAt, LastOutbound: t.OutboundAt, LastInboundPrecision: activitywhen.Stated(t.InboundPrecision), LastOutboundPrecision: activitywhen.Stated(t.OutboundPrecision)}
		}
		for id, t := range accounts {
			out.Companies[id.UUID] = attention.TouchMoments{LastInbound: t.InboundAt, LastOutbound: t.OutboundAt, LastInboundPrecision: activitywhen.Stated(t.InboundPrecision), LastOutboundPrecision: activitywhen.Stated(t.OutboundPrecision)}
		}
		return nil
	}, nil
}

func typedIDs[K ids.EntityKind](raw []ids.UUID) []ids.ID[K] {
	out := make([]ids.ID[K], 0, len(raw))
	for _, id := range raw {
		out = append(out, ids.From[K](id))
	}
	return out
}
