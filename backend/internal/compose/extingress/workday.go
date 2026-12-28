// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extingress

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dayrule"
	"github.com/margince/margince/backend/internal/compose/dueday"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/pkg/extension"
)

// SetNextWorkday resolves the owner’s local calendar before the unit writes its task.
func SetNextWorkday(ctx context.Context, db *database.DB, rec *extension.Record) error {
	actor, ok := principal.Actor(ctx)
	owner := UserUUID(rec.Activity.AssigneeID)
	if !ok || owner.IsZero() || actor.OnBehalfOf != owner {
		return apperrors.ErrPermissionDenied
	}
	return db.Tx(ctx, func(tx pgx.Tx) error {
		zones, err := dayrule.PersonalZones(ctx, tx, []ids.UUID{owner})
		if err != nil {
			return err
		}
		location := zones[owner]
		zone := location.String()
		if rec.Activity.Subject == "" {
			lang, err := identity.ReadingLanguageTx(ctx, tx, actor)
			if err != nil {
				return err
			}
			sender := rec.Counterparty.DisplayName
			if sender == "" {
				sender = rec.Counterparty.Email
			}
			if sender == "" {
				sender = rec.Counterparty.ChannelIdentity.ChannelUserID
			}
			switch lang {
			case textlang.German:
				rec.Activity.Subject = "Nachricht von " + sender
			case textlang.Vietnamese:
				rec.Activity.Subject = "Tin nhắn từ " + sender
			default:
				rec.Activity.Subject = "Message from " + sender
			}
		}
		day := nextWeekday(rec.Activity.OccurredAt.In(location))
		rec.Activity.DueAt, err = dueday.EndOf(ctx, tx, day.Format(time.DateOnly), zone)
		return err
	})
}

func nextWeekday(at time.Time) time.Time {
	day := at.AddDate(0, 0, 1)
	for day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
		day = day.AddDate(0, 0, 1)
	}
	return day
}
