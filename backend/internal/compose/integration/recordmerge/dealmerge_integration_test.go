// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package recordmerge

// The deal merge over a real Postgres, with offers and stakeholders written
// through the stores that own them.

import (
	"context"
	"errors"
	"maps"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/compose/weekly"
	"github.com/margince/margince/backend/internal/modules/collections"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/recordmerge"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

type dealFixtureIDs struct {
	pipeline ids.PipelineID
	open     ids.StageID
}

var dealFixtures sync.Map

// openMergeDeal creates an open deal on a company. The default pipeline is seeded
// once per environment, because seeding it twice is refused.
func openMergeDeal(t *testing.T, e *integration.Env, name string, company ids.UUID) ids.UUID {
	t.Helper()
	fixture, ok := dealFixtures.Load(e)
	if !ok {
		pipeline, open, _ := integration.DealFixture(t, e)
		fixture, _ = dealFixtures.LoadOrStore(e, dealFixtureIDs{pipeline, open})
	}
	fx := fixture.(dealFixtureIDs)
	companyID := ids.From[ids.CompanyKind](company)
	d, err := e.Deals.CreateDeal(mergeAdmin(e), deals.CreateDealInput{
		Name: name, PipelineID: fx.pipeline, StageID: fx.open, CompanyID: &companyID, Source: "manual",
	})
	if err != nil {
		t.Fatalf("creating deal %q: %v", name, err)
	}
	return ids.UUID(d.Id)
}

// mergeAdmin is the harness admin plus the offer grants a deal's offers need.
func mergeAdmin(e *integration.Env) context.Context {
	perms := testworkspace.AdminPerms
	perms.Objects = maps.Clone(testworkspace.AdminPerms.Objects)
	perms.Objects["offer"] = principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true}
	return e.As(e.AdminUser, nil, perms)
}

// twoDealsOnOneCompany seeds the merge's usual pair: a source and a target
// that name the same company.
func twoDealsOnOneCompany(t *testing.T, e *integration.Env) (company ids.UUID, source, target ids.DealID) {
	t.Helper()
	company = e.SeedCompany(t, "Merge Works GmbH", nil)
	source = ids.From[ids.DealKind](openMergeDeal(t, e, "Duplicate", company))
	target = ids.From[ids.DealKind](openMergeDeal(t, e, "Original", company))
	return company, source, target
}

func addStakeholder(t *testing.T, e *integration.Env, deal ids.DealID, contact ids.UUID) {
	t.Helper()
	contactID := ids.From[ids.ContactKind](contact)
	if _, err := e.Contacts.CreateRelationship(mergeAdmin(e), contacts.CreateRelationshipInput{
		Kind: "deal_stakeholder", ContactID: &contactID, DealID: &deal, Source: "manual",
	}); err != nil {
		t.Fatalf("adding a stakeholder: %v", err)
	}
}

func TestDealMergeMovesTheFactsAndLeavesThePathOnTheLoser(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := mergeAdmin(e)
	_, source, target := twoDealsOnOneCompany(t, e)
	shared, only := e.SeedContact(t, "Shared Buyer", nil), e.SeedContact(t, "Only On Duplicate", nil)
	addStakeholder(t, e, source, shared)
	addStakeholder(t, e, source, only)
	addStakeholder(t, e, target, shared)
	offer, err := e.Deals.CreateOffer(admin, source, deals.CreateOfferInput{Currency: "EUR", Source: "manual"})
	if err != nil {
		t.Fatalf("create offer on the duplicate: %v", err)
	}
	historyBefore := e.WsCount(t, `SELECT count(*) FROM deal_stage_history WHERE deal_id = $1`, source)
	survivorHistory := e.WsCount(t, `SELECT count(*) FROM deal_stage_history WHERE deal_id = $1`, target)

	survivor, err := e.Deals.MergeDeal(admin, source, target, nil)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if ids.UUID(survivor.Id) != target.UUID {
		t.Fatalf("survivor = %s, want the target %s", survivor.Id, target)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM offer WHERE deal_id = $1 AND id = $2`, target, ids.UUID(offer.Id)); n != 1 {
		t.Errorf("the duplicate's offer sits on the survivor %d times, want once", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM relationship WHERE deal_id = $1`, source); n != 0 {
		t.Errorf("%d stakeholder edges still name the merged-away deal", n)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM relationship WHERE deal_id = $1 AND archived_at IS NULL`, target); n != 2 {
		t.Errorf("the survivor has %d live stakeholders, want 2: the shared buyer once and the duplicate's own", n)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM deal_stage_history WHERE deal_id = $1`, source); got != historyBefore {
		t.Errorf("the merged-away deal has %d stage history rows, want its own %d: the path stays with the deal that took it", got, historyBefore)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM deal_stage_history WHERE deal_id = $1`, target); got != survivorHistory {
		t.Errorf("the survivor has %d stage history rows, want its own %d: a copied history reads as a younger deal", got, survivorHistory)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM deal WHERE id = $1 AND archived_at IS NOT NULL AND merged_into_id = $2`, source, target); n != 1 {
		t.Errorf("the merged-away deal is not archived with its pointer to the survivor")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE action = 'merge' AND entity_id IN ($1, $2)`, source, target); n != 2 {
		t.Errorf("merge audit rows = %d, want one on each deal", n)
	}
	assertMergedAwayDealWriteShape(t, source.UUID, target.UUID)
}

// assertMergedAwayDealWriteShape reads the deal.merged event on the merged-away
// deal, the audit row its trace names and that deal's row. One transaction
// wrote all three, and the event points at the survivor.
func assertMergedAwayDealWriteShape(t *testing.T, source, target ids.UUID) {
	t.Helper()
	var rowXact, auditXact, eventXact, auditAction, mergedInto string
	if err := testworkspace.OwnerConn(t).QueryRow(context.Background(), `
		SELECT d.xmin::text, a.xmin::text, a.action, o.xmin::text, o.envelope #>> '{payload,merged_into_id}'
		  FROM event_outbox o
		  JOIN audit_log a ON a.id::text = o.envelope #>> '{trace,audit_log_id}'
		  JOIN deal d ON d.id = a.entity_id AND a.entity_type = 'deal'
			 AND a.entity_id::text = o.envelope #>> '{entity,id}'
		 WHERE o.envelope->>'type' = 'deal.merged' AND o.envelope #>> '{entity,id}' = $1::text`, source).Scan(
		&rowXact, &auditXact, &auditAction, &eventXact, &mergedInto); err != nil {
		t.Fatalf("reading the deal.merged event with its audit row and the merged-away deal: %v", err)
	}
	if auditAction != "merge" || mergedInto != target.String() {
		t.Errorf("deal.merged sits beside a %q audit row and names survivor %s, want merge into %s",
			auditAction, mergedInto, target)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("the merged-away deal, audit and event were written by transactions %s, %s and %s; they must be one",
			rowXact, auditXact, eventXact)
	}
}

func TestDealMergeRefusesWhatCannotJoin(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := mergeAdmin(e)
	_, source, target := twoDealsOnOneCompany(t, e)

	var self *recordmerge.MergeSelfError
	if _, err := e.Deals.MergeDeal(admin, source, source, nil); !errors.As(err, &self) {
		t.Errorf("a self-merge → %v, want MergeSelfError", err)
	}

	otherCompany := e.SeedCompany(t, "Another Buyer AG", nil)
	elsewhere := ids.From[ids.DealKind](openMergeDeal(t, e, "Elsewhere", otherCompany))
	var refused *deals.MergeRefusedError
	if _, err := e.Deals.MergeDeal(admin, elsewhere, target, nil); !errors.As(err, &refused) || refused.Code != "different_company" {
		t.Errorf("deals of two companies → %v, want MergeRefusedError different_company", err)
	}

	e.WsExec(t, `UPDATE deal SET legal_hold = true WHERE id = $1`, source)
	if _, err := e.Deals.MergeDeal(admin, source, target, nil); !errors.As(err, &refused) || refused.Code != "legal_hold" {
		t.Errorf("a same-company deal under legal hold → %v, want MergeRefusedError legal_hold", err)
	}
	e.WsExec(t, `UPDATE deal SET legal_hold = false WHERE id = $1`, source)

	if _, err := e.Deals.MergeDeal(admin, source, target, nil); err != nil {
		t.Fatalf("merge: %v", err)
	}
	var already *recordmerge.AlreadyMergedError
	if _, err := e.Deals.MergeDeal(admin, source, target, nil); !errors.As(err, &already) || already.IntoID != target.UUID {
		t.Errorf("merging the same source again → %v, want AlreadyMergedError naming the survivor", err)
	}
	third := ids.From[ids.DealKind](openMergeDeal(t, e, "Third", e.SeedCompany(t, "Third Co", nil)))
	var dead *recordmerge.MergedTargetError
	if _, err := e.Deals.MergeDeal(admin, third, source, nil); !errors.As(err, &dead) {
		t.Errorf("merging into a merged-away deal → %v, want MergedTargetError", err)
	}
}

func TestDealMergeMovesTheLosersPinnedOffer(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	_, source, target := twoDealsOnOneCompany(t, e)
	offer, err := e.Deals.CreateOffer(mergeAdmin(e), source, deals.CreateOfferInput{Currency: "EUR", Source: "manual"})
	if err != nil {
		t.Fatalf("create offer: %v", err)
	}
	e.WsExec(t, `UPDATE deal SET arr_source_offer_id = $2, expected_arr_minor = 1200, currency = 'EUR' WHERE id = $1`, source, ids.UUID(offer.Id))

	if _, err := e.Deals.MergeDeal(mergeAdmin(e), source, target, nil); err != nil {
		t.Fatalf("merging a deal whose recurring revenue is pinned to its own offer: %v", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM offer WHERE id = $1 AND deal_id = $2`, ids.UUID(offer.Id), target); n != 1 {
		t.Errorf("the pinned offer did not move to the survivor")
	}
}

func TestAMergedAwayDealCannotBeRestored(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	_, source, target := twoDealsOnOneCompany(t, e)
	if _, err := e.Deals.MergeDeal(mergeAdmin(e), source, target, nil); err != nil {
		t.Fatalf("merge: %v", err)
	}
	err := e.DB().Tx(mergeAdmin(e), func(tx pgx.Tx) error {
		with := storekit.RestoreWith{
			Erased: func(context.Context, pgx.Tx, ids.UUID) (bool, error) { return false, nil },
			Links:  collections.ArchivedLinkRestore(),
		}
		_, err := e.Deals.RestoreDealTx(mergeAdmin(e), tx, source, nil, with)
		return err
	})
	var refusal *storekit.RestoreRefusal
	if !errors.As(err, &refusal) || refusal.Reason != storekit.RestoreMerged {
		t.Fatalf("restoring a merged-away deal → %v, want a RestoreMerged refusal", err)
	}
}

// Two merges of one pair in opposite directions share one pair lock. One wins
// and the other finds its source or target gone.
func TestTwoOppositeDealMergesLeaveOneWinner(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	_, a, b := twoDealsOnOneCompany(t, e)
	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, pair := range [][2]ids.DealID{{a, b}, {b, a}} {
		wg.Go(func() {
			_, results[i] = e.Deals.MergeDeal(mergeAdmin(e), pair[0], pair[1], nil)
		})
	}
	wg.Wait()
	wins := 0
	for _, err := range results {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("opposite merges answered %v and %v, want exactly one success", results[0], results[1])
	}
	if n := e.WsCount(t, `SELECT count(*) FROM deal WHERE merged_into_id IS NOT NULL AND id IN ($1, $2)`, a, b); n != 1 {
		t.Errorf("%d deals are merged away, want exactly 1", n)
	}
}

// An accepted offer that moved with the merge prices the deal that carries on,
// and never the merged-away one it came from.
func TestAnOfferMovedByTheMergeRepricesTheSurvivorOnly(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	admin := mergeAdmin(e)
	_, source, target := twoDealsOnOneCompany(t, e)
	description, price, taxRate := "Implementation", int64(10000), "19.00"
	created, err := e.Deals.CreateOffer(admin, source, deals.CreateOfferInput{
		Currency: "EUR", Source: "manual",
		LineItems: []deals.OfferLineInputRow{{Description: &description, Quantity: "1", UnitPriceMinor: &price, TaxRate: &taxRate}},
	})
	if err != nil {
		t.Fatalf("create offer: %v", err)
	}
	offer := ids.From[ids.OfferKind](ids.UUID(created.Id))
	if _, err := e.Deals.MergeDeal(admin, source, target, nil); err != nil {
		t.Fatalf("merge: %v", err)
	}
	if _, err := e.Deals.SendOffer(admin, offer, nil); err != nil {
		t.Fatalf("send offer: %v", err)
	}
	if _, err := e.Deals.AcceptOffer(admin, offer, nil); err != nil {
		t.Fatalf("accept offer: %v", err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM deal WHERE id = $1 AND amount_minor = 10000`, target); n != 1 {
		t.Errorf("the survivor was not priced by the moved offer")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM deal WHERE id = $1 AND amount_minor IS NULL`, source); n != 1 {
		t.Errorf("the merged-away deal was repriced by an offer it no longer holds")
	}
}

// The weekly funnel and the stage cohort read stage entries through one query.
// A merged-away duplicate's entry would count one opportunity twice.
func TestAMergedAwayDealLeavesTheStageEntriesTheReportsCount(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	_, source, target := twoDealsOnOneCompany(t, e)
	entries := func(deal ids.DealID) int {
		return e.WsCount(t, `SELECT count(*) FROM (`+weekly.StageEntriesSQL("now() - interval '1 day'", "now() + interval '1 day'", "true")+`) s WHERE s.deal_id = $1`, deal)
	}
	if entries(source) == 0 {
		t.Fatal("the duplicate has no stage entry before the merge, so this test proves nothing")
	}
	if _, err := e.Deals.MergeDeal(mergeAdmin(e), source, target, nil); err != nil {
		t.Fatalf("merge: %v", err)
	}
	if got := entries(source); got != 0 {
		t.Errorf("the merged-away deal still has %d stage entries in the funnel's query", got)
	}
	if entries(target) == 0 {
		t.Errorf("the survivor lost its own stage entry")
	}
}

// A target that does not exist answers the conflict an unseen one answers, so a
// merge cannot be used to ask which ids exist. Every seat reads every deal, so a
// colleague's deal is read-only to the rep and the refusal says so.
func TestAMergeIntoAMissingTargetAnswersLikeOneUnseen(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	_, source, target := twoDealsOnOneCompany(t, e)
	e.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, source, e.Rep1)
	rep := e.As(e.Rep1, nil, principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"deal": {Read: true, Update: true}},
		RowScope: principal.RowScopeOwn,
	})
	_, missing := e.Deals.MergeDeal(rep, source, ids.New[ids.DealKind](), nil)
	if !errors.Is(missing, apperrors.ErrConflict) {
		t.Fatalf("merge into a missing deal → %v, want a conflict", missing)
	}
	_, readOnly := e.Deals.MergeDeal(rep, source, target, nil)
	fault, ok := errors.AsType[apperrors.MessageFault](readOnly)
	if !ok || !errors.Is(readOnly, apperrors.ErrPermissionDenied) {
		t.Fatalf("merge into a colleague's deal → %v, want permission-denied with a reason", readOnly)
	}
	if code, _ := fault.MessageFault(); code != "merge_target_read_only" {
		t.Fatalf("merge into a colleague's deal answered code %q, want merge_target_read_only", code)
	}
	one := e.SeedContact(t, "Merge Subject", nil)
	_, err := e.Contacts.MergeContact(e.Admin(), ids.From[ids.ContactKind](one), ids.New[ids.ContactKind](), nil)
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("contact merge into a missing target → %v, want the same conflict", err)
	}
}

// A merge archives its source for good, so a write share on a colleague's deal
// merges it no more than it archives it. Once the rep owns it, the same merge
// goes through.
func TestAWriteShareDoesNotMergeAColleaguesDealAway(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	_, source, target := twoDealsOnOneCompany(t, e)
	e.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, source, e.Rep3)
	e.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, target, e.Rep1)
	e.WsExec(t, `INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by)
		VALUES ('deal', $1, 'user', $2, 'write', $3)`, source, e.Rep1, e.Rep3)
	rep := e.As(e.Rep1, nil, principal.Permissions{
		Objects:  map[string]principal.ObjectGrant{"deal": {Read: true, Update: true}},
		RowScope: principal.RowScopeOwn,
	})

	_, err := e.Deals.MergeDeal(rep, source, target, nil)
	fault, ok := httperr.Classify(err)
	if !ok || !errors.Is(err, apperrors.ErrPermissionDenied) || fault.Code != "archive_owner_required" {
		t.Fatalf("merging a colleague's shared deal away → %v (%+v), want archive_owner_required", err, fault)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM deal WHERE id = $1 AND archived_at IS NULL AND merged_into_id IS NULL`, source); n != 1 {
		t.Fatal("the refused merge archived the colleague's deal")
	}

	e.WsExec(t, `UPDATE deal SET owner_id = $2 WHERE id = $1`, source, e.Rep1)
	if _, err := e.Deals.MergeDeal(rep, source, target, nil); err != nil {
		t.Fatalf("merging the rep's own deal into another of theirs: %v", err)
	}
}

// Each owning module moves its own rows through its seam. For every table the
// case seeds a row on the duplicate and merges. It then asserts that nothing
// names the duplicate, the survivor holds the row and the owner audited it.
func TestEachOwnersSeamMovesItsRowsAndAuditsThem(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company, source, target := twoDealsOnOneCompany(t, e)
	project, err := e.Projects.CreateProject(mergeAdmin(e), projects.CreateProjectInput{
		Name: "Merge delivery", Source: "manual", CompanyID: ids.From[ids.CompanyKind](company), DealID: &source,
	})
	if err != nil {
		t.Fatalf("create project on the duplicate: %v", err)
	}
	connection, room, link := ids.NewV7(), ids.NewV7(), ids.NewV7()
	e.WsExec(t, `INSERT INTO deal_room (id, deal_id, title, source, captured_by) VALUES ($1, $2, 'Room', 'manual', 'human:x')`, room, source)
	e.WsExec(t, `INSERT INTO channel_connection (id, provider, channel_id, channel_label, address, credential_ref, status, connected_by)
		VALUES ($1, 'dispact', 'team', 'Margince', 'https://chat.test', 'ref', 'connected', $2)`, connection, e.Rep1)
	e.WsExec(t, `INSERT INTO chat_link (id, connection_id, provider, channel_slug, channel_name, deal_id, project_id, linked_by)
		VALUES ($1, $2, 'dispact', 'merge', 'Merge', $3, $4, $5)`, link, connection, source, ids.UUID(project.Id), e.Rep1)
	contact := e.SeedContact(t, "Seam Buyer", nil)
	addStakeholder(t, e, source, contact)

	if _, err := e.Deals.MergeDeal(mergeAdmin(e), source, target, nil); err != nil {
		t.Fatalf("merge: %v", err)
	}
	for _, c := range []struct{ table, column, entity string }{
		{"deal_room", "deal_id", "deal_room"},
		{"chat_link", "deal_id", "chat_link"},
		{"relationship", "deal_id", "relationship"},
	} {
		if n := e.WsCount(t, `SELECT count(*) FROM `+c.table+` WHERE `+c.column+` = $1`, source); n != 0 {
			t.Errorf("%s: %d rows still name the merged-away deal", c.table, n)
		}
		if n := e.WsCount(t, `SELECT count(*) FROM `+c.table+` WHERE `+c.column+` = $1`, target); n != 1 {
			t.Errorf("%s: the survivor holds %d moved rows, want 1", c.table, n)
		}
		if n := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type = $1 AND action = 'update'
			AND after->>$2 = $3`, c.entity, c.column, target.String()); n != 1 {
			t.Errorf("%s: %d audit rows record the move, want 1", c.table, n)
		}
	}
	if n := e.WsCount(t, `SELECT count(*) FROM chat_link WHERE id = $1 AND project_id IS NULL`, link); n != 1 {
		t.Errorf("the chat link kept the merged-away deal's project instead of the survivor's (none)")
	}
	if n := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1 AND action = 'merge'
		AND after->'moved_by_owner'->>'deal_room' = '1'`, source); n != 1 {
		t.Errorf("the deal's merge audit row does not list what the owners moved")
	}
}
