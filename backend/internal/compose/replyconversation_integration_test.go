// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// replyCorrespondent is who the logged replies were sent to. A thread row
// reaches a reply only as part of the anchor's correspondence.
const replyCorrespondent = "buyer@customer.test"

// logReplyMessage logs our attested mail to replyCorrespondent.
func logReplyMessage(ctx context.Context, t *testing.T, e *integration.Env, thread, subject, body string, offset time.Duration) commonapi.Activity {
	t.Helper()
	at := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC).Add(offset)
	direction := "outbound"
	row, _, err := e.Activities.LogActivity(ctx, activities.LogActivityInput{
		Kind: "email", Subject: &subject, Body: &body, ThreadKey: thread,
		Direction: &direction, OccurredAt: &at, Source: "manual",
		CounterpartyEmail: replyCorrespondent, CounterpartyOutboundAttested: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func TestReplyDraftUsesOnlyTheSelectedMessageForItsTopic(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	earlier := logReplyMessage(ctx, t, e, "pricing", "Earlier scope", "Earlier integration scope", -time.Hour)
	anchor := logReplyMessage(ctx, t, e, "pricing", "Re: RE: Pricing", "Selected proposal", 0)
	for i := range 7 {
		logReplyMessage(ctx, t, e, "pricing", "Invoice and dinner", "Later invoice and dinner details", time.Duration(i+1)*time.Hour)
	}
	logReplyMessage(ctx, t, e, "unrelated", "Unrelated", "Other customer secret", 2*time.Hour)
	colleague := e.As(e.Rep1, []ids.UUID{e.Team1}, integration.AdminPerms)
	held := logReplyMessage(colleague, t, e, "pricing", "Private planning", "Hidden colleague note", 2*time.Hour)
	_, err := e.Activities.SetAudience(colleague, ids.From[ids.ActivityKind](ids.UUID(held.Id)), activities.SetAudienceInput{
		Audience: "selected", Members: []activities.AudienceMember{{SubjectType: "user", SubjectID: e.Rep1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	brain := &replyBrainStub{response: model.Response{Text: `{"subject":"Wrong target","body":"Could we confirm the proposal?"}`}}
	drafter := newReplyDrafter(e.Pool, brain, slog.New(slog.DiscardHandler), nil)
	result, err := drafter.DraftEmailWithProvenance(ctx, ids.UUID(anchor.Id), draftfloor.Steering{Intent: "Ask for confirmation"})
	if err != nil {
		t.Fatal(err)
	}
	_, written, _, err := drafter.replyInputs(ctx, ids.UUID(anchor.Id), draftfloor.Steering{})
	if err != nil {
		t.Fatal(err)
	}
	evidence := strings.Join(append(written.Thread, written.Addressee...), "\n")
	if !strings.Contains(evidence, "Later invoice and dinner details") || strings.Contains(evidence, "Other customer secret") || strings.Contains(evidence, "Hidden colleague note") {
		t.Fatalf("language evidence lost its correspondence or audience boundary: %s", evidence)
	}
	if result.Subject != "Re: Pricing" {
		t.Fatalf("reply subject = %q", result.Subject)
	}
	if len(brain.request.Messages) != 1 {
		t.Fatalf("model messages = %d", len(brain.request.Messages))
	}
	content := brain.request.Messages[0].Content
	if !strings.Contains(content, "Selected proposal") || !strings.Contains(content, "Earlier integration scope") || !strings.Contains(content, "earlier_messages") || strings.Contains(content, "Later invoice and dinner details") ||
		strings.Contains(content, "Other customer secret") || strings.Contains(content, "Hidden colleague note") ||
		strings.Contains(content, `"conversation":`) {
		t.Fatalf("selected message and thread isolation lost: %s", content)
	}
	if brain.request.Subjects == nil || !slices.Contains(brain.request.Subjects.Activities, ids.UUID(earlier.Id)) {
		t.Fatal("earlier message was sent to the model without its processing subject")
	}
	if strings.Count(content, "Selected proposal") != 1 || strings.Contains(content, `"thread":"inbound_mail"`) {
		t.Fatalf("outbound anchor duplicated or treated as inbound: %s", content)
	}
	// The anchor's own date, so the gap is sized from a day rather than from
	// the band's name.
	if !strings.Contains(content, `"occurred_at":"2026-09-01T09:00:00Z"`) {
		t.Fatalf("the selected message's date never reached the model: %s", content)
	}
}

func TestAReplyRewriteCarriesTheDraftOnScreenIntoThePrompt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	anchor := logReplyMessage(e.Admin(), t, e, "pricing", "Pricing", "Selected proposal", 0)
	brain := &replyBrainStub{response: model.Response{Text: `{"subject":"Pricing","body":"Shorter."}`}}
	drafter := newReplyDrafter(e.Pool, brain, slog.New(slog.DiscardHandler), nil)
	steering := draftfloor.Steering{Intent: "shorter", RewriteOf: "Hallo Marek, bitte bestätigen Sie die Lieferung."}
	if _, err := drafter.DraftEmailWithProvenance(e.Admin(), ids.UUID(anchor.Id), steering); err != nil {
		t.Fatal(err)
	}
	content := brain.request.Messages[0].Content
	if !strings.Contains(content, `"rewrite_of":"Hallo Marek, bitte bestätigen Sie die Lieferung."`) {
		t.Fatalf("the draft on screen never reached the model: %s", content)
	}
	if !strings.Contains(brain.request.System, "rewrite_of, when present") {
		t.Fatalf("the reply prompt does not say what rewrite_of means: %s", brain.request.System)
	}
	if !strings.Contains(content, `"output_language":"de"`) && !strings.Contains(content, `"language":"de"`) {
		t.Fatalf("a rewrite lost the language of the draft it revises: %s", content)
	}
}

func TestAShortReplyToAnEnglishThreadIsDraftedInEnglishWhateverTheAppLanguage(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	logReplyMessage(ctx, t, e, "pilot", "Pilot", "Thanks for the update, we plan to review the proposal with our team next week and come back to you.", 0)
	anchor := logReplyMessage(ctx, t, e, "pilot", "Pilot", "ok", time.Hour)
	brain := &replyBrainStub{response: model.Response{Text: `{"subject":"Pilot","body":"Great."}`}}
	drafter := newReplyDrafter(e.Pool, brain, slog.New(slog.DiscardHandler), nil)
	drafter.envelope = draftfloor.NewResolver().WithUserLanguage(func(context.Context) string { return "vi" })
	if _, err := drafter.DraftEmailWithProvenance(ctx, ids.UUID(anchor.Id), draftfloor.Steering{}); err != nil {
		t.Fatal(err)
	}
	if content := brain.request.Messages[0].Content; !strings.Contains(content, `"output_language":"en"`) {
		t.Fatalf("the thread's English lost to the app language: %s", content)
	}
}

// A text-only adapter is still governed by the HTTP surface's selected subject.
type plainReplyStub struct{}

func (plainReplyStub) DraftEmail(context.Context, ids.UUID, string) (string, string, error) {
	return "Another subject", "An editable draft", nil
}

func TestReplyEndpointNormalizesTheSubjectForEveryDraftAdapter(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	anchor := logReplyMessage(e.Admin(), t, e, "", "Re: Pricing", "Selected proposal", 0)
	for name, drafter := range map[string]activities.EmailDrafter{
		"deterministic": nil,
		"plain":         plainReplyStub{},
		"provenance":    newReplyDrafter(e.Pool, &replyBrainStub{response: model.Response{Text: `{"subject":"Another subject","body":"Please confirm."}`}}, slog.New(slog.DiscardHandler), nil),
	} {
		t.Run(name, func(t *testing.T) {
			handler := activities.NewHandlers(e.DB()).WithEmailDrafter(drafter)
			response := httptest.NewRecorder()
			request := httptest.NewRequest("POST", "/draft-email", nil).WithContext(e.Admin())
			handler.DraftEmail(response, request, anchor.Id)
			var draft activitiesapi.EmailDraft
			if err := json.Unmarshal(response.Body.Bytes(), &draft); err != nil {
				t.Fatal(err)
			}
			if response.Code != 200 || draft.Subject != "Re: Pricing" || draft.Body == "" {
				t.Fatalf("reply endpoint: status %d, draft %+v", response.Code, draft)
			}
		})
	}
}

func TestAnOldInboundMessageStillDecidesTheReplyLanguageBehindManyNewerOutboundOnes(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	e := o.e
	at := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	german := "Vielen Dank für das Angebot, wir prüfen es mit unserem Team und melden uns nächste Woche bei Ihnen zurück."
	first := o.capture(t, owedMail{
		from: replyCorrespondent, to: o.seat, subject: "Angebot", body: german,
		messageID: "angebot-1@customer.test", at: at, authenticated: true,
	})
	thread := e.WsScalar(t, `SELECT thread_key FROM activity WHERE id = $1`, first)
	var anchor commonapi.Activity
	for i := range 10 {
		anchor = logReplyMessage(e.Admin(), t, e, thread, "Angebot", "ok", time.Duration(i+1)*time.Hour)
	}
	brain := &replyBrainStub{response: model.Response{Text: `{"subject":"Angebot","body":"Gern."}`}}
	drafter := newReplyDrafter(e.Pool, brain, slog.New(slog.DiscardHandler), nil)
	drafter.envelope = draftfloor.NewResolver().WithUserLanguage(func(context.Context) string { return "en" })
	reader := e.As(o.owner, []ids.UUID{e.Team1}, integration.AdminPerms)
	if _, err := drafter.DraftEmailWithProvenance(reader, ids.UUID(anchor.Id), draftfloor.Steering{}); err != nil {
		t.Fatal(err)
	}
	if content := brain.request.Messages[0].Content; !strings.Contains(content, `"output_language":"de"`) {
		t.Fatalf("the older German inbound message was cut before the language was decided: %s", content)
	}
}

func TestAReadableCopiedContactDoesNotSetTheReplyLanguageWhenTheSenderIsPrivate(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	e := o.e
	copied := replyLangContact(t, e, "Anne Copied", "anne@copied.test")
	sender := replyLangContact(t, e, "Dietmar Private", "dietmar@kunde.test")
	at := time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC)
	mail := func(from, cc, id, body string, offset time.Duration) ids.UUID {
		return o.capture(t, owedMail{
			from: from, to: o.seat, cc: cc, subject: "Angebot", body: body,
			messageID: id, inReplyTo: "angebot-root@kunde.test", at: at.Add(offset), authenticated: true,
		})
	}
	mail("anne@copied.test", "", "angebot-1@copied.test",
		"Thanks for the update, we plan to review the proposal with our team next week and come back to you.", 0)
	mail("dietmar@kunde.test", "", "angebot-2@kunde.test",
		"Vielen Dank für das Angebot, wir prüfen es mit unserem Team und melden uns nächste Woche bei Ihnen zurück.", time.Hour)
	anchor := mail("dietmar@kunde.test", "anne@copied.test", "angebot-3@kunde.test", "ok", 2*time.Hour)
	e.MakeCapturePrivate(t, "contact", sender, e.Rep2)

	brain := &replyBrainStub{response: model.Response{Text: `{"subject":"Angebot","body":"Gern."}`}}
	drafter := newReplyDrafter(e.Pool, brain, slog.New(slog.DiscardHandler), nil)
	drafter.envelope = draftfloor.NewResolver().WithUserLanguage(func(context.Context) string { return "en" })
	reader := e.As(o.owner, []ids.UUID{e.Team1}, integration.AdminPerms)
	recipient, err := e.Activities.ReplyRecipientFor(reader, ids.From[ids.ActivityKind](anchor), nil)
	if err != nil || recipient.FullName != "" {
		t.Fatalf("recipient = %+v, err %v; want nobody named: the private sender is the addressee and the copied contact %s is not", recipient, err, copied)
	}
	if _, err := drafter.DraftEmailWithProvenance(reader, anchor, draftfloor.Steering{}); err != nil {
		t.Fatal(err)
	}
	if content := brain.request.Messages[0].Content; !strings.Contains(content, `"output_language":"de"`) {
		t.Fatalf("the copied contact's English mail set the language of a reply to someone else: %s", content)
	}
}

func TestAnOlderInboundMaterialsRequestKeepsItsTopicPastNewerMail(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	e := o.e
	o.contact(t, "Alex Buyer", replyCorrespondent)
	body := "Could you send the product brochure and the approved product images?"
	selected := o.capture(t, owedMail{from: replyCorrespondent, to: o.seat, subject: "Product materials", body: body, messageID: "materials-request@customer.test", at: time.Date(2026, 9, 1, 9, 0, 0, 0, time.UTC), authenticated: true})
	reader := e.As(o.owner, []ids.UUID{e.Team1}, integration.AdminPerms)
	activity, err := e.Activities.GetActivity(reader, ids.From[ids.ActivityKind](selected), storekit.LiveOnly)
	if err != nil {
		t.Fatal(err)
	}
	if activity.ThreadKey == nil {
		t.Fatal("captured mail has no thread key")
	}
	thread := *activity.ThreadKey
	for i := range 7 {
		logReplyMessage(reader, t, e, thread, "Invoice and dinner", "Later invoice and dinner details", time.Duration(i+1)*time.Hour)
	}
	o.capture(t, owedMail{from: replyCorrespondent, to: o.seat, subject: "Invoice and dinner", body: "Guten Tag, bitte bestätigen Sie uns die Rechnungsadresse für die nächste Lieferung und die Einzelheiten zu unserem Abendessen am Freitag.", messageID: "newer-inbound@customer.test", inReplyTo: "materials-request@customer.test", at: time.Date(2026, 9, 2, 9, 0, 0, 0, time.UTC), authenticated: true})
	brain := &replyBrainStub{response: model.Response{Text: `{"subject":"Re: Product materials","body":"Hello Alex,\n\nwhich version of the product brochure and approved product images do you need for your review?"}`}}
	drafter := newReplyDrafter(e.Pool, brain, slog.New(slog.DiscardHandler), nil)
	result, err := drafter.DraftEmailWithProvenance(reader, selected, draftfloor.Steering{Intent: "Answer the materials request"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Subject != "Re: Product materials" {
		t.Fatalf("subject=%q", result.Subject)
	}
	content := brain.request.Messages[0].Content
	if !strings.Contains(content, `"output_language":"en"`) || strings.Contains(content, `"register":"Sie"`) {
		t.Fatalf("an unrelated conversation changed the reply language or register: %s", content)
	}
	if !strings.Contains(content, body) || !strings.Contains(content, `"thread":"inbound_mail"`) || strings.Contains(content, "Later invoice and dinner details") || strings.Contains(content, "Guten Tag, bitte bestätigen Sie uns die Rechnungsadresse für die nächste Lieferung und die Einzelheiten zu unserem Abendessen am Freitag.") {
		t.Fatalf("selected inbound request lost its scope: %s", content)
	}
}

func TestNewerMailInTheSameConversationSuppliesReplyLanguage(t *testing.T) {
	t.Parallel()
	o := setupOwed(t)
	o.contact(t, "Alex Buyer", replyCorrespondent)
	selected := o.capture(t, owedMail{from: replyCorrespondent, to: o.seat, subject: "Product materials", body: replyLangEnglish, messageID: "materials-request@customer.test", at: replyLangStart, authenticated: true})
	o.capture(t, owedMail{from: replyCorrespondent, to: o.seat, subject: "Product materials updated", body: replyLangGerman, messageID: "newer-materials@customer.test", inReplyTo: "materials-request@customer.test", at: replyLangStart.Add(time.Hour), authenticated: true})
	if got := replyLangDraft(t, o.e, selected); got != "de" {
		t.Fatalf("reply language = %q, want the conversation's latest German", got)
	}
}
