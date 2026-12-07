// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Winning a deal turns into what its partner earned, through the real writer,
// the real outbox envelope, and the real consumer.
//
// The envelope is READ BACK OUT of event_outbox rather than hand-built, because
// the thing most likely to break this feature is the payload: the accrual is
// priced entirely from what deal.stage_changed carries, and a test that
// constructs its own envelope would keep passing after the emitter stopped
// putting the partner, the attribution or the frozen rate in it.

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/commissions"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// commissionAdminPerms is the seat this suite acts as: the ledger and the
// records it is derived from, unbounded. The harness's own AdminPerms carries
// neither `partner` nor `commission`, and a suite that quietly ran without them
// would report a permission failure as a missing accrual.
var commissionAdminPerms = principal.Permissions{
	RoleKeys: []string{"admin"},
	Objects: map[string]principal.ObjectGrant{
		"partner":    {Create: true, Read: true, Update: true, Delete: true},
		"commission": {Create: true, Read: true, Update: true, Delete: true},
		"company":    {Create: true, Read: true, Update: true, Delete: true},
		"deal":       {Create: true, Read: true, Update: true, Delete: true},
		// Winning a deal freezes its FX rate, which reads the installation's
		// base currency.
		"installation_settings": {Read: true},
	},
	RowScope: principal.RowScopeAll,
}

// accrualFixture is a partner on a known tier, a deal that names them, and the
// stages needed to win and reopen it.
type accrualFixture struct {
	deal    ids.DealID
	partner ids.CompanyID
	won     ids.StageID
	open    ids.StageID
	ledger  *commissions.Store
	gen     *compose.CommissionGen
}

func seedAccrualFixture(t *testing.T, e *Env, tier string) accrualFixture {
	t.Helper()
	pipeline, open, won := DealFixture(t, e)
	admin := e.As(e.AdminUser, nil, commissionAdminPerms)

	partnerCompany := companyIDOf(e.SeedCompany(t, "Northgate Partners", nil))
	if _, err := e.Contacts.UpsertPartner(admin, contacts.UpsertPartnerInput{
		CompanyID:   partnerCompany,
		PartnerRole: "consulting",
		MarginTier:  &tier,
	}); err != nil {
		t.Fatalf("making the company a partner on %s: %v", tier, err)
	}

	deal := ids.From[ids.DealKind](e.SeedDeal(t, "Northgate rollout", pipeline, open, &e.Rep1))
	amount := int64(100_000)
	currency := "EUR"
	if _, err := e.Deals.UpdateDeal(admin, deal, deals.UpdateDealInput{
		PartnerCompanyID: &partnerCompany,
		AmountMinor:      &amount,
		Currency:         &currency,
	}); err != nil {
		t.Fatalf("pricing the deal and naming its partner: %v", err)
	}

	ledger := commissions.NewStore(e.DB())
	return accrualFixture{
		deal: deal, partner: partnerCompany, won: won, open: open, ledger: ledger,
		gen: compose.NewCommissionGen(e.Pool, ledger,
			contacts.NewStore(e.DB()), slog.New(slog.DiscardHandler)),
	}
}

// winAndDeliver wins the deal and hands the consumer the envelope the win
// actually emitted. It returns that envelope so a caller can deliver it twice.
func winAndDeliver(t *testing.T, e *Env, fx accrualFixture) kevents.Envelope {
	t.Helper()
	if _, err := e.Deals.AdvanceDeal(e.As(e.AdminUser, nil, commissionAdminPerms), fx.deal, deals.AdvanceDealInput{
		ToStageID: fx.won, WonWithoutContractReason: WonByImport(),
	}); err != nil {
		t.Fatalf("winning the deal: %v", err)
	}
	env := lastStageChanged(t, e, fx.deal)
	if err := fx.gen.HandleEvent(context.Background(), env); err != nil {
		t.Fatalf("the accrual consumer refused the win: %v", err)
	}
	return env
}

// lastStageChanged reads the most recent deal.stage_changed envelope this deal
// emitted, exactly as the relay would hand it to a subscriber.
func lastStageChanged(t *testing.T, e *Env, deal ids.DealID) kevents.Envelope {
	t.Helper()
	var raw []byte
	err := e.DB().Tx(context.Background(), func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(),
			`SELECT envelope FROM event_outbox
			  WHERE envelope->>'type' = 'deal.stage_changed'
			    AND envelope->'entity'->>'id' = $1::text
			  ORDER BY created_at DESC, id DESC LIMIT 1`, deal).Scan(&raw)
	})
	if err != nil {
		t.Fatalf("reading the stage-change envelope the win emitted: %v", err)
	}
	var env kevents.Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decoding the envelope: %v", err)
	}
	return env
}

// liveEntries lists the entries a deal carries that have not been voided.
func liveEntries(t *testing.T, e *Env, fx accrualFixture) []int64 {
	t.Helper()
	page, err := fx.ledger.List(e.As(e.AdminUser, nil, commissionAdminPerms), commissions.ListInput{DealID: &fx.deal})
	if err != nil {
		t.Fatalf("listing the ledger: %v", err)
	}
	var amounts []int64
	for _, entry := range page.Data {
		if string(entry.Status) != commissions.StatusVoid {
			amounts = append(amounts, entry.AmountMinor)
		}
	}
	return amounts
}

func TestWinningAPartnerDealAccruesAtTheTierRate(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedAccrualFixture(t, e, "tier2_20")

	winAndDeliver(t, e, fx)

	got := liveEntries(t, e, fx)
	if len(got) != 1 {
		t.Fatalf("live entries = %d, want exactly one accrual", len(got))
	}
	// 20% of 100_000 minor units, in integer arithmetic.
	if got[0] != 20_000 {
		t.Errorf("amount_minor = %d, want 20000 (tier2_20 of 100000)", got[0])
	}
}

// The replay guard is the stored trigger_event_id, not the Redis dedupe cache
// in front of it — so delivering the SAME envelope twice must not pay twice.
func TestARedeliveredWinDoesNotAccrueTwice(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedAccrualFixture(t, e, "tier1_15")

	env := winAndDeliver(t, e, fx)
	if err := fx.gen.HandleEvent(context.Background(), env); err != nil {
		t.Fatalf("redelivering the same win: %v", err)
	}

	if got := liveEntries(t, e, fx); len(got) != 1 {
		t.Errorf("live entries = %d after the same event was delivered twice, want 1", len(got))
	}
}

// The case the one-live-entry index CANNOT catch: an old win's envelope is
// redelivered after its entry was voided. With no live entry in the way, the
// only thing standing between a partner and a second payment for the same win
// is the stored trigger_event_id.
func TestAWinRedeliveredAfterItsEntryWasVoidedDoesNotPayAgain(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedAccrualFixture(t, e, "tier2_20")
	admin := e.As(e.AdminUser, nil, commissionAdminPerms)

	env := winAndDeliver(t, e, fx)
	if _, err := fx.ledger.ReverseForDeal(admin, fx.deal, "cancelled by hand"); err != nil {
		t.Fatalf("voiding the accrual: %v", err)
	}
	if got := liveEntries(t, e, fx); len(got) != 0 {
		t.Fatalf("live entries = %v after the void, want none", got)
	}

	if err := fx.gen.HandleEvent(context.Background(), env); err != nil {
		t.Fatalf("redelivering the win after the void: %v", err)
	}

	if got := liveEntries(t, e, fx); len(got) != 0 {
		t.Errorf("live entries = %v — the voided win accrued again, so the same deal is paid twice", got)
	}
}

func TestReopeningAWonDealReversesWhatItEarned(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedAccrualFixture(t, e, "tier3_25")
	winAndDeliver(t, e, fx)

	if _, err := e.Deals.AdvanceDeal(e.As(e.AdminUser, nil, commissionAdminPerms), fx.deal, deals.AdvanceDealInput{ToStageID: fx.open}); err != nil {
		t.Fatalf("reopening the deal: %v", err)
	}
	if err := fx.gen.HandleEvent(context.Background(), lastStageChanged(t, e, fx.deal)); err != nil {
		t.Fatalf("the consumer refused the reopen: %v", err)
	}

	if got := liveEntries(t, e, fx); len(got) != 0 {
		t.Errorf("live entries = %v after the win was undone, want none — the money is reversed", got)
	}
	// The original is not deleted: a reader must still see what was earned and
	// that it was taken back.
	page, err := fx.ledger.List(e.As(e.AdminUser, nil, commissionAdminPerms), commissions.ListInput{DealID: &fx.deal})
	if err != nil {
		t.Fatalf("listing the ledger after the reversal: %v", err)
	}
	if len(page.Data) < 2 {
		t.Errorf("ledger holds %d rows, want the voided original AND its reversal", len(page.Data))
	}
}

// Whether a sourced win earns commission must not depend on when the event is
// delivered. A deal archived after its win and before the accrual still accrues.
func TestAWinWhoseDealWasArchivedBeforeDeliveryStillAccrues(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedAccrualFixture(t, e, "tier2_20")
	admin := e.As(e.AdminUser, nil, commissionAdminPerms)
	if _, err := e.Deals.AdvanceDeal(admin, fx.deal, deals.AdvanceDealInput{
		ToStageID: fx.won, WonWithoutContractReason: WonByImport(),
	}); err != nil {
		t.Fatalf("winning the deal: %v", err)
	}
	if _, err := e.Deals.ArchiveDeal(admin, fx.deal, nil); err != nil {
		t.Fatalf("archiving the won deal: %v", err)
	}

	if err := fx.gen.HandleEvent(context.Background(), lastStageChanged(t, e, fx.deal)); err != nil {
		t.Fatalf("the consumer refused a win on an archived deal: %v", err)
	}
	// Counted in the table: the ledger's list hides an archived deal's entries
	// until the deal is restored, and restoring must find the entry there.
	if n := e.WsCount(t, `SELECT count(*) FROM commission_entry
		WHERE deal_id = $1 AND status <> 'void' AND amount_minor = 20000`, fx.deal); n != 1 {
		t.Errorf("%d accruals of 20000 exist on a deal archived before delivery, want 1", n)
	}
}

// An archived partner keeps what it earned on a deal it sourced. Archiving the
// partner company before the win is priced must not turn it into "no tier".
func TestAWinWhosePartnerWasArchivedBeforeDeliveryStillAccrues(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedAccrualFixture(t, e, "tier2_20")
	admin := e.As(e.AdminUser, nil, commissionAdminPerms)
	if _, err := e.Deals.AdvanceDeal(admin, fx.deal, deals.AdvanceDealInput{
		ToStageID: fx.won, WonWithoutContractReason: WonByImport(),
	}); err != nil {
		t.Fatalf("winning the deal: %v", err)
	}
	if _, err := e.Contacts.ArchiveCompany(admin, fx.partner, nil); err != nil {
		t.Fatalf("archiving the partner company: %v", err)
	}

	if err := fx.gen.HandleEvent(context.Background(), lastStageChanged(t, e, fx.deal)); err != nil {
		t.Fatalf("the consumer refused a win whose partner was archived: %v", err)
	}
	if got := liveEntries(t, e, fx); len(got) != 1 || got[0] != 20_000 {
		t.Errorf("live entries = %v for a partner archived before delivery, want [20000]", got)
	}
}

// A partner with no tier has no arrangement, so there is nothing to pay. The
// win must still be recorded as won — a refusal here would wedge the consumer
// group on a deal that will never become accruable by itself.
func TestAWinForAPartnerWithNoTierAccruesNothingAndDoesNotFail(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	pipeline, open, won := DealFixture(t, e)
	admin := e.As(e.AdminUser, nil, commissionAdminPerms)
	partnerCompany := companyIDOf(e.SeedCompany(t, "Untiered Partners", nil))
	if _, err := e.Contacts.UpsertPartner(admin, contacts.UpsertPartnerInput{
		CompanyID: partnerCompany, PartnerRole: "consulting",
	}); err != nil {
		t.Fatalf("making the company a partner with no tier: %v", err)
	}
	deal := ids.From[ids.DealKind](e.SeedDeal(t, "Untiered rollout", pipeline, open, &e.Rep1))
	amount := int64(50_000)
	currency := "EUR"
	if _, err := e.Deals.UpdateDeal(admin, deal, deals.UpdateDealInput{
		PartnerCompanyID: &partnerCompany, AmountMinor: &amount, Currency: &currency,
	}); err != nil {
		t.Fatalf("pricing the deal: %v", err)
	}
	ledger := commissions.NewStore(e.DB())
	gen := compose.NewCommissionGen(e.Pool, ledger, contacts.NewStore(e.DB()), slog.New(slog.DiscardHandler))

	if _, err := e.Deals.AdvanceDeal(admin, deal, deals.AdvanceDealInput{
		ToStageID: won, WonWithoutContractReason: WonByImport(),
	}); err != nil {
		t.Fatalf("winning the deal: %v", err)
	}
	if err := gen.HandleEvent(context.Background(), lastStageChanged(t, e, deal)); err != nil {
		t.Fatalf("a win that earns nothing must not fail the consumer: %v", err)
	}

	page, err := ledger.List(admin, commissions.ListInput{DealID: &deal})
	if err != nil {
		t.Fatalf("listing the ledger: %v", err)
	}
	if len(page.Data) != 0 {
		t.Errorf("ledger holds %d rows for a partner with no tier, want none", len(page.Data))
	}
}

// The ledger's own lifecycle, end to end. It had no coverage at all, and the
// write it runs named a column commission_entry does not have — so approve and
// pay failed on every entry, and only the reopen sweep (which locks and applies
// under its own filter) ever worked.
func TestAnAccrualIsApprovedThenPaid(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	fx := seedAccrualFixture(t, e, "tier2_20")
	admin := e.As(e.AdminUser, nil, commissionAdminPerms)

	winAndDeliver(t, e, fx)
	page, err := fx.ledger.List(admin, commissions.ListInput{DealID: &fx.deal})
	if err != nil || len(page.Data) != 1 {
		t.Fatalf("ledger after the win: %v %+v", err, page.Data)
	}
	entry := ids.From[ids.CommissionEntryKind](ids.UUID(page.Data[0].Id))
	assertCommissionWriteShape(t, entry.UUID, "commission.accrued", "accrue")

	approved, err := fx.ledger.Decide(admin, entry, commissions.DecideInput{Decision: commissions.DecisionApprove})
	if err != nil {
		t.Fatalf("approving the accrual: %v", err)
	}
	if string(approved.Status) != commissions.StatusApproved {
		t.Fatalf("status after approve = %q, want approved", approved.Status)
	}
	assertCommissionWriteShape(t, entry.UUID, "commission.decided", "approve")
	paid, err := fx.ledger.Decide(admin, entry, commissions.DecideInput{Decision: commissions.DecisionPay})
	if err != nil {
		t.Fatalf("paying the approved accrual: %v", err)
	}
	if string(paid.Status) != commissions.StatusPaid {
		t.Errorf("status after pay = %q, want paid", paid.Status)
	}
	assertCommissionWriteShape(t, entry.UUID, "commission.decided", "pay")
	// Paying an entry twice is refused by the lifecycle, not by the row gate.
	if _, err := fx.ledger.Decide(admin, entry, commissions.DecideInput{Decision: commissions.DecisionPay}); err == nil {
		t.Error("paying an already-paid entry succeeded")
	}
}

// assertCommissionWriteShape reads the entry's newest event of one type, the
// audit row its trace names and the entry row. One transaction wrote all three,
// and the audit row records the act on the entry.
func assertCommissionWriteShape(t *testing.T, entry ids.UUID, eventType, action string) {
	t.Helper()
	var rowXact, auditXact, eventXact, auditAction string
	if err := OwnerConn(t).QueryRow(context.Background(), `
		SELECT c.xmin::text, a.xmin::text, a.action, o.xmin::text
		  FROM event_outbox o
		  JOIN audit_log a ON a.id::text = o.envelope #>> '{trace,audit_log_id}'
		  JOIN commission_entry c ON c.id = a.entity_id AND a.entity_type = 'commission'
			 AND a.entity_id::text = o.envelope #>> '{entity,id}'
		 WHERE o.envelope->>'type' = $1 AND o.envelope #>> '{entity,id}' = $2::text
		 ORDER BY o.seq DESC LIMIT 1`, eventType, entry).Scan(
		&rowXact, &auditXact, &auditAction, &eventXact); err != nil {
		t.Fatalf("reading the %s event with its audit row and the entry: %v", eventType, err)
	}
	if auditAction != action {
		t.Errorf("the audit row beside %s records %q, want %q", eventType, auditAction, action)
	}
	if auditXact != rowXact || eventXact != rowXact {
		t.Errorf("%s: the entry, audit and event were written by transactions %s, %s and %s; they must be one",
			eventType, rowXact, auditXact, eventXact)
	}
}
