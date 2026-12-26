// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The notice key makes a duplicate write harmless. A relay can deliver twice,
// so claim each immediate email before sending it.
// Seat notifications go directly to the relay under the same rule as the morning brief.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/margince/margince/backend/internal/compose/bookingnotice"
	"github.com/margince/margince/backend/internal/compose/overnightnotice"
	"github.com/margince/margince/backend/internal/compose/webformlead"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/platform/mailer"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// NotificationMailConfig is the immediate notice's outbound channel.
//
// STRUCTURALLY IDENTICAL TO WeeklyMailConfig and BriefMailConfig, and the
// worker binary converts one to the others rather than resolving the relay
// three times: an operator configures outbound mail once, and three resolutions
// could disagree about whether this installation can send at all. A field added
// to any of them breaks that conversion at compile time, which is the intended
// way to be told.
type NotificationMailConfig struct {
	// Mailer is the operator relay. Nil turns the lane off by omission: a
	// picked-up job spends no claim and sends nothing, so an installation that
	// configures mail later still reaches the notices written after it did.
	Mailer mailer.Mailer
	// PublicBaseURL is the installation's own canonical origin, for the one
	// link the message carries. Empty omits the link rather than mailing an
	// unusable one built on an empty base.
	PublicBaseURL string
}

// SendNotificationEmailArgs mails ONE recorded notice. The workspace travels
// with it because a job carries no session and every read below is
// workspace-predicated; the notice id is the whole of what is to be sent,
// because River persists args verbatim in a table with no workspace column and
// no row-level security — a job names a row and the worker reads it.
type SendNotificationEmailArgs struct {
	NoticeID string `json:"notice_id"`
}

// Kind is the stable job identifier River persists in river_job.
func (SendNotificationEmailArgs) Kind() string { return "notification_email" }

// notificationMailJobAttempts is the ladder one notice's mail rides, and the
// enqueue site owns it because api/jobs.yaml declares this kind caller-owned.
//
// The rungs ride out a job failing before the claim, such as a pool blip or a
// rollout. They also ride out a relay that never took the message, whose
// claims are released for the next rung. Ten rungs on River's attempt⁴ backoff span about five hours, so a
// relay down for minutes costs a few minutes of delay and no message.
const notificationMailJobAttempts = 10

// notificationMailBudget bounds ONE colleague's send.
//
// mailer.SMTP already puts its own deadline on the exchange, but that is the
// transport's and a caller trusting it would be trusting a number in another
// package to stay small. This is the job's ceiling on the same exchange, stated
// where the job's deadline is being spent — and it sits well inside the
// two-minute wall clock api/jobs.yaml gives the kind.
const notificationMailBudget = 45 * time.Second

// notificationMailOpts is the enqueue policy for one notice's message.
//
// No uniqueness window. The claim is what makes a second job harmless — it
// finds the attempt spent and sends nothing — and a unique-by-args window would
// add a second, weaker guard in front of the one that actually holds, in the
// place a reader would then look for the guarantee.
//
// The job waits approvalMailDelay. An agent's burst of approvals is then all
// written when the first job runs, and leaves in its one message.
func notificationMailOpts() *river.InsertOpts {
	return jobs.QueuedAs[SendNotificationEmailArgs](&river.InsertOpts{
		MaxAttempts: notificationMailJobAttempts, ScheduledAt: time.Now().Add(approvalMailDelay),
	})
}

// stageNoticeMailTx queues one notice's mail in the transaction that wrote it.
func stageNoticeMailTx(ctx context.Context, tx pgx.Tx, notice ids.UUID) error {
	queue, err := callerTxJobs()
	if err != nil {
		return err
	}
	return queue.EnqueueTx(ctx, tx, SendNotificationEmailArgs{NoticeID: notice.String()}, notificationMailOpts())
}

// notificationMailWorker mails one claimed notice.
type notificationMailWorker struct {
	now     func() time.Time
	pool    *pgxpool.Pool
	db      *database.DB
	notices *notices.Store
	mail    NotificationMailConfig
	log     *slog.Logger
}

func newNotificationMailWorker(pool *pgxpool.Pool, mail NotificationMailConfig, log *slog.Logger) *notificationMailWorker {
	db := InstallationDB(pool)
	return &notificationMailWorker{
		pool: pool, db: db, notices: notices.NewStore(db), mail: mail, log: log,
	}
}

// notificationMailActor names this sender in the audit rows the claim causes. A
// stamp on somebody's notice has to say what put it there, and the answer is
// never the reader themselves.
const notificationMailActor = "system:notification-mail"

// addNotificationMailJobs registers the sender, UNCONDITIONALLY.
//
// Every other mail lane is a pass this role also schedules, so a role with no
// relay can simply not wire it. This one is staged by the approval-notify
// consumer, which has no view of any role's relay — so a worker gated on the
// config would leave those rows queued behind a job nobody works.
//
// WHAT A RELAY-LESS ROLE THEN DOES IS FINISH THE JOB, and the message is not
// sent by anybody: River hands each row to one worker, and a completed row is
// not offered again. The fallback is the one the config field states — the
// decision is on the reader's Worklist either way — and it is stated here
// rather than left to be inferred, because each role reads its own config, so
// one unconfigured worker beside an armed one is a deployment somebody can
// actually assemble. Work says so at Warn when it happens.
func addNotificationMailJobs(reg *jobRegistry, pool *pgxpool.Pool, cfg JobRunnerConfig, log *slog.Logger) {
	addDeclaredWorker[SendNotificationEmailArgs](reg, newNotificationMailWorker(pool, cfg.NotificationMail, log))
}

// Work sends one notice, at most once ever.
//
// WHAT IT RETURNS is decided by the claim. Above it, a failure is returned and
// River retries — nothing was spent, and a later attempt can still deliver.
// Below it, answerRelayFailure decides. A relay that never took the message is
// retried. Any other failure is recorded on the row and cancels the job, so
// job health counts it. api/jobs.yaml carries this as the kind's declaration.
func (w *notificationMailWorker) Work(ctx context.Context, job *river.Job[SendNotificationEmailArgs]) error {
	noticeID, err := ids.Parse(job.Args.NoticeID)
	if err != nil {
		return jobs.FaultContext(ctx, fmt.Errorf("notification_email: notice id: %w", err))
	}
	wsCtx := ctx
	if w.mail.Mailer == nil {
		// No relay on THIS role, and the job ends here: nothing is claimed, so
		// the row keeps its unspent attempt, but River does not offer a
		// completed job again and no other role will send it. Said out loud
		// because it is invisible otherwise — an installation that configured
		// no operator mail sees one line per decision and knows why, and an
		// operator who armed one worker and not its neighbour learns it from
		// this rather than from a colleague asking where the mail went.
		w.log.WarnContext(wsCtx, "a decision was not mailed: this worker has no operator relay configured",
			"notice", noticeID)
		return nil
	}
	sysCtx := principal.WithCorrelationID(wsCtx, ids.NewV7())
	sysCtx = principal.WithActor(sysCtx, principal.Principal{
		Type: principal.PrincipalSystem, ID: notificationMailActor,
	})

	// THE CLAIM FIRST, always. Everything after this point is allowed to fail
	// and lose the message; nothing after this point is allowed to produce a
	// second one.
	attempt, claimed, err := w.notices.ClaimEmailAttempt(sysCtx, noticeID)
	if err != nil {
		// RETURNED, not recorded: nothing was claimed, so a later attempt is
		// free to try again — and this is the one failure in the arc that a
		// retry can actually repair. It is also the reason the kind carries a
		// ladder at all.
		return jobs.FaultContext(sysCtx, fmt.Errorf("notification_email: claiming notice %s: %w", noticeID, err))
	}
	if !claimed {
		// Already spent, already answered on screen, or gone. All three mean
		// the same thing here: do not send.
		return nil
	}
	return jobs.FaultContext(sysCtx, w.deliver(sysCtx, attempt, job.Attempt >= job.MaxAttempts))
}

// deliver renders one claimed notice and hands it to the relay.
//
// Split from Work because Work is about the JOB — parsing it, binding it,
// claiming — and this is about the message. The claim is already spent when
// this is called, which is the one thing a reader has to hold while reading it.
// lastRung says River has no attempt left after this one.
func (w *notificationMailWorker) deliver(ctx context.Context, attempt notices.EmailAttempt, lastRung bool) error {
	claimed := attempt
	address, wanted, err := w.recipient(ctx, attempt)
	if err != nil {
		w.log.WarnContext(ctx, "the notice was not mailed: its recipient could not be resolved",
			"notice", attempt.Notice.ID, "cause", err)
		w.recordMailFailure(ctx, attempt.Notice.ID, err.Error())
		return nil
	}
	if !wanted || address == "" {
		// A SKIP rather than a failure, and the two are kept apart deliberately.
		// A seat who moved the class to the screen, or one who has left, is the
		// product declining to send rather than failing to — and recording a
		// cause would bury the relay failures that column exists for.
		return nil
	}

	seatCtx, live, scopeErr := seatContext(ctx, IdentityService(w.pool), attempt.Recipient.UUID)
	if scopeErr != nil {
		w.recordMailFailure(ctx, attempt.Notice.ID, "recipient authority could not be read")
		return nil
	}
	if !live {
		return nil
	}
	attempt, facts, current, readErr := refreshApprovalNotice(seatCtx, w.pool, attempt, mailNow(w.now), forSingleEmail)
	if readErr != nil {
		w.recordMailFailure(ctx, attempt.Notice.ID, "approval could not be read")
		return nil
	}
	if !current {
		return nil
	}
	words := recipientMailCopy(seatCtx, w.pool)
	if mailedWithItsRecord(attempt.Notice.Kind) {
		body, stands := w.singleNoticeBody(ctx, seatCtx, &attempt, words)
		if !stands {
			return nil
		}
		notice := attempt.Notice.InLanguage(textlang.Lang(words.Language))
		message := body.Message(mailcopy.OneLine(notice.Subject), string(words.Language), mailcopy.Snippet(notice.Body, 160))
		message.AppendContent(routineFooterContent(w.mail.PublicBaseURL, words))
		bounded, cancel := context.WithTimeout(ctx, notificationMailBudget)
		defer cancel()
		if err := mailer.SendProduct(bounded, w.mail.Mailer, address, mailcopy.OneLine(notice.Subject), message); err != nil {
			return w.answerRelayFailure(ctx, claimed, []approvalMailItem{{attempt: attempt}}, err, lastRung)
		}
		return nil
	}
	sent := []approvalMailItem{{attempt: attempt, facts: facts}}
	if attempt.ApprovalID != nil {
		sent = append(sent, w.approvalBurst(ctx, seatCtx, attempt)...)
	}
	if sent = w.reserveApprovalMail(ctx, seatCtx, sent, words); len(sent) == 0 {
		return nil
	}

	// Bounded like the two digests' sends are: the wall clock the kind declares
	// covers the whole job, and one unreachable relay must not spend all of it
	// holding a River worker.
	bounded, cancel := context.WithTimeout(ctx, notificationMailBudget)
	defer cancel()
	subject, message := approvalMailMessage(sent, w.mail.PublicBaseURL, words)
	message.AppendContent(routineFooterContent(w.mail.PublicBaseURL, words))
	if err := mailer.SendProduct(bounded, w.mail.Mailer, address, subject, message); err != nil {
		return w.answerRelayFailure(ctx, claimed, sent, err, lastRung)
	}
	return nil
}

// mailedWithItsRecord says a kind's email shows the record it is about.
func mailedWithItsRecord(kind string) bool {
	return kind == notices.KindWebsiteLead || kind == notices.KindLeadSLA || kind == notices.KindOvernightStopped || notices.IsBooking(kind)
}

// singleNoticeBody writes a notice mailed on its own, if the record it names is
// still one its reader may open. A failed read is recorded on the notice.
func (w *notificationMailWorker) singleNoticeBody(ctx, seatCtx context.Context, attempt *notices.EmailAttempt, words mailcopy.Copy) (body emailview.Content, stands bool) {
	base := w.mail.PublicBaseURL
	if attempt.Notice.Kind == notices.KindOvernightStopped {
		stands, err := w.overnightStopStands(ctx, *attempt)
		if err != nil {
			w.recordMailFailure(ctx, attempt.Notice.ID, "what stopped could not be read")
		}
		if stands {
			overnightnotice.WriteMail(&body, attempt.Notice, base, words)
		}
		return body, stands
	}
	if attempt.Notice.Kind == notices.KindLeadSLA {
		body, stands, failure := webformlead.OverdueMail(seatCtx, w.db, *attempt, base, words, func(at time.Time) time.Time {
			return recipientDeadline(seatCtx, w.pool, at)
		})
		if failure != "" {
			w.recordMailFailure(ctx, attempt.Notice.ID, failure)
		}
		return body, stands
	}
	if !notices.IsBooking(attempt.Notice.Kind) {
		sent, failure := webformlead.MailedPost(seatCtx, w.db, *attempt)
		if failure != "" {
			w.recordMailFailure(ctx, attempt.Notice.ID, failure)
		}
		if sent == nil {
			return body, false
		}
		webformlead.WriteMail(&body, attempt.Notice.Target, *sent, base, words)
		return body, true
	}
	readable, err := bookingnotice.GuestReadable(seatCtx, w.db, attempt.Notice.Target)
	if err == nil && readable {
		err = w.notices.BindBookingLink(seatCtx, &attempt.Notice)
	}
	if err != nil {
		w.recordMailFailure(ctx, attempt.Notice.ID, "the booking could not be read")
	}
	if err != nil || !readable {
		return body, false
	}
	notice := attempt.Notice.InLanguage(textlang.Lang(words.Language))
	body.Paragraph(mailcopy.Snippet(notice.Body, 600))
	if meeting := notice.ReaderTarget(); meeting.Type == string(recordTypeActivity) {
		body.Action(words.MeetingOpen, mailcopy.Destination(base, mailcopy.MeetingFragment(meeting.ID.String())))
	}
	return body, true
}

// overnightStopStands says the stop a notice tells of has not ended since.
func (w *notificationMailWorker) overnightStopStands(ctx context.Context, attempt notices.EmailAttempt) (stands bool, err error) {
	err = w.db.Tx(ctx, func(tx pgx.Tx) error {
		stands, err = overnightnotice.StandsTx(ctx, tx, attempt.Recipient, grantableAgentNames())
		return err
	})
	return stands, err
}

// recipient answers where this notice goes, and whether it should go at all.
//
// THE PREFERENCE IS RE-READ, and the answer is only ever narrowing. The gate
// that matters ran where the notice was written — only a seat whose class is on
// email has a job staged at all — so this covers the window between that
// transaction and this one. A colleague who changed their mind inside it is
// entitled to the answer they gave last.
func (w *notificationMailWorker) recipient(
	ctx context.Context, attempt notices.EmailAttempt,
) (address string, wanted bool, err error) {
	class, err := notices.ClassFor(attempt.Notice.Kind)
	if err != nil {
		return "", false, err
	}
	err = w.db.Tx(ctx, func(tx pgx.Tx) error {
		delivery, txErr := notices.DeliveryFor(ctx, tx, attempt.Recipient, class)
		if txErr != nil {
			return txErr
		}
		if delivery != notices.DeliveryEmail {
			return nil
		}
		wanted = true
		// LIVE MEMBERSHIP, both halves. Deactivating a seat leaves archived_at
		// NULL, so archived_at alone would mail a departed colleague about a
		// decision they can no longer take. No row means no address, which the
		// caller reads as a skip.
		switch scanErr := tx.QueryRow(ctx,
			`SELECT email FROM app_user WHERE id = $1 AND `+identity.LiveMemberSQL(""),
			attempt.Recipient).Scan(&address); {
		case errors.Is(scanErr, pgx.ErrNoRows):
			address = ""
			return nil
		case scanErr != nil:
			return fmt.Errorf("reading the recipient: %w", scanErr)
		}
		return nil
	})
	if err != nil {
		return "", false, err
	}
	return address, wanted, nil
}

// recordMailFailure writes the cause onto the claimed row.
//
// Separate so the failure path has one spelling: the two callers above differ
// only in what went wrong, and a second copy of the log-and-store pair is how
// one of them comes to store nothing.
func (w *notificationMailWorker) recordMailFailure(ctx context.Context, notice ids.UUID, cause string) {
	if err := w.notices.EmailFailed(ctx, notice, cause); err != nil {
		w.log.WarnContext(ctx, "the notice's failure could not be recorded",
			"notice", notice, "cause", err)
	}
}

// notificationSubjectLimit bounds the whole subject, prefix included. The
// body carries the notice's full sentence on both the plain and the rich path.
const notificationSubjectLimit = 100

// notificationMailSubject is what a colleague sees in their list: the prefix
// that says somebody is waiting, then the notice's own line.
func notificationMailSubject(notice notices.Notice, words mailcopy.Copy) string {
	notice = notice.InLanguage(textlang.Lang(words.Language))
	room := notificationSubjectLimit - utf8.RuneCountInString(words.NotificationSubject)
	return words.NotificationSubject + mailcopy.WordSnippet(notice.Subject, room)
}

// notificationMessage is the message itself: why it arrived, what is waiting,
// and where to answer it.
//
// EVERY interpolated value goes through OneLine. mailer.Send refuses line
// breaks in the recipient and the subject, which are the header fields; the
// body is the sender's to keep honest, and a notice's subject and body are
// written by producers that bound their length and not their structure.
//
// An approval's body is the record as the heading when there is one, then the
// sentence, one line per fact and the deadline.
func notificationMessage(notice notices.Notice, facts approvalMailFacts, base string, words mailcopy.Copy) emailview.Message {
	notice = notice.InLanguage(textlang.Lang(words.Language))
	var body emailview.Content
	body.Paragraph(words.NotificationIntro)
	writeNoticeSection(&body, notice, facts)
	body.Action(words.NotificationOpen, mailcopy.Destination(base, noticeMailFragment(notice)))
	return body.Message(notificationMailSubject(notice, words), string(words.Language), words.NotificationPreview)
}

// noticeMailFragment is where the message's button answers the notice.
func noticeMailFragment(notice notices.Notice) string {
	if notice.Kind == notices.KindWebsiteLead || notice.Kind == notices.KindLeadSLA {
		return mailcopy.RecordFragment(notice.Target.Type, notice.Target.ID.String())
	}
	if notice.Kind == notices.KindMeetingTeamRequest {
		return mailcopy.MeetingSettingsFragment
	}
	if notice.Kind == notices.KindOvernightStopped {
		return mailcopy.BriefMorningFragment
	}
	return mailcopy.WorklistFragment
}

// writeNoticeSection is one notice's part of a message: its subject and facts
// when it has them, else its subject and body.
func writeNoticeSection(body *emailview.Content, notice notices.Notice, facts approvalMailFacts) {
	if !facts.Rich {
		body.Heading(mailcopy.OneLine(notice.Subject))
		body.Paragraph(mailcopy.Snippet(notice.Body, 600))
		return
	}
	if facts.Heading != "" {
		body.Heading(mailcopy.OneLine(facts.Heading))
	}
	body.Paragraph(mailcopy.OneLine(notice.Subject))
	var labelled []emailview.Fact
	for _, line := range facts.Lines {
		value := mailcopy.Snippet(line.Value, 600)
		if line.Label == "" {
			body.Facts(labelled...)
			labelled = nil
			body.Paragraph(value)
			continue
		}
		labelled = append(labelled, emailview.Fact{Label: mailcopy.OneLine(line.Label), Value: value})
	}
	body.Facts(labelled...)
	if facts.Deadline != "" {
		body.Note(mailcopy.OneLine(facts.Deadline), emailview.Info)
	}
}

func approvalMailAction(attempt notices.EmailAttempt, base string, words mailcopy.Copy) emailview.Content {
	var body emailview.Content
	if attempt.ApprovalID != nil {
		body.Action(words.NotificationOpen, mailcopy.Destination(base, mailcopy.RecordFragment(notices.TargetApproval, attempt.ApprovalID.String())))
	}
	return body
}

func notificationBase(attempt notices.EmailAttempt, base string) string {
	if attempt.ApprovalID != nil {
		return ""
	}
	return base
}
