// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/companybrief"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/contactbrief"
	"github.com/margince/margince/backend/internal/compose/draftcore"
	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// reply captures one message on the thread rooted at root, through the mail
// parser and the production sink.
func (f *relationshipFixture) reply(t *testing.T, key, root, from, to string, daysAgo int, body ...string) {
	t.Helper()
	headers := []string{
		"From: " + from, "To: " + to, "Subject: Re: " + root,
		"Date: " + f.now.AddDate(0, 0, -daysAgo).Format(time.RFC1123Z),
		"Message-ID: <" + key + "@relationship.test>",
		"In-Reply-To: <" + root + "@relationship.test>", "References: <" + root + "@relationship.test>",
	}
	if len(body) == 0 {
		body = []string{"Content-Type: text/plain; charset=utf-8", "", "Words a human wrote about " + key + ".", ""}
	}
	captureMailVia(t, f.e, f.seat, "gmail", []byte(strings.Join(append(headers, body...), "\r\n")))
}

func (f *relationshipFixture) awaited(t *testing.T, activity ids.UUID) bool {
	t.Helper()
	f.e.WsExec(t, `UPDATE company SET status = 'customer' WHERE id = $1`, f.company)
	rows, _, err := activities.NewStore(f.e.DB()).AwaitingReplies(f.e.As(f.seat, nil, integration.AdminPerms), f.now)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ActivityID == activity {
			return true
		}
	}
	return false
}

// A question the reader sent stays awaited through a calendar answer and a
// delivery report on its thread. The customer's reply settles it. An
// invitation the reader sent awaits nothing.
func TestOnlyAHumansReplySettlesAnAwaitedQuestion(t *testing.T) {
	t.Parallel()
	f := newRelationshipFixture(t)
	question := f.mail(t, "pricing-question", f.seatAddr, f.contactAddr, "", 4)
	invite := f.mail(t, "kickoff-invite", f.seatAddr, f.contactAddr, "", 4, calendarBody("REQUEST")...)
	f.reply(t, "pricing-accepted", "pricing-question", f.contactAddr, f.seatAddr, 2, calendarBody("REPLY")...)
	f.reply(t, "pricing-bounce", "pricing-question", "mailer-daemon@googlemail.com", f.seatAddr, 2)
	if !f.awaited(t, question) {
		t.Fatal("a calendar answer or a delivery report on the thread settled the reader's question")
	}
	if f.awaited(t, invite) {
		t.Fatal("an invitation the reader sent became a follow-up")
	}
	f.reply(t, "pricing-answer", "pricing-question", f.contactAddr, f.seatAddr, 1)
	if f.awaited(t, question) {
		t.Fatal("the customer's own reply did not settle the question")
	}
}

func (f *relationshipFixture) contactPages() *contact360.Service {
	clock := func() time.Time { return f.now }
	return contact360.NewService(f.e.Pool, f.e.Contacts, f.e.Deals, f.e.Projects,
		consent.NewStore(InstallationDB(f.e.Pool)),
		comms.NewStore(InstallationDB(f.e.Pool), clock, activities.NewStore(InstallationDB(f.e.Pool))),
		ai.NewFeedbackStore(InstallationDB(f.e.Pool)), clock)
}

func (f *relationshipFixture) companyPages() *company360.Service {
	return company360.NewService(f.e.Pool, f.e.Contacts, f.e.Deals, f.e.Projects,
		approvals.NewService(InstallationDB(f.e.Pool)), func() time.Time { return f.now })
}

func citesActivity(sentences []crmcontracts.CompanyBriefSentence, activity ids.UUID) bool {
	for _, sentence := range sentences {
		for _, evidence := range sentence.Evidence {
			if ids.UUID(evidence.EntityId) == activity {
				return true
			}
		}
	}
	return false
}

// More automatic mail than the page's timeline holds cannot push the newest
// human message out of the briefs and drafts. They read the rows a human
// wrote before the cap. The page keeps every record.
func TestAutomaticMailPastTheCapLeavesTheHumanMessageInTheBriefs(t *testing.T) {
	t.Parallel()
	f := newRelationshipFixture(t)
	human := f.mail(t, "their-pricing-reply", f.contactAddr, f.seatAddr, "", 30)
	for i := range 26 {
		f.mail(t, "notice-"+string(rune('a'+i)), "Rep via Google Slides <drive-shares-dm-noreply@google.com>", f.contactAddr, f.seatAddr, 20)
	}
	ctx := f.e.Admin()
	contactID, companyID := ids.ContactID{UUID: f.contact}, ids.CompanyID{UUID: f.company}

	page, err := f.contactPages().Assemble(ctx, contactID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range page.Activities.Data {
		if ids.UUID(row.Id) == human {
			t.Fatal("the fixture's notices do not fill the page's timeline; the cap is not exercised")
		}
	}
	brief, err := contactbrief.NewService(f.e.Pool, f.contactPages(), nil, func() string { return "test" }, func() time.Time { return f.now }).Get(ctx, contactID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !citesActivity(brief.Sentences, human) {
		t.Errorf("the contact brief does not cite the human reply behind the notices: %+v", brief.Sentences)
	}
	company, err := companybrief.NewService(f.e.Pool, f.companyPages(), f.e.Contacts, nil, func() string { return "test" }, func() time.Time { return f.now }).Get(ctx, companyID, true)
	if err != nil {
		t.Fatal(err)
	}
	var sentences []crmcontracts.CompanyBriefSentence
	for _, section := range company.Sections {
		sentences = append(sentences, section.Sentences...)
	}
	if !citesActivity(sentences, human) {
		t.Errorf("the company brief does not cite the human reply behind the notices: %+v", company.Sections)
	}
	draftView, err := f.companyPages().AssembleScoped(ctx, companyID, company360.AssembleOptions{WrittenByHumanOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(draftcore.LanguageEvidenceOf(draftView.Activities.Data, f.now, time.UTC), "\n"), "their-pricing-reply") {
		t.Error("the drafting language reads the notices instead of the human reply")
	}

	later := f.mail(t, "their-newer-reply", f.contactAddr, f.seatAddr, "", 1)
	brief, err = contactbrief.NewService(f.e.Pool, f.contactPages(), nil, func() string { return "test" }, func() time.Time { return f.now }).Get(ctx, contactID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !citesActivity(brief.Sentences, later) {
		t.Errorf("the contact brief does not move to the newer human reply: %+v", brief.Sentences)
	}
}

// Synced notes dated ahead, more than the page's timeline holds, cannot push
// the human message out of the contact draft's rows. The page keeps them all.
// A synced source keeps a date a typed note may not have.
func TestPostDatedNotesPastTheCapLeaveTheHumanMessageInTheContactDraft(t *testing.T) {
	t.Parallel()
	f := newRelationshipFixture(t)
	human := f.mail(t, "their-real-question", f.contactAddr, f.seatAddr, "", 30)
	store := activities.NewStore(f.e.DB())
	for i := range 26 {
		ahead, text, system := f.now.AddDate(0, 0, 2+i), "Planned for later "+strconv.Itoa(i), "notes-sync"
		_, _, err := store.LogActivity(f.e.Admin(), activities.LogActivityInput{
			Kind: "note", Body: &text, OccurredAt: &ahead, Source: "capture", SourceSystem: &system, SourceID: &text,
			Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.contact}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	contactID := ids.ContactID{UUID: f.contact}

	page, err := f.contactPages().Assemble(f.e.Admin(), contactID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range page.Activities.Data {
		if ids.UUID(row.Id) == human {
			t.Fatal("the post-dated notes do not fill the page's timeline; the cap is not exercised")
		}
	}
	draftView, err := f.contactPages().AssembleScoped(f.e.Admin(), contactID, contact360.AssembleOptions{WrittenByHumanOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if !citesRow(draftView.Activities.Data, human) {
		t.Errorf("the contact draft's rows lack the human message behind the post-dated notes: %d rows", len(draftView.Activities.Data))
	}
}

func citesRow(rows []crmcontracts.Activity, id ids.UUID) bool {
	for _, row := range rows {
		if ids.UUID(row.Id) == id {
			return true
		}
	}
	return false
}

// The contact brief credits a claim to the contact only when the contact wrote
// the conversation it was read from. A claim read from a colleague's note says
// the record notes it, since no contact wrote it.
func TestTheContactBriefCreditsOnlyTheContactsOwnWords(t *testing.T) {
	t.Parallel()
	f := newRelationshipFixture(t)
	ctx := f.e.Admin()
	contactID := ids.ContactID{UUID: f.contact}
	theirMail := f.mail(t, "go-live-timing", f.contactAddr, f.seatAddr, "", 3,
		"Content-Type: text/plain; charset=utf-8", "", "We must be live before the fourth quarter.", "")
	quote := "Legal will not sign while the analytics vendor is listed."
	note, _, err := f.e.Activities.LogActivity(ctx, activities.LogActivityInput{
		Kind: "note", Subject: new("Call notes"), Body: &quote, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.contact}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, claim := range []contacts.ClaimInput{
		{Kind: "priority", Body: "go-live before the fourth quarter", ActivityID: theirMail, Quote: "We must be live before the fourth quarter."},
		{Kind: "objection", Body: "the analytics vendor on the sub-processor list", ActivityID: ids.UUID(note.Id), Quote: quote},
	} {
		claim.ContactID, claim.Source = contactID, "manual"
		if _, err := f.e.Contacts.RecordConversationClaim(ctx, claim); err != nil {
			t.Fatal(err)
		}
	}

	brief, err := contactbrief.NewService(f.e.Pool, f.contactPages(), nil, func() string { return "test" },
		func() time.Time { return f.now }).Get(ctx, contactID, true)
	if err != nil {
		t.Fatal(err)
	}
	if brief.GeneratedBy != crmcontracts.WrittenByDeterministic {
		t.Fatalf("with no lane the brief is written by %q, want the floor", brief.GeneratedBy)
	}
	prose := briefProse(brief.Sentences)
	for _, want := range []string{
		"Anna Client is focused on go-live before the fourth quarter.",
		"The record notes that Anna Client has the analytics vendor on the sub-processor list still unresolved.",
	} {
		if !strings.Contains(prose, want) {
			t.Errorf("the contact brief does not say %q:\n%s", want, prose)
		}
	}
}

func briefProse(sentences []crmcontracts.CompanyBriefSentence) string {
	texts := make([]string, 0, len(sentences))
	for _, sentence := range sentences {
		texts = append(texts, sentence.Text)
	}
	return strings.Join(texts, "\n")
}
