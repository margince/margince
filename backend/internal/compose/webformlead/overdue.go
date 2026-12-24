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
	// Key names the reminder, so a second delivery adds nothing. It begins with
	// Stem, which every reminder of the lead that the scan found shares.
	Key, Stem     string
	Deadline, Now time.Time
}

func (o Overdue) target() notices.Target { return notices.Target{Type: leadType, ID: o.Lead} }

// Waiting is the lead as it stands now, and who has it. False means nobody has to
// be reminded: the lead is closed or answered, or it was merged with one whose
// reminder is out. It takes the lock under which a change of owner words the
// reminders, so one of the two always sees what the other did.
func (a *Announcer) Waiting(ctx context.Context, late Overdue) (now Overdue, owner *ids.UUID, waits bool, err error) {
	err = a.db.Tx(ctx, func(tx pgx.Tx) error {
		held, owes, err := contacts.HoldLateLead(ctx, tx, ids.From[ids.LeadKind](late.Lead), time.Now())
		if err != nil || !owes {
			return err
		}
		late.Lead = held.UUID
		if err := storekit.LockWriteIdentity(ctx, tx, notices.KindWebsiteLead, held.String()); err != nil {
			return err
		}
		lines, err := notices.NewStore(a.db).LeadReminders(ctx, tx, late.target())
		waits = !slices.ContainsFunc(lines, func(line notices.WebsiteLeadLine) bool { return !strings.HasPrefix(line.Key, late.Stem) })
		return err
	})
	if err != nil || !waits {
		return late, nil, false, err
	}
	owner, err = recordOwner(ctx, a.db, late.target())
	if recordGone(err) {
		return late, nil, false, nil
	}
	return late, owner, err == nil, err
}

// RemindTeam tells whoever hands out a lead nobody has, and the backup at the
// same moment. False means nobody hands it out, or nobody could be told.
func (a *Announcer) RemindTeam(ctx context.Context, late Overdue, backup *ids.UUID) (bool, error) {
	arrived, found, err := a.newestPost(ctx, late.target())
	if err != nil || !found || arrived.form == nil || !arrived.form.HandsOutPost(arrived.filed) {
		return false, err
	}
	team, err := a.forms.Claimants(ctx, *arrived.form)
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
		// A target switched on over old leads finds them all at once. Each gets
		// its line, and nobody gets a mail for each.
		if old, err := contacts.BreachFoundLate(ctx, tx, ids.From[ids.LeadKind](late.Lead), late.Deadline); err != nil || old {
			return err
		}
		return a.mail(ctx, tx, notice, line.Recipient, notices.ClassLeadSLA)
	})
	return err == nil, err
}

// settleReminders words each reminder of a lead for the owner it has now.
// Everybody else reads who that is. With no owner the team's offer stands again,
// so the reminders are taken back. An answered lead leaves them read.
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
		given, err := a.lastHandOver(ctx, target, owner)
		if err != nil {
			return err
		}
		lead, err := contacts.NewStore(a.db).GetLead(ctx, ids.From[ids.LeadKind](target.ID), storekit.LiveOnly)
		if err != nil {
			return err
		}
		if lead.FirstResponseAt != nil {
			read, err := store.ReadLeadReminders(ctx, tx, target)
			if changed += read; err != nil {
				return err
			}
		}
		for _, line := range lines {
			settled, err := a.settleReminder(ctx, tx, line, target, owner, given)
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

// settleReminder is settleReminders for one line.
func (a *Announcer) settleReminder(ctx context.Context, tx pgx.Tx, line notices.WebsiteLeadLine, target notices.Target, owner *ids.UUID, given handOver) (bool, error) {
	store := notices.NewStore(a.db)
	switch {
	case owner == nil && given.at.After(line.Told), owner != nil && line.Recipient != *owner && line.Named == "":
		taken, err := store.RetractCopy(ctx, tx, line.ID)
		return taken > 0, err
	case owner == nil:
		return false, nil
	case line.Recipient == *owner:
		return a.settleOwners(ctx, tx, line, target, given)
	}
	holder, err := a.named(ctx, tx, *owner)
	if err != nil {
		return false, err
	}
	// The line names the lead as it did before, because its reader may have lost
	// sight of the lead since.
	headline := systemtext.Sentence(notices.WebsiteLeadTakenWords, label(holder), label(line.Named))
	words, err := reminder(ctx, tx, target, ids.From[ids.UserKind](line.Recipient), line.Key, headline, nil)
	if err != nil {
		return false, err
	}
	return store.SettleTx(ctx, tx, words)
}

// settleOwners leaves the owner's own reminder saying only what is still true to
// them. An owner who took the lead after it has answered it.
func (a *Announcer) settleOwners(ctx context.Context, tx pgx.Tx, line notices.WebsiteLeadLine, target notices.Target, given handOver) (bool, error) {
	seat, live, err := a.seat(ctx, line.Recipient)
	if err != nil || !live {
		return false, err
	}
	lead, err := contacts.NewStore(a.db).GetLead(seat, ids.From[ids.LeadKind](target.ID), storekit.LiveOnly)
	if hiddenFromSeat(err) {
		return false, nil
	}
	if err != nil {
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
	if given.by == line.Recipient && given.at.After(line.Told) {
		if answered, err := store.AnswerTx(ctx, tx, words); err != nil || answered {
			return answered, err
		}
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
	if err := db.Tx(ctx, func(tx pgx.Tx) error {
		stands, err = reminderStands(ctx, tx, attempt, lead)
		return err
	}); err != nil {
		return body, false, "who answers for the overdue lead could not be read"
	}
	if stands && reasonOf(attempt) == nobodyHasIt {
		if stands, err = stillToAnswer(ctx, db, attempt, lead); err != nil {
			return body, false, "who answers for the overdue lead could not be read"
		}
	}
	if !stands {
		return body, false, ""
	}
	body.Paragraph(mailcopy.Snippet(attempt.Notice.InLanguage(textlang.Lang(words.Language)).Body, noticeMessageCharacters))
	came := lead.CreatedAt
	if lead.ArrivedAt != nil {
		came = *lead.ArrivedAt
	}
	arrived := words.Moment(local(came))
	writeFacts(&body, []labelledValue{
		{words.WebsiteLeadName, lead.FullName},
		{words.WebsiteLeadCompany, lead.CompanyName},
		{words.WebsiteLeadPhone, lead.Phone},
		{words.WebsiteLeadArrived, &arrived},
	})
	writeChoices(&body, attempt.Notice.Target, words.WebsiteLeadOpen, base, words)
	return body, true, ""
}

// stillToAnswer says an unowned lead is still offered to the reader, or that they
// are its backup too and got one reminder for both.
func stillToAnswer(ctx context.Context, db *database.DB, attempt notices.EmailAttempt, lead crmcontracts.Lead) (stands bool, err error) {
	if stands, err = stillOffered(ctx, db, attempt.Notice.Target, attempt.Recipient.UUID); err != nil || stands {
		return stands, err
	}
	err = db.Tx(ctx, func(tx pgx.Tx) error {
		stands, err = standsForBackup(ctx, tx, lead, attempt.Recipient.UUID)
		return err
	})
	return stands, err
}

// reminderStands says the lead still waits for its first reply, and for the
// colleague the reminder was written for.
func reminderStands(ctx context.Context, tx pgx.Tx, attempt notices.EmailAttempt, lead crmcontracts.Lead) (bool, error) {
	waits, err := contacts.OwesFirstReply(ctx, tx, ids.From[ids.LeadKind](ids.UUID(lead.Id)), time.Now())
	if err != nil || !waits {
		return false, err
	}
	same, backup := writtenFor(attempt, lead)
	if !same || !backup {
		return same, nil
	}
	return standsForBackup(ctx, tx, lead, attempt.Recipient.UUID)
}

// reasonOf is the sentence that says why the reader got a reminder, or empty.
func reasonOf(attempt notices.EmailAttempt) string {
	if text := attempt.Notice.SystemText; text != nil && text.Body != nil && len(text.Body.Following) > 0 {
		return text.Body.Following[0].Code
	}
	return ""
}

// writtenFor says the lead has an owner, or none, as when the reminder was
// written, and whether its reader got it as the backup.
func writtenFor(attempt notices.EmailAttempt, lead crmcontracts.Lead) (same, backup bool) {
	why := reasonOf(attempt)
	switch why {
	case nobodyHasIt, nobodyHasItBackup:
		return lead.OwnerId == nil, why == nobodyHasItBackup
	case ownerLeftBackup:
		return lead.OwnerId != nil, true
	}
	return lead.OwnerId != nil && ids.UUID(*lead.OwnerId) == attempt.Recipient.UUID, false
}

// standsForBackup says recipient is still the backup, and still needed: nobody
// has the lead, or its owner has left.
func standsForBackup(ctx context.Context, tx pgx.Tx, lead crmcontracts.Lead, recipient ids.UUID) (bool, error) {
	if lead.OwnerId != nil {
		if answers, err := contacts.SeatAnswersBreach(ctx, tx, ids.UUID(*lead.OwnerId)); err != nil || answers {
			return false, err
		}
	}
	backup, named, err := contacts.IntakeSeat(ctx, tx)
	return named && backup == recipient, err
}
