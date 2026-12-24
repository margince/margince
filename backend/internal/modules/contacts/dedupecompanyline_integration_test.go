// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/freemail"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// colleagues seeds three contacts of different names on one mail domain that
// all hold the number, and answers the third.
func (e *dedupeEnv) colleagues(ctx context.Context, t *testing.T, domain string, phones ...string) (first, third ids.ContactID) {
	t.Helper()
	first = e.seedContact(ctx, t, "Ola Berg", []string{"ola@" + domain}, phones)
	e.seedContact(ctx, t, "Kim Lund", []string{"kim@" + domain}, phones)
	third = e.seedContact(ctx, t, "Zoe Quinn", []string{"zoe@" + domain}, phones)
	return first, third
}

func TestAThirdColleagueOnACompanyLineFilesNoPhonePair(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	first, third := e.colleagues(ctx, t, "companyline-a.example", "+49305550211")
	if pairs := openCandidatePairs(ctx, t, e, entityContact, third.UUID); len(pairs) != 0 {
		t.Fatalf("the third holder of a company line filed %+v", pairs)
	}
	if pairs := openCandidatePairs(ctx, t, e, entityContact, first.UUID); len(pairs) != 1 {
		t.Fatalf("the first two holders filed %+v, want their one pair", pairs)
	}
}

func TestAThirdHolderOnAConsumerDomainStillFilesAPhonePair(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	_, third := e.colleagues(ctx, t, "gmail.com", "+49305550212")
	if pairs := openCandidatePairs(ctx, t, e, entityContact, third.UUID); len(pairs) == 0 {
		t.Fatal("a number shared on a consumer mail domain is no company line, yet nothing was filed")
	}
}

func TestTheCreatePreviewOffersNoReviewForACompanyLine(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	e.seedContact(ctx, t, "Ola Berg", []string{"ola@companyline-b.example"}, []string{"+49305550213"})
	e.seedContact(ctx, t, "Kim Lund", []string{"kim@companyline-b.example"}, []string{"+49305550213"})
	actor, ok := principal.Actor(ctx)
	if !ok {
		t.Fatal("missing actor")
	}
	preview := func(email string) *ids.ContactID {
		t.Helper()
		got, err := e.store.PreviewContactCreationForActor(ctx, CreateContactInput{
			FullName: "Zoe Quinn", Source: "manual",
			Emails: []ContactEmailInput{{Email: email, EmailType: "work", IsPrimary: true}},
			Phones: []ContactPhoneInput{{Phone: "+49305550213", PhoneType: "mobile", IsPrimary: true}},
		}, actor)
		if err != nil {
			t.Fatal(err)
		}
		return got.ReviewContactID
	}
	if got := preview("zoe@companyline-b.example"); got != nil {
		t.Fatalf("a third colleague on the company line was offered a review of %s", got)
	}
	if got := preview("zoe@elsewhere-b.example"); got == nil {
		t.Fatal("a contact on another domain sharing the number must still be offered the review")
	}
}

func TestTheWorkspaceConsumerListReachesTheEditRecheck(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	_, third := e.colleagues(ctx, t, "companyline-c.example", "+49305550214")
	if pairs := openCandidatePairs(ctx, t, e, entityContact, third.UUID); len(pairs) != 0 {
		t.Fatalf("the company line filed %+v before the list changed", pairs)
	}
	e.store.WithConsumerMail(func(context.Context, pgx.Tx) (*freemail.Matcher, error) {
		return freemail.New([]string{"companyline-c.example"}, nil), nil
	})
	rename := "Zoe Quinn-Lee"
	if _, err := e.store.UpdateContact(ctx, third, UpdateContactInput{FullName: &rename}); err != nil {
		t.Fatal(err)
	}
	if pairs := openCandidatePairs(ctx, t, e, entityContact, third.UUID); len(pairs) == 0 {
		t.Fatal("the workspace list calls the domain consumer mail, so the edit re-check must file the shared number")
	}
}

// A colleague's shared number is a company line until the workspace calls the
// domain consumer mail. Every employment write after that must file the pair.
func TestTheWorkspaceConsumerListReachesTheEmploymentRechecks(t *testing.T) {
	t.Parallel()
	const domain = "companyline-e.example"
	for name, prepare := range map[string]func(*testing.T, *dedupeEnv, context.Context, ids.ContactID) (write func() error){
		"relationship create": func(t *testing.T, e *dedupeEnv, ctx context.Context, third ids.ContactID) func() error {
			employer := mustEmployer(t, e, "Zed Works GmbH")
			return func() error {
				_, err := e.store.CreateRelationship(ctx, CreateRelationshipInput{
					Kind: employmentKind, ContactID: &third, CompanyID: &employer, Source: "manual",
				})
				return err
			}
		},
		"company merge": func(t *testing.T, e *dedupeEnv, ctx context.Context, third ids.ContactID) func() error {
			retired, survivor := mustEmployer(t, e, "Zed Works GmbH"), mustEmployer(t, e, "Quartz Holding AG")
			employ(t, e, third, retired)
			return func() error {
				_, err := e.store.MergeCompany(ctx, retired, survivor, nil)
				return err
			}
		},
		"unarchive": func(t *testing.T, e *dedupeEnv, ctx context.Context, third ids.ContactID) func() error {
			if _, err := e.store.ArchiveContact(ctx, third, nil); err != nil {
				t.Fatalf("archive: %v", err)
			}
			return func() error {
				return e.store.tx(ctx, func(tx pgx.Tx) error {
					_, err := e.store.RestoreContactTx(ctx, tx, third, nil, pairRestore)
					return err
				})
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setupDedupe(t)
			actor, ok := principal.Actor(e.as())
			if !ok {
				t.Fatal("missing actor")
			}
			actor.Permissions.Objects[contactEntity] = principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true}
			ctx := principal.WithActor(e.as(), actor)
			_, third := e.colleagues(ctx, t, domain, "+49305550217")
			write := prepare(t, e, ctx, third)
			if pairs := openCandidatePairs(ctx, t, e, entityContact, third.UUID); len(pairs) != 0 {
				t.Fatalf("the company line filed %+v before the list changed", pairs)
			}
			e.store.WithConsumerMail(func(context.Context, pgx.Tx) (*freemail.Matcher, error) {
				return freemail.New([]string{domain}, nil), nil
			})
			if err := write(); err != nil {
				t.Fatal(err)
			}
			if pairs := openCandidatePairs(ctx, t, e, entityContact, third.UUID); len(pairs) == 0 {
				t.Fatal("the workspace list calls the domain consumer mail, so the re-check must file the shared number")
			}
		})
	}
}

func TestTheRecheckPointsAKeptPairAtTheNumberThatKeepsIt(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	const lineNumber, ownNumber = "+49305550215", "+49305550216"
	e.seedContact(ctx, t, "Ola Berg", []string{"ola@companyline-d.example"}, []string{lineNumber, ownNumber})
	e.seedContact(ctx, t, "Kim Lund", []string{"kim@companyline-d.example"}, []string{lineNumber, ownNumber})
	e.seedContact(ctx, t, "Zoe Quinn", []string{"zoe@companyline-d.example"}, []string{lineNumber})
	if got := e.recheck(t); got.Closed != 0 {
		t.Fatalf("a pair with a number of its own was closed: %+v", got)
	}
	var left string
	err := e.store.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT evidence->0->>'left_value' FROM dedupe_candidate
			WHERE entity_type = 'contact' AND evidence->0->>'field' = 'phone'`).Scan(&left)
	})
	if err != nil || left != ownNumber {
		t.Fatalf("the kept pair shows %q (error %v), want %s", left, err, ownNumber)
	}
}

func TestTheRecheckKeepsANamePairThatNowSharesANumber(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.as()
	left := e.seedContact(ctx, t, "Mia Schulz", []string{"mia@name-a.example"}, nil)
	right := e.seedContact(ctx, t, "Mia Schulz", []string{"mia@name-b.example"}, nil)
	phones := []ContactPhoneInput{{Phone: "+49305550217", PhoneType: "mobile", IsPrimary: true}}
	for _, id := range []ids.ContactID{left, right} {
		if _, err := e.store.UpdateContact(ctx, id, UpdateContactInput{Phones: phones}); err != nil {
			t.Fatal(err)
		}
	}
	renamed := "Evan Karl"
	if _, err := e.store.UpdateContact(ctx, right, UpdateContactInput{FullName: &renamed}); err != nil {
		t.Fatal(err)
	}
	if got := e.recheck(t); got.Closed != 0 {
		t.Fatalf("a pair that shares a number was closed with its names: %+v", got)
	}
}
