// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activityvisibility

// What each reader says of a send the provider took whose receipt was lost.
// The provider's id is the evidence, and a provider may answer with an empty one.

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/handsent"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	danaAddress       = "dana@buyer.example"
	lostReceiptReason = "the provider accepted this message and its receipt could not be recorded"
)

var lostReceiptIDs = []struct{ name, providerID string }{
	{"with the provider's id", "prov-lost"},
	{"with an empty id", ""},
}

// takenWithoutReceipt closes a delivery as the dispatcher does when the
// provider took the message and the receipt write failed.
func (d *deliveryEnv) takenWithoutReceipt(t *testing.T, delivery ids.UUID, providerID string) {
	t.Helper()
	if err := d.comms.ParkTransmitted(d.author, delivery, lostReceiptReason, providerID); err != nil {
		t.Fatalf("closing the delivery without its receipt: %v", err)
	}
}

func (d *deliveryEnv) log(who context.Context, t *testing.T, in activities.LogActivityInput) commonapi.Activity {
	t.Helper()
	logged, _, err := d.Activities.LogActivity(who, in)
	if err != nil {
		t.Fatalf("logging a %s: %v", in.Kind, err)
	}
	return logged
}

// bouncesHard records the report of a mail server that refused the message.
func (d *deliveryEnv) bouncesHard(t *testing.T, messageID string) {
	t.Helper()
	reporter := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:gmail", UserID: d.Rep1, OnBehalfOf: d.Rep1,
	}), ids.NewV7())
	if marked, err := d.comms.RecordBounce(reporter, connector.BounceReport{
		MessageID: messageID, Recipient: danaAddress, Kind: connector.BounceHard, Reason: "550 5.1.1 user unknown",
	}); err != nil || !marked {
		t.Fatalf("recording the bounce: marked=%v err=%v", marked, err)
	}
}

// reached reports whether the reply logic counts the mail as one that arrived.
func (d *deliveryEnv) reached(t *testing.T, activity ids.UUID) bool {
	t.Helper()
	return d.WsScalar(t, `SELECT (`+storekit.DeliveredSQL("a")+`)::text FROM activity a WHERE a.id = $1`, activity) == "true"
}

func assertPlainlySent(t *testing.T, got *commonapi.EmailDelivery) {
	t.Helper()
	if got == nil || got.State != commonapi.EmailDeliveryStateSent {
		t.Fatalf("the delivery reads %+v, want sent", got)
	}
	if got.DeliveredAt != nil || got.Reason != nil || got.ReasonCode != nil {
		t.Errorf("moment %v, reason %v, code %v; want none of them", got.DeliveredAt, got.Reason, got.ReasonCode)
	}
	if got.CanSendAgain == nil || *got.CanSendAgain {
		t.Errorf("send again = %v, want false", got.CanSendAgain)
	}
}

func TestAMailWhoseReceiptWasLostReadsSentAndAnswersTheirs(t *testing.T) {
	t.Parallel()
	for _, lost := range lostReceiptIDs {
		t.Run(lost.name, func(t *testing.T) {
			t.Parallel()
			d := setupDelivery(t)
			asked := clocktest.Now(t).Add(-time.Hour)
			links := []activities.ActivityLinkInput{{EntityType: "contact", EntityID: d.contact}}
			question := d.log(d.author, t, activities.LogActivityInput{
				Kind: "email", Subject: new("Which file?"), Direction: new("inbound"), OccurredAt: &asked,
				EmailFrom: danaAddress, EmailTo: []string{"rep@myco.test"}, ThreadKey: "lost-receipt", Links: links,
			})
			answer := ids.UUID(d.log(d.author, t, activities.LogActivityInput{
				Kind: "email", Subject: new("Re: Which file?"), Direction: new("outbound"),
				EmailFrom: "rep@myco.test", EmailTo: []string{danaAddress}, ThreadKey: "lost-receipt", Links: links,
			}).Id)
			delivery := d.stage(t, answer, "lost@myco.test", []comms.OutboundFile{{AttachmentID: seedAttachment(t, answer, "live.pdf"), Filename: "staged.pdf"}})
			d.takenWithoutReceipt(t, delivery, lost.providerID)

			if !d.reached(t, answer) {
				t.Error("the reply logic counts the mail as one that never arrived")
			}
			if got := d.WsScalar(t, `SELECT (`+storekit.AnsweredSQL("a", "now()")+`)::text FROM activity a WHERE a.id = $1`, question.Id); got != "true" {
				t.Error("their mail still waits for an answer")
			}
			if got := d.attachmentNames(t, answer); !slices.Equal(got, []string{"staged.pdf"}) {
				t.Errorf("the mail carried %v, want the snapshot it was sent with", got)
			}
			if got := d.exportedStatus(t); got != comms.StatusSent {
				t.Errorf("the contact's own export says the message is %q, want sent", got)
			}
			assertPlainlySent(t, d.timelineRow(d.author, t, answer).Delivery)
		})
	}
}

func (d *deliveryEnv) attachmentNames(t *testing.T, activity ids.UUID) []string {
	t.Helper()
	var names map[ids.UUID][]string
	if err := database.WithTx(d.author, d.Pool, func(tx pgx.Tx) error {
		var err error
		names, err = activities.AttachmentNamesFor(d.author, tx, []ids.UUID{activity})
		return err
	}); err != nil {
		t.Fatalf("reading the files the mail carried: %v", err)
	}
	return names[activity]
}

// exportedStatus is what the contact's data export says of the only send to them.
func (d *deliveryEnv) exportedStatus(t *testing.T) string {
	t.Helper()
	export, err := privacy.AssembleSAR(d.Admin(), d.DB(), ids.From[ids.ContactKind](d.contact))
	if err != nil {
		t.Fatalf("exporting the contact's data: %v", err)
	}
	if len(export.SentMessages) != 1 {
		t.Fatalf("the export lists %d sends, want one", len(export.SentMessages))
	}
	status, ok := export.SentMessages[0]["status"].(string)
	if !ok {
		t.Fatalf("the export gives the status as %v, want a word", export.SentMessages[0]["status"])
	}
	return status
}

func TestAChatReplyWhoseReceiptWasLostReadsSent(t *testing.T) {
	t.Parallel()
	for _, lost := range lostReceiptIDs {
		t.Run(lost.name, func(t *testing.T) {
			t.Parallel()
			d := setupDelivery(t)
			reply := d.chatMessage(t, "outbound")
			d.takenWithoutReceipt(t, d.stageChat(t, reply), lost.providerID)
			assertPlainlySent(t, d.chatDelivery(t, reply))
		})
	}
}

// The report can arrive before the receipt write is given up on, or after.
func TestABounceOutranksALostReceipt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		providerID  string
		reportFirst bool
	}{
		"report first":                   {providerID: "prov-bounced", reportFirst: true},
		"report later":                   {providerID: "prov-bounced"},
		"report later, with an empty id": {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := setupDelivery(t)
			mail := d.sent(t, "The proposal")
			delivery := d.stage(t, mail, "bounced@myco.test", nil)
			if tc.reportFirst {
				d.bouncesHard(t, "bounced@myco.test")
			}
			d.takenWithoutReceipt(t, delivery, tc.providerID)
			if !tc.reportFirst {
				d.bouncesHard(t, "bounced@myco.test")
			}

			got := d.timelineRow(d.author, t, mail).Delivery
			if got == nil || got.State != commonapi.EmailDeliveryStateBounced || got.Reason == nil || *got.Reason != "550 5.1.1 user unknown" {
				t.Errorf("the returned mail reads %+v, want bounced with the server's words", got)
			}
			if d.reached(t, mail) {
				t.Error("the reply logic counts a returned mail as one that arrived")
			}
		})
	}
}

func TestAMailTheProviderNeverTookReadsNotSent(t *testing.T) {
	t.Parallel()
	for name, stop := range map[string]func(*testing.T, *deliveryEnv, ids.UUID){
		"given up on": func(t *testing.T, d *deliveryEnv, delivery ids.UUID) {
			d.givesUp(t, delivery, "the retry ladder is exhausted after 5 attempts")
		},
		"outcome unknown": func(t *testing.T, d *deliveryEnv, delivery ids.UUID) {
			if err := d.comms.MarkInFlight(d.author, delivery); err != nil {
				t.Fatal(err)
			}
			d.givesUp(t, delivery, "nobody knows whether the provider took it")
		},
		"stopped by its sender": func(t *testing.T, d *deliveryEnv, delivery ids.UUID) {
			if err := database.WithTx(d.author, d.Pool, func(tx pgx.Tx) error {
				_, err := d.comms.StopBySenderTx(d.author, tx, delivery)
				return err
			}); err != nil {
				t.Fatalf("stopping the mail: %v", err)
			}
		},
		"sent by hand": func(t *testing.T, d *deliveryEnv, delivery ids.UUID) { d.sendsByHand(t, delivery) },
		"stopped by an erasure": func(t *testing.T, d *deliveryEnv, _ ids.UUID) {
			eraser := privacy.NewEraser(compose.InstallationDB(d.Pool)).WithEdgeInvalidator(search.RecomputeEdgesForActivities)
			if err := eraser.EraseContact(d.Admin(), d.contact, "art-17"); err != nil {
				t.Fatalf("erasing the contact: %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := setupDelivery(t)
			mail := d.sent(t, "Proposal")
			stop(t, d, d.stage(t, mail, "never@myco.test", nil))

			var states map[ids.UUID]activities.EmailRowState
			if err := database.WithTx(d.Admin(), d.Pool, func(tx pgx.Tx) error {
				var err error
				states, err = activities.EmailStatesFor(d.Admin(), tx, []ids.UUID{mail}, clocktest.Now(t))
				return err
			}); err != nil {
				t.Fatalf("reading what became of the mail: %v", err)
			}
			if got := states[mail].Delivery.Status; got != comms.StatusParked {
				t.Errorf("the mail reads %q, want parked", got)
			}
			if d.reached(t, mail) {
				t.Error("the reply logic counts the mail as one that arrived")
			}
		})
	}
}

func (d *deliveryEnv) givesUp(t *testing.T, delivery ids.UUID, reason string) {
	t.Helper()
	if err := d.comms.Park(d.author, delivery, reason); err != nil {
		t.Fatalf("parking the delivery: %v", err)
	}
}

// sendsByHand matches the waiting delivery to a copy its author sent from the mailbox.
func (d *deliveryEnv) sendsByHand(t *testing.T, delivery ids.UUID) {
	t.Helper()
	mailbox := ids.MustParse(d.WsScalar(t, `INSERT INTO capture_connection (provider, user_id, status, account_label)
		VALUES ('gmail', $1, 'connected', 'rep@myco.test') RETURNING id::text`, d.Rep1))
	d.WsExec(t, `UPDATE comms_outbound SET connection_id = $2 WHERE id = $1`, delivery, mailbox)
	sentCopy := handsent.Copy{
		Seat: d.Rep1, Connection: mailbox, Activity: ids.From[ids.ActivityKind](d.sent(t, "Proposal")),
		Provider: "gmail", Subject: "Proposal", To: []string{danaAddress}, SentAt: clocktest.Now(t).Add(time.Minute),
	}
	if err := database.WithTx(d.author, d.Pool, func(tx pgx.Tx) error {
		return d.comms.AdoptHandSentTx(d.author, tx, sentCopy)
	}); err != nil {
		t.Fatalf("matching the hand-sent copy: %v", err)
	}
}

// mailedLead is a lead of the reader's with one staged mail to it.
func (d *deliveryEnv) mailedLead(t *testing.T, name, address, messageID string) (lead, delivery ids.UUID) {
	t.Helper()
	owner := ids.From[ids.UserKind](d.Rep1)
	row, _, err := d.Contacts.CreateLead(d.Admin(), contacts.CreateLeadInput{Email: &address, FullName: &name, Source: "manual", OwnerID: &owner})
	if err != nil {
		t.Fatalf("creating the lead: %v", err)
	}
	lead = ids.UUID(row.Id)
	at := clocktest.Now(t).Add(-time.Minute)
	mail := d.log(d.Admin(), t, activities.LogActivityInput{
		Kind: "email", Subject: new("An idea"), Direction: new("outbound"), OccurredAt: &at,
		EmailFrom: "rep@myco.test", EmailTo: []string{address}, CounterpartyOutboundAttested: true,
		Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: lead}},
	})
	return lead, d.stage(t, ids.UUID(mail.Id), messageID, nil)
}

func (d *deliveryEnv) leadStatus(t *testing.T, lead ids.UUID) string {
	t.Helper()
	now := clocktest.Now(t)
	var status string
	if err := database.WithTx(d.Admin(), d.Pool, func(tx pgx.Tx) error {
		rows, err := contacts.HomeLeadsTx(contacts.WithReadInstant(d.Admin(), now), tx, d.Rep1, now, "FALSE")
		for _, row := range rows {
			if row.ID == lead {
				status = row.AssessmentStatus
			}
		}
		return err
	}); err != nil {
		t.Fatalf("assessing the lead: %v", err)
	}
	return status
}

func TestALeadWaitsForAnAnswerToAMailWhoseReceiptWasLost(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		finish func(*testing.T, *deliveryEnv, ids.UUID)
		want   commonapi.LeadAssessmentStatus
	}{
		"receipt lost, with an id": {
			finish: func(t *testing.T, d *deliveryEnv, delivery ids.UUID) { d.takenWithoutReceipt(t, delivery, "prov-lead") },
			want:   commonapi.LeadAssessmentStatusWaiting,
		},
		"receipt lost, with an empty id": {
			finish: func(t *testing.T, d *deliveryEnv, delivery ids.UUID) { d.takenWithoutReceipt(t, delivery, "") },
			want:   commonapi.LeadAssessmentStatusWaiting,
		},
		"bounced, receipt lost": {
			finish: func(t *testing.T, d *deliveryEnv, delivery ids.UUID) {
				d.bouncesHard(t, "lead@myco.test")
				d.takenWithoutReceipt(t, delivery, "prov-lead")
			},
			want: commonapi.LeadAssessmentStatusDeliveryFailed,
		},
		"receipt lost, then bounced": {
			finish: func(t *testing.T, d *deliveryEnv, delivery ids.UUID) {
				d.takenWithoutReceipt(t, delivery, "prov-lead")
				d.bouncesHard(t, "lead@myco.test")
			},
			want: commonapi.LeadAssessmentStatusDeliveryFailed,
		},
		"receipt lost with an empty id, then bounced": {
			finish: func(t *testing.T, d *deliveryEnv, delivery ids.UUID) {
				d.takenWithoutReceipt(t, delivery, "")
				d.bouncesHard(t, "lead@myco.test")
			},
			want: commonapi.LeadAssessmentStatusDeliveryFailed,
		},
		"never left": {
			finish: func(t *testing.T, d *deliveryEnv, delivery ids.UUID) { d.givesUp(t, delivery, "no mailbox") },
			want:   commonapi.LeadAssessmentStatusDeliveryFailed,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := setupDelivery(t)
			lead, delivery := d.mailedLead(t, "Dana Lead", danaAddress, "lead@myco.test")
			tc.finish(t, d, delivery)
			if got := d.leadStatus(t, lead); got != string(tc.want) {
				t.Errorf("the lead reads %q, want %q", got, tc.want)
			}
		})
	}
}

// A sent mail is correspondence with its own retention, so anonymizing the lead
// scrubs only the mail that never left.
func TestAnonymizingALeadKeepsAMailWhoseReceiptWasLost(t *testing.T) {
	t.Parallel()
	d := setupDelivery(t)
	_, numbered := d.mailedLead(t, "Numbered Lead", "numbered@lead.example", "numbered@myco.test")
	d.takenWithoutReceipt(t, numbered, "prov-lead")
	_, unnumbered := d.mailedLead(t, "Unnumbered Lead", "unnumbered@lead.example", "unnumbered@myco.test")
	d.takenWithoutReceipt(t, unnumbered, "")
	_, unsent := d.mailedLead(t, "Unsent Lead", "unsent@lead.example", "unsent@myco.test")
	d.givesUp(t, unsent, "no mailbox")
	owner := integration.OwnerConn(t)
	for _, statement := range []string{
		`UPDATE lead SET created_at = now() - interval '400 days', entered_at = now() - interval '400 days'`,
		`INSERT INTO retention_policy (object_type, category, retain_days, action) VALUES ('lead', 'unconverted', 365, 'anonymize')`,
	} {
		if _, err := owner.Exec(t.Context(), statement); err != nil {
			t.Fatal(err)
		}
	}
	svc := compose.NewRetentionServiceFor(d.DB(), nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := svc.EvaluateInstallation(integration.RetentionPassCtx(context.Background(), d.WS)); err != nil {
		t.Fatalf("running retention: %v", err)
	}
	if n := d.WsCount(t, `SELECT count(*) FROM lead WHERE full_name = 'Anonymized Lead'`); n != 3 {
		t.Fatalf("retention anonymized %d leads, want 3", n)
	}
	for delivery, want := range map[ids.UUID]string{numbered: "As discussed.", unnumbered: "As discussed.", unsent: ""} {
		if got := d.WsScalar(t, `SELECT body FROM comms_outbound WHERE id = $1`, delivery); got != want {
			t.Errorf("after the lead's retention the delivery holds %q, want %q", got, want)
		}
	}
}

// An admin logged the mail, so only its delivery names the colleague who sent it.
func TestAMailWhoseReceiptWasLostAnswersItsSendersTask(t *testing.T) {
	t.Parallel()
	for _, lost := range lostReceiptIDs {
		t.Run(lost.name, func(t *testing.T) {
			t.Parallel()
			d := setupDelivery(t)
			d.WsExec(t, `INSERT INTO contact_email (contact_id, email, email_type, is_primary, source, captured_by)
				VALUES ($1, $2, 'work', true, 'manual', 'human:x')`, d.contact, danaAddress)
			links := []activities.ActivityLinkInput{{EntityType: "contact", EntityID: d.contact}}
			task := d.log(d.author, t, activities.LogActivityInput{
				Kind: "task", Subject: new("Answer Dana"), Source: "manual", AssigneeID: new(ids.From[ids.UserKind](d.Rep1)), Links: links,
			})
			later := task.CreatedAt.Add(time.Second)
			mail := ids.From[ids.ActivityKind](ids.UUID(d.log(d.Admin(), t, activities.LogActivityInput{
				Kind: "email", Subject: new("Your answer"), Direction: new("outbound"), OccurredAt: &later, Source: "manual",
				EmailFrom: "sales@myco.test", EmailTo: []string{danaAddress}, CounterpartyOutboundAttested: true, Links: links,
			}).Id))
			d.takenWithoutReceipt(t, d.stage(t, mail.UUID, "task@myco.test", nil), lost.providerID)

			system := principal.SystemActing(d.author, "system:completion-test")
			var closed int
			if err := database.WithTx(system, d.Pool, func(tx pgx.Tx) error {
				var err error
				closed, err = d.Activities.CompleteContactTasksAnsweredByTx(system, tx, mail)
				return err
			}); err != nil {
				t.Fatalf("settling the tasks the mail answers: %v", err)
			}
			if closed != 1 {
				t.Errorf("the mail closed %d tasks, want its sender's one", closed)
			}
		})
	}
}
