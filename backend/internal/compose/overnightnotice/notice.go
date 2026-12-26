// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package overnightnotice tells a member that something they turned on is no
// longer prepared for them: their Morning brief, or their priorities on Home.
package overnightnotice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// words begins every sentence of this notice.
const words = "notice.overnight_stopped."

// Teller writes one notice for each stop. Specs are the agents this
// installation runs, so a member is never told of work that is switched off
// for everybody. StageMail queues the mail of one written notice.
type Teller struct {
	DB        *database.DB
	Specs     []string
	StageMail func(ctx context.Context, tx pgx.Tx, notice ids.UUID) error
}

// Tell tells each member whose working day has begun since something of theirs
// stopped. One member's failure does not keep the others from hearing.
func (t Teller) Tell(ctx context.Context, now time.Time) error {
	members, err := runner.NewStore(t.DB).MembersWithUntoldStops(ctx, t.Specs)
	if err != nil {
		return err
	}
	var failures []error
	for _, member := range members {
		if err := t.DB.Tx(ctx, func(tx pgx.Tx) error { return t.tellMember(ctx, tx, now, member) }); err != nil {
			failures = append(failures, fmt.Errorf("telling member %s what stopped: %w", member, err))
		}
	}
	return errors.Join(failures...)
}

func (t Teller) tellMember(ctx context.Context, tx pgx.Tx, now time.Time, member ids.UserID) error {
	hours, _, err := identity.WorkingHoursOf(ctx, tx, member)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil // somebody who has left hears nothing
	}
	if err != nil {
		return err
	}
	zone, err := hours.Location()
	if err != nil {
		return err
	}
	if err := identity.HoldMember(ctx, tx, member); err != nil {
		return err
	}
	stopped, err := runner.StoppedGrantsTx(ctx, tx, member, t.Specs)
	if err != nil {
		return err
	}
	stopped = slices.DeleteFunc(stopped, func(s runner.StoppedGrant) bool { return s.Told })
	if len(stopped) == 0 || !dayBegan(now.In(zone), hours, stopped[len(stopped)-1].At) {
		return nil
	}
	notice, fresh, err := notices.NewStore(t.DB).CreateTxNew(ctx, tx, line(member, stopped, zone))
	if err != nil {
		return err
	}
	if fresh {
		delivery, err := notices.DeliveryFor(ctx, tx, member, notices.ClassOvernight)
		if err != nil {
			return err
		}
		if delivery == notices.DeliveryEmail {
			if err := t.StageMail(ctx, tx, notice); err != nil {
				return err
			}
		}
	}
	return runner.StopToldTx(ctx, tx, member, t.Specs)
}

// dayBegan says now is inside the working hours of a day that began after the
// last stop. A member hears in the morning, not in the middle of their night.
func dayBegan(now time.Time, hours identity.WorkingHours, stopped time.Time) bool {
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	minute := now.Hour()*60 + now.Minute()
	if !hours.Works(weekday) || minute < hours.StartMinute || minute >= hours.EndMinute {
		return false
	}
	began := time.Date(now.Year(), now.Month(), now.Day(), hours.StartMinute/60, hours.StartMinute%60, 0, 0, now.Location())
	return stopped.Before(began)
}

// line is one notice for everything that stopped, dated by the first stop.
func line(member ids.UserID, stopped []runner.StoppedGrant, zone *time.Location) notices.NewNotice {
	what := "brief"
	home := func(s runner.StoppedGrant) bool { return s.Spec == runner.HomeReviewSpec().Name }
	if slices.ContainsFunc(stopped, home) {
		what = "home"
		if slices.ContainsFunc(stopped, func(s runner.StoppedGrant) bool { return !home(s) }) {
			what = "both"
		}
	}
	first := stopped[0]
	headline := systemtext.Sentence(words + what)
	body := systemtext.Sequence(
		systemtext.Sentence(words+what+"_since", systemtext.Date(first.At.In(zone).Format(time.DateOnly))),
		systemtext.Sentence(words+first.Why),
	)
	return notices.NewNotice{
		Recipient:  member,
		Kind:       notices.KindOvernightStopped,
		Subject:    systemtext.Canonical(headline, textlang.English),
		Body:       systemtext.Canonical(body, textlang.English),
		SystemText: &systemtext.Message{Version: 1, Subject: headline, Body: body},
		DedupeKey:  notices.OvernightStoppedKey(strconv.FormatInt(stopped[len(stopped)-1].At.UnixMicro(), 10)),
	}
}

// StandsTx says whether something of the member's is stopped.
func StandsTx(ctx context.Context, tx pgx.Tx, member ids.UserID, specs []string) (bool, error) {
	if err := identity.HoldMember(ctx, tx, member); err != nil {
		return false, err
	}
	stopped, err := runner.StoppedGrantsTx(ctx, tx, member, specs)
	return len(stopped) > 0, err
}

// SettleTx counts the notice as read once nothing of the member's is stopped.
func SettleTx(ctx context.Context, tx pgx.Tx, member ids.UserID, specs []string) error {
	stands, err := StandsTx(ctx, tx, member, specs)
	if err != nil || stands {
		return err
	}
	return notices.NewStore(nil).ReadOvernightStopped(ctx, tx, member)
}

// WriteMail is the body of the notice's email, in the reader's language.
func WriteMail(body *emailview.Content, notice notices.Notice, base string, copy mailcopy.Copy) {
	body.Paragraph(notice.InLanguage(textlang.Lang(copy.Language)).Body)
	body.Paragraph(copy.OvernightStoppedStart)
	body.Action(copy.OvernightStoppedOpen, mailcopy.Destination(base, mailcopy.BriefMorningFragment))
}
