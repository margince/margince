// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contact360_test

// The account card asks "This may be done" about the claim the contact page
// asks about. It keeps the answer in the contact page's store.

import (
	"context"
	"maps"
	"reflect"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/company360"
	"github.com/margince/margince/backend/internal/compose/contact360"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// contactPageAsOf is the contact page service reading as of now.
func contactPageAsOf(e *recordfixture.Env, now time.Time) *contact360.Service {
	return contact360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects, consent.NewStore(e.DB()),
		comms.NewStore(e.DB(), func() time.Time { return now }, activities.NewStore(e.DB())), ai.NewFeedbackStore(e.DB()), func() time.Time { return now })
}

func contactMoment(as context.Context, t *testing.T, svc *contact360.Service, contactID ids.ContactID) commonapi.ContactMoment {
	t.Helper()
	page, err := svc.Assemble(as, contactID)
	if err != nil || page.Moment == nil {
		t.Fatalf("assembling the contact page: %v (moment %v)", err, page.Moment)
	}
	return *page.Moment
}

// promiseAtAccount is a promise thread whose contact works at an account, and
// our later reply on the thread, read a day after it.
func promiseAtAccount(t *testing.T) (*recordfixture.Env, recordfixture.PromiseThread, ids.CompanyID, ids.UUID, time.Time) {
	t.Helper()
	e, p, company := promiseThreadAtAccount(t)
	reply := e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))
	return e, p, company, reply, p.SentAt.AddDate(0, 0, 7)
}

// promiseThreadAtAccount is a promise thread whose contact works at an account,
// with no mail after the promise.
func promiseThreadAtAccount(t *testing.T) (*recordfixture.Env, recordfixture.PromiseThread, ids.CompanyID) {
	t.Helper()
	e := recordfixture.Setup(t)
	p := e.SeedPromiseThread(t)
	company := ids.From[ids.CompanyKind](e.SeedCompany(t, "Kunde GmbH", &e.AdminUser))
	if _, err := e.Contacts.CreateRelationship(e.Admin(), contacts.CreateRelationshipInput{Kind: "employment", ContactID: &p.Contact, CompanyID: &company, IsCurrentPrimary: new(true), Source: "manual"}); err != nil {
		t.Fatalf("employing the contact: %v", err)
	}
	return e, p, company
}

// accountPageAsOf is the company page service reading as of now, keeping its
// Not yet to Done? where the contact page keeps it, as the API wires it.
func accountPageAsOf(e *recordfixture.Env, now time.Time) *company360.Service {
	return company360.NewService(e.Pool, e.Contacts, e.Deals, e.Projects, approvals.NewService(e.DB()), func() time.Time { return now }).
		WithDoneAnswers(contactPageAsOf(e, now))
}

func accountMoment(ctx context.Context, t *testing.T, svc *company360.Service, company ids.CompanyID) commonapi.ContactMoment {
	t.Helper()
	page, err := svc.Assemble(ctx, company)
	if err != nil || page.Moment == nil {
		t.Fatalf("assembling the company page: %v (moment %v)", err, page.Moment)
	}
	return *page.Moment
}

func TestTheAccountCardAsksDoneAndNotYetBringsThePromiseBack(t *testing.T) {
	t.Parallel()
	e, p, company, reply, now := promiseAtAccount(t)
	svc := accountPageAsOf(e, now)
	asked := accountMoment(e.Admin(), t, svc, company)
	if asked.MayBeDone == nil || ids.UUID(asked.MayBeDone.PromiseId) != ids.UUID(p.Claim.Id) || ids.UUID(asked.MayBeDone.EmailActivityId) != reply {
		t.Fatalf("the account card did not ask about the reply: %+v", asked)
	}
	if err := svc.DismissSuggestion(e.Admin(), company, asked.EvidenceFingerprint, nil); err != nil {
		t.Fatalf("answering Not yet: %v", err)
	}
	if plain := accountMoment(e.Admin(), t, svc, company); plain.MayBeDone != nil || plain.Rule != commonapi.ContactMomentRuleOpenPromise {
		t.Fatalf("Not yet did not bring the plain promise back: %+v", plain)
	}
}

// An agent reads the account card as its user left it, and what it puts away its
// user finds put away.
func TestAnAgentSharesItsUsersSetAsidesOnTheAccountCard(t *testing.T) {
	t.Parallel()
	e, _, company, _, now := promiseAtAccount(t)
	svc := accountPageAsOf(e, now)
	agent := e.AgentFor(t, e.AdminUser, nil, testworkspace.AdminPerms)
	asked := accountMoment(agent, t, svc, company)
	if asked.MayBeDone == nil {
		t.Fatalf("the agent's card did not ask about the reply: %+v", asked)
	}
	if err := svc.DismissSuggestion(e.Admin(), company, asked.EvidenceFingerprint, nil); err != nil {
		t.Fatalf("the user answering Not yet: %v", err)
	}
	plain := accountMoment(agent, t, svc, company)
	if plain.MayBeDone != nil || plain.Rule != commonapi.ContactMomentRuleOpenPromise {
		t.Fatalf("the agent's card ignored its user's Not yet: %+v", plain)
	}
	if err := svc.DismissSuggestion(agent, company, plain.EvidenceFingerprint, nil); err != nil {
		t.Fatalf("the agent setting the promise aside: %v", err)
	}
	for name, ctx := range map[string]context.Context{"the agent": agent, "its user": e.Admin()} {
		page, err := svc.Assemble(ctx, company)
		if err != nil {
			t.Fatalf("assembling the company page: %v", err)
		}
		if got := page.Moment; got != nil && got.Rule == commonapi.ContactMomentRuleOpenPromise {
			t.Errorf("%s still reads the promise the agent set aside: %+v", name, got)
		}
	}
}

// The account card and the contact page ask one question about one claim, so
// a Not yet on either page puts it away on both.
func TestNotYetToDoneOnOnePageHoldsOnTheOther(t *testing.T) {
	t.Parallel()
	for _, answeredOn := range []string{"the account card", "the contact page"} {
		t.Run(answeredOn, func(t *testing.T) {
			e, p, company, _, now := promiseAtAccount(t)
			account, contactPage := accountPageAsOf(e, now), contactPageAsOf(e, now)
			asked, onContact := accountMoment(e.Admin(), t, account, company), contactMoment(e.Admin(), t, contactPage, p.Contact)
			if asked.MayBeDone == nil || asked.ClaimKey != onContact.ClaimKey || asked.EvidenceFingerprint != onContact.EvidenceFingerprint {
				t.Fatalf("the pages do not ask one question: account %+v, contact %+v", asked, onContact)
			}
			var err error
			if answeredOn == "the account card" {
				err = account.DismissSuggestion(e.Admin(), company, asked.EvidenceFingerprint, nil)
			} else {
				err = contactPage.DismissMoment(e.Admin(), p.Contact, contactsapi.DismissContactMomentRequest{
					ClaimKey: onContact.ClaimKey, EvidenceFingerprint: onContact.EvidenceFingerprint,
				})
			}
			if err != nil {
				t.Fatalf("answering Not yet on %s: %v", answeredOn, err)
			}
			if got := accountMoment(e.Admin(), t, account, company); got.MayBeDone != nil {
				t.Errorf("the account card still asks after Not yet on %s: %+v", answeredOn, got.MayBeDone)
			}
			if got := contactMoment(e.Admin(), t, contactPage, p.Contact); got.MayBeDone != nil {
				t.Errorf("the contact page still asks after Not yet on %s: %+v", answeredOn, got.MayBeDone)
			}
		})
	}
}

// One claim, and the mail that follows it, raises the same question on both
// pages, or none on either.
func TestBothPagesAskDoneAboutTheSameClaims(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		later func(t *testing.T, e *recordfixture.Env, p recordfixture.PromiseThread)
		asks  bool
	}{
		{"our reply on the thread", func(t *testing.T, e *recordfixture.Env, p recordfixture.PromiseThread) {
			e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))
		}, true},
		{"only their reply on the thread", func(t *testing.T, e *recordfixture.Env, p recordfixture.PromiseThread) {
			e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "inbound", p.SentAt.AddDate(0, 0, 6))
		}, false},
		{"our mail on another thread", func(t *testing.T, e *recordfixture.Env, p recordfixture.PromiseThread) {
			e.LogThreadMail(e.Admin(), t, p.Contact, "thread-other", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))
		}, false},
		{"no later mail", func(*testing.T, *recordfixture.Env, recordfixture.PromiseThread) {}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, p, company := promiseThreadAtAccount(t)
			c.later(t, e, p)
			now := p.SentAt.AddDate(0, 0, 7)
			onAccount := accountMoment(e.Admin(), t, accountPageAsOf(e, now), company)
			onContact := contactMoment(e.Admin(), t, contactPageAsOf(e, now), p.Contact)
			if asked := onAccount.MayBeDone != nil; asked != c.asks {
				t.Fatalf("the account card asks %v, want %v: %+v", asked, c.asks, onAccount)
			}
			if asked := onContact.MayBeDone != nil; asked != c.asks {
				t.Fatalf("the contact page asks %v, want %v: %+v", asked, c.asks, onContact)
			}
			if c.asks && !sameQuestion(onAccount, onContact) {
				t.Errorf("the pages ask different questions: account %+v, contact %+v", onAccount, onContact)
			}
		})
	}
}

// sameQuestion is whether two pages ask one question: one key, fingerprint,
// promise, mail evidence and Done.
func sameQuestion(a, b commonapi.ContactMoment) bool {
	return a.ClaimKey == b.ClaimKey && a.EvidenceFingerprint == b.EvidenceFingerprint && a.Headline == b.Headline &&
		*a.MayBeDone == *b.MayBeDone && len(a.Evidence) == 2 && len(b.Evidence) == 2 &&
		a.Evidence[0].Type == b.Evidence[0].Type && reflect.DeepEqual(a.Evidence[0].Id, b.Evidence[0].Id) &&
		reflect.DeepEqual(a.Evidence[1], b.Evidence[1]) && reflect.DeepEqual(a.RecommendedAction, b.RecommendedAction)
}

// A promise task asks on the page of the recipient our mail reached, as the
// company page's row asks it. It asks on no other page that lists the task,
// and never a reader who may not complete it.
func TestATaskAsksOnlyTheRecipientOurMailReachedAndAReaderWhoMayCompleteIt(t *testing.T) {
	t.Parallel()
	e, p, company := promiseThreadAtAccount(t)
	jonas := e.SeedThreadContact(t, "Jonas Kunde", "jonas@kunde.example")
	cc := e.SeedThreadContact(t, "Carla Kunde", "carla@kunde.example")
	task := e.SeedPromiseTask(t, p, jonas, cc)
	e.ClaimPromiseFor(t, p, task, jonas)
	reply := e.LogThreadMail(e.Admin(), t, p.Contact, "thread-listing", p.Address, "outbound", p.SentAt.AddDate(0, 0, 6))
	now := p.SentAt.AddDate(0, 0, 7)
	contactPage := contactPageAsOf(e, now)

	asked := contactMoment(e.Admin(), t, contactPage, p.Contact)
	if asked.MayBeDone == nil || asked.MayBeDone.PromiseType != commonapi.ContactMomentMayBeDonePromiseTypeTask ||
		ids.UUID(asked.MayBeDone.PromiseId) != task || ids.UUID(asked.MayBeDone.EmailActivityId) != reply {
		t.Fatalf("the reached recipient's page did not ask about the task: %+v", asked)
	}
	account, err := accountPageAsOf(e, now).Assemble(e.Admin(), company)
	if err != nil {
		t.Fatal(err)
	}
	var row *commonapi.WorklistMayBeDone
	for _, step := range account.NextSteps.Data {
		if ids.UUID(step.ActivityId) == task {
			row = step.MayBeDone
		}
	}
	if row == nil || row.ClaimKey != asked.ClaimKey || row.EvidenceFingerprint != asked.EvidenceFingerprint ||
		row.EmailActivityId != asked.MayBeDone.EmailActivityId || ids.UUID(row.ContactId) != p.Contact.UUID {
		t.Errorf("the company row asks %+v, the contact page %+v", row, asked)
	}

	for name, contact := range map[string]ids.ContactID{"a recipient the mail did not reach": jonas, "a contact only linked to the task": cc} {
		if got := contactMoment(e.Admin(), t, contactPage, contact); got.MayBeDone != nil || !citesTask(got, task) {
			t.Errorf("%s: the page asked, or drew no task card: %+v", name, got)
		}
	}

	readOnly := testworkspace.AdminPerms
	readOnly.RoleKeys = nil
	readOnly.Objects = maps.Clone(testworkspace.AdminPerms.Objects)
	readOnly.Objects["activity"] = principal.ObjectGrant{Read: true}
	// The task's own holder, so the card is theirs to draw, on a role that may not complete it.
	if got := contactMoment(e.As(e.AdminUser, nil, readOnly), t, contactPage, p.Contact); got.MayBeDone != nil || !citesTask(got, task) {
		t.Errorf("a reader who may not complete the task was offered Done, or drew no task card: %+v", got)
	}
}

func citesTask(moment commonapi.ContactMoment, task ids.UUID) bool {
	return len(moment.Evidence) > 0 && moment.Evidence[0].Id != nil && ids.UUID(*moment.Evidence[0].Id) == task
}
