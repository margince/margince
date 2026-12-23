// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// The sentences that say why the reader of a reminder gets it. A reminder with
// none of them went to the lead's owner.
const (
	nobodyHasIt       = "notice.lead_sla.nobody"
	nobodyHasItBackup = "notice.lead_sla.nobody_backup"
	ownerLeftBackup   = "notice.lead_sla.backup"
)

// Overdue is a lead whose first reply is late.
type Overdue struct {
	Lead ids.UUID
	// Key names the reminder, so a second delivery adds nothing.
	Key           string
	Deadline, Now time.Time
}

func (o Overdue) target() notices.Target { return notices.Target{Type: leadType, ID: o.Lead} }

// Owner is who has the lead now. False means the lead is closed.
func (a *Announcer) Owner(ctx context.Context, late Overdue) (owner *ids.UUID, open bool, err error) {
	owner, err = recordOwner(ctx, a.db, late.target())
	if recordGone(err) {
		return nil, false, nil
	}
	return owner, err == nil, err
}

// RemindTeam tells the team that hands out a lead nobody has, and the backup at
// the same moment. False means no team hands it out, or nobody could be told.
func (a *Announcer) RemindTeam(ctx context.Context, late Overdue, backup *ids.UUID) (bool, error) {
	arrived, found, err := a.newestPost(ctx, late.target())
	if err != nil || !found || arrived.form == nil || arrived.form.ClaimTeam() == nil {
		return false, err
	}
	team, err := a.forms.Claimants(ctx, *arrived.form.ClaimTeam())
	if err != nil || len(team) == 0 {
		return false, err
	}
	var reached bool
	for _, member := range team {
		told, err := a.remind(ctx, late, member, nobodyHasIt)
		if err != nil {
			return false, err
		}
		reached = reached || told
	}
	if backup == nil || slices.Contains(team, *backup) {
		return reached, nil
	}
	told, err := a.remind(ctx, late, *backup, nobodyHasItBackup)
	return reached || told, err
}

// RemindOne tells the one colleague who answers for a lead: its owner, or the
// backup of a lead nobody has or whose owner has left.
func (a *Announcer) RemindOne(ctx context.Context, late Overdue, owner *ids.UUID, answers ids.UUID) error {
	why := ownerLeftBackup
	switch {
	case owner == nil:
		why = nobodyHasItBackup
	case *owner == answers:
		why = ""
	}
	_, err := a.remind(ctx, late, answers, why)
	return err
}

// remind writes one colleague's reminder and its email, unless their own access
// hides the lead. It says whether they have it, also from an earlier delivery.
func (a *Announcer) remind(ctx context.Context, late Overdue, recipient ids.UUID, why string) (bool, error) {
	seat, live, err := a.seat(ctx, recipient)
	if err != nil || !live {
		return false, err
	}
	lead, err := contacts.NewStore(a.db).GetLead(seat, ids.From[ids.LeadKind](late.Lead), storekit.LiveOnly)
	if hiddenFromSeat(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	body := dueSentence(a.local(seat, late.Deadline), a.local(seat, late.Now))
	if why != "" {
		body = systemtext.Sequence(body, systemtext.Sentence(why))
	}
	err = a.db.Tx(ctx, func(tx pgx.Tx) error {
		line, err := reminder(ctx, tx, late.target(), ids.From[ids.UserKind](recipient), late.Key, waitingHeadline(lead), body)
		if err != nil {
			return err
		}
		notice, fresh, err := notices.NewStore(a.db).CreateTxNew(ctx, tx, line)
		if err != nil || !fresh {
			return err
		}
		return a.mail(ctx, tx, notice, line.Recipient, notices.ClassLeadSLA)
	})
	return err == nil, err
}

// settleReminders words each reminder of a lead for the owner it has now.
// Everybody else reads who that is. With no owner the team's offer stands again,
// so the reminders are taken back.
func (a *Announcer) settleReminders(ctx context.Context, target notices.Target, owner *ids.UUID) (int64, error) {
	if target.Type != leadType {
		return 0, nil
	}
	var changed int64
	err := a.db.Tx(ctx, func(tx pgx.Tx) error {
		store := notices.NewStore(a.db)
		lines, err := store.LeadReminders(ctx, tx, target)
		if err != nil || len(lines) == 0 {
			return err
		}
		if owner == nil {
			for _, line := range lines {
				taken, err := store.RetractCopy(ctx, tx, line.ID)
				if err != nil {
					return err
				}
				changed += taken
			}
			return nil
		}
		lead, err := contacts.NewStore(a.db).GetLead(ctx, ids.From[ids.LeadKind](target.ID), storekit.LiveOnly)
		if err != nil {
			return err
		}
		holder, err := a.named(ctx, tx, *owner)
		if err != nil {
			return err
		}
		for _, line := range lines {
			settle := a.settleOthers
			if line.Recipient == *owner {
				settle = a.settleOwners
			}
			settled, err := settle(ctx, tx, line, target, lead, holder)
			if err != nil {
				return err
			}
			if settled {
				changed++
			}
		}
		return nil
	})
	return changed, err
}

// settleOthers says on a colleague's reminder that holder has the lead now.
func (a *Announcer) settleOthers(ctx context.Context, tx pgx.Tx, line notices.WebsiteLeadLine, target notices.Target, lead crmcontracts.Lead, holder string) (bool, error) {
	headline := systemtext.Sentence(notices.WebsiteLeadTakenWords, label(holder), label(nameWithCompany(lead)))
	words, err := reminder(ctx, tx, target, ids.From[ids.UserKind](line.Recipient), line.Key, headline, nil)
	if err != nil {
		return false, err
	}
	return notices.NewStore(a.db).SettleTx(ctx, tx, words)
}

// settleOwners leaves the owner's own reminder saying only what is still true.
func (a *Announcer) settleOwners(ctx context.Context, tx pgx.Tx, line notices.WebsiteLeadLine, target notices.Target, lead crmcontracts.Lead, _ string) (bool, error) {
	seat, live, err := a.seat(ctx, line.Recipient)
	if err != nil || !live {
		return false, err
	}
	var body *systemtext.Component
	if lead.SlaDeadlineAt != nil {
		body = dueSentence(a.local(seat, *lead.SlaDeadlineAt), a.local(seat, time.Now()))
	}
	words, err := reminder(ctx, tx, target, ids.From[ids.UserKind](line.Recipient), line.Key, waitingHeadline(lead), body)
	if err != nil {
		return false, err
	}
	store := notices.NewStore(a.db)
	answered, err := store.AnswerTx(ctx, tx, words)
	if err != nil || answered {
		return answered, err
	}
	return false, store.RewordLiveTx(ctx, tx, words)
}

// reminder is one line, stored in the installation's language. Its reader sees
// it in their own.
func reminder(ctx context.Context, tx pgx.Tx, target notices.Target, recipient ids.UserID, key string, headline, body *systemtext.Component) (notices.NewNotice, error) {
	out := notices.NewNotice{
		Recipient: recipient, Kind: notices.KindLeadSLA, Target: target, DedupeKey: key,
		SystemText: &systemtext.Message{Version: 1, Subject: headline, Body: body},
	}
	language := identity.BaseLanguageForRecord(ctx, tx)
	var err error
	if out.Subject, err = headline.Render(language); err != nil || body == nil {
		return out, err
	}
	out.Body, err = body.Render(language)
	return out, err
}

// waitingHeadline names the lead that waits, by its name, company or address.
func waitingHeadline(lead crmcontracts.Lead) *systemtext.Component {
	for _, name := range []string{said(lead.FullName), said(lead.CompanyName), leadEmail(lead)} {
		if name != "" {
			return systemtext.Sentence("notice.lead_sla.subject", label(name))
		}
	}
	return systemtext.Sentence("notice.NoticeSLASubject")
}

// nameWithCompany names a lead as its website lines do.
func nameWithCompany(lead crmcontracts.Lead) string {
	return visitor(&crmcontracts.WebFormSubmission{FullName: lead.FullName, Company: lead.CompanyName, Email: leadEmail(lead)})
}

func leadEmail(lead crmcontracts.Lead) string {
	if lead.Email == nil {
		return ""
	}
	return strings.TrimSpace(string(*lead.Email))
}

// dueSentence says when the reply was due, on the reader's own clock. The line
// carries its own day, so a reminder on that day gives only the time.
func dueSentence(due, now time.Time) *systemtext.Component {
	if due.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return systemtext.Sentence("notice.lead_sla.due_at", systemtext.Label(due.Format("15:04")))
	}
	return systemtext.Sentence("notice.lead_sla.due_on", systemtext.Date(due.Format(time.DateOnly)))
}

// OverdueMail writes the body of a reminder's email, as its reader may read the
// lead now. False means the reminder no longer stands: the lead was answered or
// closed, or another colleague has it. A failure says what could not be read.
func OverdueMail(ctx context.Context, db *database.DB, attempt notices.EmailAttempt, base string, words mailcopy.Copy, local func(time.Time) time.Time) (body emailview.Content, stands bool, failure string) {
	lead, err := contacts.NewStore(db).GetLead(ctx, ids.From[ids.LeadKind](attempt.Notice.Target.ID), storekit.LiveOnly)
	if hiddenFromSeat(err) {
		return body, false, ""
	}
	if err != nil {
		return body, false, "the overdue lead could not be read"
	}
	if lead.FirstResponseAt != nil || !reminderStands(attempt, lead) {
		return body, false, ""
	}
	body.Paragraph(mailcopy.Snippet(attempt.Notice.InLanguage(textlang.Lang(words.Language)).Body, noticeMessageCharacters))
	arrived := words.Moment(local(lead.CreatedAt))
	writeFacts(&body, []labelledValue{
		{words.WebsiteLeadName, lead.FullName},
		{words.WebsiteLeadCompany, lead.CompanyName},
		{words.WebsiteLeadPhone, lead.Phone},
		{words.WebsiteLeadArrived, &arrived},
	})
	writeChoices(&body, attempt.Notice.Target, words.WebsiteLeadOpen, base, words)
	return body, true, ""
}

// reminderStands says the lead's owner is still the one the reminder was
// written for.
func reminderStands(attempt notices.EmailAttempt, lead crmcontracts.Lead) bool {
	why := ""
	if text := attempt.Notice.SystemText; text != nil && text.Body != nil && len(text.Body.Following) > 0 {
		why = text.Body.Following[0].Code
	}
	switch why {
	case nobodyHasIt, nobodyHasItBackup:
		return lead.OwnerId == nil
	case ownerLeftBackup:
		return lead.OwnerId != nil
	}
	return lead.OwnerId != nil && ids.UUID(*lead.OwnerId) == attempt.Recipient.UUID
}
