// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The pipeline board draws each card from the row Home shows for the deal.

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestTheBoardRowsEqualTheHomeRowsOfTheSameDeals(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)
	asked := e.SeedDeal(t, "Asked for a quote", pipeline, open, &e.Rep1)
	ownerTask(t, e, asked, e.Rep1, "Send the reference list", now.Add(24*time.Hour))
	mail.ask(asked, "Could you send me the quote? Thanks.", sent)
	quiet := e.SeedDeal(t, "Nothing new", pipeline, open, &e.Rep1)
	mail.classify(now)
	x.recompute(t, []ids.UUID{asked, quiet})
	home := homeRowsOf(homeDealsAt(t, e, x.perms, now))

	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
	got, err := svc.HomeDealRows(e.As(e.Rep1, []ids.UUID{e.Team1}, x.perms), []ids.UUID{quiet, asked})
	if err != nil {
		t.Fatal(err)
	}
	board := homeRowsOf(briefapi.HomeDeals{Deals: got.Deals})
	if len(board) != 2 {
		t.Fatalf("the board read %d rows for two deals", len(board))
	}
	for name, deal := range map[string]ids.UUID{"a deal in Act now": asked, "a waiting deal": quiet} {
		want, have := home[deal], board[deal]
		want.Rank, have.Rank = 0, 0
		if !reflect.DeepEqual(have, want) {
			t.Errorf("%s: the board row differs from the Home row\n board: %+v\n home:  %+v", name, have, want)
		}
	}
	if home[asked].State != commonapi.HomeDealRowStateActNow {
		t.Fatalf("the fixture deal is %q, so the comparison proves nothing", home[asked].State)
	}
}

func TestTheBoardRowOfAColleaguesDealHasNoActionAndKeepsTheMask(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	x := newStoredEnv(t, e, now)
	deal := e.SeedDeal(t, "Rep one's deal", pipeline, open, &e.Rep1)
	archived := e.SeedDeal(t, "Archived", pipeline, open, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET amount_minor = 250000, currency = 'EUR' WHERE id = $1`, deal)
	e.WsExec(t, `UPDATE deal SET archived_at = now() WHERE id = $1`, archived)
	x.recompute(t, []ids.UUID{deal})
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskAlways}}
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })

	got, err := svc.HomeDealRows(e.As(e.Rep2, []ids.UUID{e.Team1}, perms), []ids.UUID{deal, archived, ids.NewV7()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Deals) != 1 || ids.UUID(got.Deals[0].Id) != deal {
		t.Fatalf("the colleague got %d rows, want the one open deal: %+v", len(got.Deals), got.Deals)
	}
	row := got.Deals[0]
	if row.Action != nil {
		t.Errorf("a colleague who does not own the deal got the action %+v", row.Action)
	}
	if row.ReaderRole != commonapi.HomeDealRowReaderRoleViewer {
		t.Errorf("the colleague's role is %q, want viewer", row.ReaderRole)
	}
	if row.Amount != nil && row.Amount.AmountMinor != nil {
		t.Errorf("the masked amount is on the row: %+v", row.Amount)
	}
	if row.AmountMasked == nil || !*row.AmountMasked {
		t.Error("the row does not say the amount is masked")
	}
}

// A deal is read by every seat of the workspace, so the row scope narrows no
// deal row. The company is another grant: without company:read the row names
// no company, whatever the scope.
func TestTheBoardRowsFollowTheDealGrantAndHideACompanyTheReaderMayNotRead(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	own := e.SeedDeal(t, "Rep two's own", pipeline, open, &e.Rep2)
	teammate := e.SeedDeal(t, "Rep one's", pipeline, open, &e.Rep1)
	other := e.SeedDeal(t, "Rep three's", pipeline, open, &e.Rep3)
	company := e.SeedCompany(t, "Account", &e.Rep3)
	e.WsExec(t, `UPDATE deal SET company_id = $2 WHERE id = $1`, other, company)
	newStoredEnv(t, e, now).recompute(t, []ids.UUID{own, teammate, other})
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })

	for _, c := range []struct {
		name        string
		scope       principal.RowScope
		teams       []ids.UUID
		want        []ids.UUID
		noCompany   bool
		wantCompany bool
	}{
		{"own scope", principal.RowScopeOwn, []ids.UUID{e.Team1}, []ids.UUID{own, teammate, other}, false, true},
		{"team scope", principal.RowScopeTeam, []ids.UUID{e.Team1}, []ids.UUID{own, teammate, other}, false, true},
		{"every row", principal.RowScopeAll, []ids.UUID{e.Team1}, []ids.UUID{own, teammate, other}, false, true},
		{"no company grant", principal.RowScopeTeam, []ids.UUID{e.Team1}, []ids.UUID{own, teammate, other}, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			perms := integration.AccountRepPerms
			perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
			perms.RowScope = c.scope
			if c.noCompany {
				delete(perms.Objects, "company")
			}
			got, err := svc.HomeDealRows(e.As(e.Rep2, c.teams, perms), []ids.UUID{own, teammate, other})
			if err != nil {
				t.Fatal(err)
			}
			var have []ids.UUID
			for _, row := range got.Deals {
				have = append(have, ids.UUID(row.Id))
				if ids.UUID(row.Id) == other && (row.Company != nil) != c.wantCompany {
					t.Errorf("the company is shown %v, want %v", row.Company != nil, c.wantCompany)
				}
			}
			slices.SortFunc(have, func(a, b ids.UUID) int { return strings.Compare(a.String(), b.String()) })
			want := slices.Clone(c.want)
			slices.SortFunc(want, func(a, b ids.UUID) int { return strings.Compare(a.String(), b.String()) })
			if !slices.Equal(have, want) {
				t.Fatalf("rows for %v, want %v", have, want)
			}
		})
	}
}

func TestTheBoardRowShowsEachMoneyFieldOnlyWhenItsMaskAllowsIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	deal := e.SeedDeal(t, "Priced", pipeline, open, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET amount_minor = 250000, currency = 'EUR' WHERE id = $1`, deal)
	newStoredEnv(t, e, now).recompute(t, []ids.UUID{deal})
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })

	for _, c := range []struct {
		field                          string
		wantAmount, wantCurrency, flag bool
	}{
		{"amount_minor", false, false, true},
		{"currency", true, false, false},
		{"amount_minor_base", true, true, false},
	} {
		t.Run(c.field, func(t *testing.T) {
			perms := integration.AccountRepPerms
			perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
			perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: c.field, Condition: principal.MaskAlways}}
			got, err := svc.HomeDealRows(e.As(e.Rep1, []ids.UUID{e.Team1}, perms), []ids.UUID{deal})
			if err != nil || len(got.Deals) != 1 {
				t.Fatalf("rows %+v, error %v", got.Deals, err)
			}
			row := got.Deals[0]
			haveAmount := row.Amount != nil && row.Amount.AmountMinor != nil
			haveCurrency := row.Amount != nil && row.Amount.Currency != nil
			haveFlag := row.AmountMasked != nil && *row.AmountMasked
			if haveAmount != c.wantAmount || haveCurrency != c.wantCurrency || haveFlag != c.flag {
				t.Errorf("mask on %s: amount %v currency %v masked-flag %v, want %v %v %v",
					c.field, haveAmount, haveCurrency, haveFlag, c.wantAmount, c.wantCurrency, c.flag)
			}
		})
	}
}

func TestTheBoardRowNamesNoEvidenceOrContactTheReaderMayNotRead(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)
	deal := e.SeedDeal(t, "Asked for a quote", pipeline, open, &e.Rep1)
	mail.ask(deal, "Could you send me the quote? Thanks.", sent)
	mail.classify(now)
	x.recompute(t, []ids.UUID{deal})
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })

	for _, c := range []struct {
		name    string
		without string
		check   func(commonapi.HomeDealRow) string
	}{
		{"no activity grant", "activity", func(r commonapi.HomeDealRow) string {
			if r.Source.Ref != nil || r.Source.Party != nil {
				return fmt.Sprintf("the row cites evidence %+v", r.Source)
			}
			return ""
		}},
		{"no contact grant", "contact", func(r commonapi.HomeDealRow) string {
			if r.Contact != nil {
				return "the row names a contact"
			}
			if r.Action != nil && r.Action.Label.Object != nil {
				return "the action names a contact the reader may not read: " + *r.Action.Label.Object
			}
			return ""
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			perms := x.perms
			perms.Objects = maps.Clone(x.perms.Objects)
			delete(perms.Objects, c.without)
			got, err := svc.HomeDealRows(e.As(e.Rep1, []ids.UUID{e.Team1}, perms), []ids.UUID{deal})
			if err != nil || len(got.Deals) != 1 {
				t.Fatalf("rows %+v, error %v", got.Deals, err)
			}
			if problem := c.check(got.Deals[0]); problem != "" {
				t.Error(problem)
			}
		})
	}
}

func TestTheBoardRowsAreRefusedWithoutTheDealReadGrant(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	deal := e.SeedDeal(t, "Rep one's deal", pipeline, open, &e.Rep1)
	perms := allRowsPerms()
	delete(perms.Objects, "deal")
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC) })

	got, err := svc.HomeDealRows(e.As(e.Rep2, []ids.UUID{e.Team1}, perms), []ids.UUID{deal})
	if !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a reader without deal:read got %+v and error %v, want a refusal", got, err)
	}
}

func TestTheBoardRowsCostTheSameStatementsForTwoDealsAndForThirty(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	now := time.Date(2026, 9, 14, 10, 0, 0, 0, time.UTC)
	var all []ids.UUID
	for i := range 30 {
		all = append(all, e.SeedDeal(t, fmt.Sprintf("Board %d", i), pipeline, open, &e.Rep1))
	}
	x := newStoredEnv(t, e, now)
	x.recompute(t, all)
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, x.perms)
	cost := func(dealIDs []ids.UUID) (int64, int) {
		if _, err := svc.HomeDealRows(ctx, dealIDs); err != nil {
			t.Fatal(err)
		}
		database.ForgetInstallationProof(e.Pool)
		metered, meter := database.WithStatementMeter(ctx)
		got, err := svc.HomeDealRows(metered, dealIDs)
		if err != nil {
			t.Fatal(err)
		}
		return meter.Cost().Statements, len(got.Deals)
	}
	small, smallRows := cost(all[:2])
	large, largeRows := cost(slices.Clone(all))
	t.Logf("two deals: %d statements for %d rows; thirty deals: %d statements for %d rows", small, smallRows, large, largeRows)
	if smallRows != 2 || largeRows != 30 {
		t.Fatalf("the rows read were %d and %d, want 2 and 30", smallRows, largeRows)
	}
	if small != large {
		t.Errorf("the read cost %d statements for two deals and %d for thirty", small, large)
	}
}

// The row shows the buyer's main number beside the call control.
// The number goes through the contact's own field masks.
// A reader who may not see the contact's numbers gets no number on the row.
// `has_phone` still says that one is on file.
func TestTheHomeRowShowsTheBuyersMainNumberUnlessAMaskWithholdsIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)
	deal := e.SeedDeal(t, "Asked for a quote", pipeline, open, &e.Rep1)
	mail.ask(deal, "Could you send me the quote? Thanks.", sent)
	mail.classify(now)
	e.WsExec(t, `INSERT INTO contact_phone (contact_id, phone, phone_type, is_primary, position, source, captured_by)
		VALUES ($1, '+4930111111', 'work', false, 0, 'manual', 'user:test'),
		       ($1, '+4930222222', 'mobile', true, 1, 'manual', 'user:test')`, mail.contact)
	x.recompute(t, []ids.UUID{deal})
	svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })

	for _, c := range []struct {
		name  string
		masks []principal.FieldMask
		want  string
	}{
		{"no mask", nil, "+4930222222"},
		{"the phone numbers are masked", []principal.FieldMask{{Object: "contact", Field: "phones", Condition: principal.MaskAlways}}, ""},
		{"the phone field is masked", []principal.FieldMask{{Object: "contact", Field: "phone", Condition: principal.MaskAlways}}, ""},
		{"an unrelated field is masked", []principal.FieldMask{{Object: "contact", Field: "title", Condition: principal.MaskAlways}}, "+4930222222"},
	} {
		t.Run(c.name, func(t *testing.T) {
			perms := x.perms
			perms.FieldMasks = c.masks
			got, err := svc.HomeDealRows(e.As(e.Rep1, []ids.UUID{e.Team1}, perms), []ids.UUID{deal})
			if err != nil || len(got.Deals) != 1 || got.Deals[0].Contact == nil {
				t.Fatalf("rows %+v, error %v", got.Deals, err)
			}
			contact := got.Deals[0].Contact
			if !contact.HasPhone {
				t.Error("has_phone is false although a number is on file")
			}
			switch {
			case c.want == "" && contact.Phone != nil:
				t.Errorf("the masked number %q is on the row", *contact.Phone)
			case c.want != "" && (contact.Phone == nil || *contact.Phone != c.want):
				t.Errorf("the row shows %v, want the main number %q", contact.Phone, c.want)
			}
		})
	}
}

// Two numbers can tie on primary, position and creation time, since one
// statement writes both. They still have one main number.
// Home and the contact page name the same one.
// The page lists the numbers in the order Home picks from.
func TestHomeAndTheContactPageNameTheSameMainPhoneWhenNumbersTie(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	pipeline, open, _ := integration.DealFixture(t, e)
	mail := newHomeMail(t, e, e.Rep1)
	sent := time.Date(2026, 9, 14, 8, 0, 0, 0, time.UTC)
	now := sent.Add(2 * time.Hour)
	x := newStoredEnv(t, e, now)
	deal := e.SeedDeal(t, "Asked for a quote", pipeline, open, &e.Rep1)
	mail.ask(deal, "Could you send me the quote? Thanks.", sent)
	mail.classify(now)
	for _, primary := range []bool{false, true} { // one number may be primary; with none, all tie
		e.WsExec(t, `DELETE FROM contact_phone WHERE contact_id = $1`, mail.contact)
		e.WsExec(t, `INSERT INTO contact_phone (contact_id, phone, phone_type, is_primary, position, source, captured_by)
			VALUES ($1, '+4930555555', 'work', false, 0, 'manual', 'user:test'),
			       ($1, '+4930444444', 'work', $2, 0, 'manual', 'user:test')`, mail.contact, primary)
		x.recompute(t, []ids.UUID{deal})
		svc := compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return now })
		got, err := svc.HomeDealRows(e.As(e.Rep1, []ids.UUID{e.Team1}, x.perms), []ids.UUID{deal})
		if err != nil || len(got.Deals) != 1 || got.Deals[0].Contact == nil || got.Deals[0].Contact.Phone == nil {
			t.Fatalf("rows %+v, error %v", got.Deals, err)
		}
		page, err := e.Contacts.GetContact(e.Admin(), integration.ContactIDOf(mail.contact), storekit.LiveOnly)
		if err != nil || page.Phones == nil || len(*page.Phones) != 2 {
			t.Fatalf("the contact page lists %+v, error %v", page.Phones, err)
		}
		// The page's choice is the first primary number, else the first listed.
		main := (*page.Phones)[0].Phone
		for _, p := range *page.Phones {
			if p.IsPrimary {
				main = p.Phone
				break
			}
		}
		if *got.Deals[0].Contact.Phone != main {
			t.Errorf("primary=%v: Home shows %q, the contact page picks %q", primary, *got.Deals[0].Contact.Phone, main)
		}
	}
}
