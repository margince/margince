// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (v *dealVerdictEnv) amountCorrections(t *testing.T) int {
	t.Helper()
	return v.WsCount(t, `SELECT count(*) FROM deal_correction WHERE deal_id=@deal AND correction=@kind`,
		pgx.StrictNamedArgs{"deal": v.deal, "kind": deals.VerdictAmountCorrection})
}

func TestVerdictKeepsTheSellersDateAcrossPartialWrites(t *testing.T) {
	t.Parallel()
	now := clocktest.Now(t)
	forecast := time.Date(now.Year(), now.Month()+2, 5, 0, 0, 0, 0, time.UTC)
	v := setupVerdictWithForecast(t, &forecast)
	edited := forecast.AddDate(0, 0, 4)
	v.lane.during = func() {
		if _, err := v.Deals.UpdateDeal(v.owner(t), ids.From[ids.DealKind](v.deal), deals.UpdateDealInput{ExpectedClose: &edited}); err != nil {
			t.Fatal(err)
		}
	}
	v.run(t)
	v.lane.during = nil
	outcomes := v.outcomes(t)
	if !strings.Contains(outcomes, "set_amount="+deals.VerdictDroppedMoved) || v.field(t, "amount_minor") != "4000000" || v.field(t, "expected_close_date") != edited.Format(time.DateOnly) {
		t.Fatalf("an outdated read must wait for a fresh assessment: %s", outcomes)
	}
	v.run(t)
	outcomes = v.outcomes(t)
	if !strings.Contains(outcomes, "set_close_date="+deals.VerdictDroppedHuman) || !strings.Contains(outcomes, "set_amount="+deals.VerdictApplied) {
		t.Fatalf("the new assessment must keep the edit and apply the amount: %s", outcomes)
	}
	check := func(calls int) {
		t.Helper()
		if v.lane.calls != calls || v.field(t, "expected_close_date") != edited.Format(time.DateOnly) || v.field(t, "amount_minor") != "4500000" {
			t.Fatalf("calls=%d date=%s price=%s outcomes=%s", v.lane.calls, v.field(t, "expected_close_date"), v.field(t, "amount_minor"), v.outcomes(t))
		}
		if count := v.amountCorrections(t); count != 1 {
			t.Fatalf("amount applied %d times", count)
		}
	}
	check(2)
	v.run(t)
	check(2)
	v.now = v.dbNow(t)
	v.logBuyerMessage(t, "Who should receive the order form?")
	v.run(t)
	check(3)
	if !strings.Contains(v.outcomes(t), "set_close_date="+deals.VerdictDroppedHuman) {
		t.Fatalf("new mail masked the seller edit: %s", v.outcomes(t))
	}
}

func TestVerdictRecoveryAfterTheReceiptWriteFails(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	owner, err := testdb.Pool(t.Context(), testdb.For(t).OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	// Reject only the second transaction, after the writer commits the corrections.
	constraint := pgx.Identifier{"receipt_fault_" + strings.ReplaceAll(v.deal.String(), "-", "")}.Sanitize()
	if _, err := owner.Exec(t.Context(), `ALTER TABLE assurance_deal_receipt ADD CONSTRAINT `+constraint+` CHECK (deal_id<>'`+v.deal.String()+`'::uuid OR verdict_assessed_at IS NULL) NOT VALID`); err != nil {
		t.Fatal(err)
	}
	v.run(t)
	if _, err := owner.Exec(t.Context(), `ALTER TABLE assurance_deal_receipt DROP CONSTRAINT `+constraint); err != nil {
		t.Fatal(err)
	}
	count := func() int {
		return v.WsCount(t, `SELECT count(*) FROM deal_correction WHERE deal_id=@deal`, pgx.StrictNamedArgs{"deal": v.deal})
	}
	if v.WsCount(t, `SELECT count(*) FROM assurance_deal_receipt WHERE deal_id=@deal AND verdict_assessed_at IS NOT NULL`, pgx.StrictNamedArgs{"deal": v.deal}) != 0 {
		t.Fatal("a receipt survived the failed transaction")
	}
	if count() != 3 || v.field(t, "amount_minor") != "4500000" {
		t.Fatal("the first write did not commit")
	}
	v.run(t)
	v.run(t)
	if v.WsCount(t, `SELECT count(*) FROM activity a JOIN activity_link l ON l.activity_id=a.id WHERE l.deal_id=@deal AND a.subject='Margince updated this deal'`, pgx.StrictNamedArgs{"deal": v.deal}) != 1 {
		t.Fatal("expected one note after recovery")
	}
	if count() != 3 || v.amountCorrections(t) != 1 || v.lane.calls != 2 || v.outcomes(t) == "" {
		t.Fatalf("recovery left %d corrections after %d reads", count(), v.lane.calls)
	}
}

func TestVerdictRecoveryRespectsEachOwnersSwitch(t *testing.T) {
	t.Parallel()
	for _, kind := range verdictCorrections {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			var v *dealVerdictEnv
			if kind == deals.VerdictStageMoveCorrection {
				v = setupStageMove(t).dealVerdictEnv
			} else {
				v = setupDealVerdict(t)
			}
			integration.TurnKindOff(v.owner(t), t, approvals.NewService(InstallationDB(v.Pool)), deals.VerdictSwitch(kind))
			v.run(t)
			v.run(t)
			count := func() int {
				return v.WsCount(t, `SELECT count(*) FROM deal_correction WHERE deal_id=@deal AND correction=@kind`, pgx.StrictNamedArgs{"deal": v.deal, "kind": kind})
			}
			n := count()
			if n != 0 || !strings.Contains(v.outcomes(t), deals.VerdictDroppedSwitch) {
				t.Fatalf("%s switched off: %d writes, %s", kind, n, v.outcomes(t))
			}
			if _, err := approvals.NewService(InstallationDB(v.Pool)).SetAutoApply(v.owner(t), deals.VerdictSwitch(kind), true); err != nil {
				t.Fatal(err)
			}
			v.run(t)
			v.run(t)
			if count() != 1 {
				t.Fatalf("%s restored: %d writes, %s", kind, count(), v.outcomes(t))
			}
		})
	}
}

func TestVerdictRecoveryRechecksTheNewOwner(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.GrantRole(t, v.Rep2, "rep")
	newOwner := ids.From[ids.UserKind](v.Rep2)
	ctx, err := dealOwnerAuthority{db: InstallationDB(v.Pool), users: identity.NewService(v.Pool)}.asOwner(v.Admin(), v.Rep2)
	if err != nil {
		t.Fatal(err)
	}
	integration.TurnKindOff(ctx, t, approvals.NewService(InstallationDB(v.Pool)), deals.VerdictSwitch(deals.VerdictProbabilityCorrection))
	v.lane.during = func() {
		if _, err := v.Deals.UpdateDeal(v.Admin(), ids.From[ids.DealKind](v.deal), deals.UpdateDealInput{OwnerID: &newOwner}); err != nil {
			t.Fatal(err)
		}
	}
	v.run(t)
	v.lane.during = nil
	if v.field(t, "amount_minor") != "4000000" {
		t.Fatal("an old owner's proposal survived transfer")
	}
	v.run(t)
	if v.lane.calls != 2 || v.field(t, "amount_minor") != "4500000" || !strings.Contains(v.outcomes(t), "set_probability="+deals.VerdictDroppedSwitch) ||
		v.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id=@deal AND actor_id=@actor AND on_behalf_of=@owner`,
			pgx.StrictNamedArgs{"deal": v.deal, "actor": marginceActorID, "owner": v.Rep2}) == 0 {
		t.Fatalf("new owner got %d reads and %s", v.lane.calls, v.outcomes(t))
	}
}

func TestVerdictRecoveryAfterMaintenanceResumes(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	maintenance := func(on bool) {
		t.Helper()
		v.WsExec(t, `INSERT INTO setting (key,value) VALUES (@key,to_jsonb(@enabled::boolean))
			ON CONFLICT (key) DO UPDATE SET value=excluded.value,updated_at=now()`,
			pgx.StrictNamedArgs{"key": deals.MaintenanceWritesEnabled.Key(), "enabled": on})
	}
	maintenance(false)
	v.run(t)
	if v.lane.calls != 0 || v.field(t, "amount_minor") != "4000000" {
		t.Fatal("maintenance stop ignored")
	}
	maintenance(true)
	v.run(t)
	if v.amountCorrections(t) != 1 {
		t.Fatalf("maintenance resumed but price was lost: %s", v.outcomes(t))
	}
}

func TestVerdictRecoveryAfterHoldRelease(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	hold := func(on bool) {
		t.Helper()
		v.WsExec(t, `UPDATE deal SET legal_hold=@held WHERE id=@id`, pgx.StrictNamedArgs{"held": on, "id": v.deal})
	}
	v.lane.during = func() { hold(true) }
	v.run(t)
	v.lane.during = nil
	v.run(t)
	if v.lane.calls != 1 || v.amountCorrections(t) != 0 {
		t.Fatal("a held deal was changed or read again")
	}
	hold(false)
	v.run(t)
	if v.amountCorrections(t) != 1 {
		t.Fatalf("hold lifted but price was lost: %s", v.outcomes(t))
	}
}

func TestVerdictRecoveryNeverDatesAnOldPriceByUnrelatedMail(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	amount := int64(3000000)
	if _, err := v.Deals.UpdateDeal(v.owner(t), ids.From[ids.DealKind](v.deal), deals.UpdateDealInput{AmountMinor: &amount}); err != nil {
		t.Fatal(err)
	}
	v.now = v.dbNow(t)
	v.lane.also = v.logBuyerMessage(t, "Where do we send the paperwork?")
	v.run(t)
	if v.field(t, "amount_minor") != "3000000" || !strings.Contains(v.outcomes(t), "set_amount="+deals.VerdictDroppedHuman) {
		t.Fatalf("a newer message without a price should leave the seller's price alone: %s", v.outcomes(t))
	}
}

func TestVerdictRecoveryRestoredAuthority(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.lane.during = func() {
		v.WsExec(t, `DELETE FROM role_assignment WHERE user_id=@owner`, pgx.StrictNamedArgs{"owner": v.Rep1})
	}
	v.run(t)
	v.lane.during = nil
	if v.amountCorrections(t) != 0 || !strings.Contains(v.outcomes(t), deals.VerdictDroppedOwnerCannotEdit) {
		t.Fatalf("role removed: %s", v.outcomes(t))
	}
	v.run(t)
	if v.lane.calls != 1 {
		t.Fatal("repeated an assessment before the next night")
	}
	v.GrantRole(t, v.Rep1, "rep")
	v.now = v.now.AddDate(0, 0, 1)
	v.run(t)
	v.run(t)
	if v.lane.calls != 2 || v.amountCorrections(t) != 1 {
		t.Fatalf("restored authority: %s", v.outcomes(t))
	}
}

func TestVerdictRecoveryPausedDuringAssessment(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	v.lane.during = func() {
		v.WsExec(t, `INSERT INTO setting (key,value) VALUES (@key,'false') ON CONFLICT (key) DO UPDATE SET value=excluded.value`, pgx.StrictNamedArgs{"key": deals.MaintenanceWritesEnabled.Key()})
	}
	v.run(t)
	v.lane.during = nil
	if v.amountCorrections(t) != 0 || !strings.Contains(v.outcomes(t), deals.VerdictDroppedPaused) {
		t.Fatalf("maintenance: %s", v.outcomes(t))
	}
	v.WsExec(t, `UPDATE setting SET value='true' WHERE key=@key`, pgx.StrictNamedArgs{"key": deals.MaintenanceWritesEnabled.Key()})
	v.run(t)
	v.run(t)
	if v.lane.calls != 2 || v.amountCorrections(t) != 1 {
		t.Fatalf("resumed: %s", v.outcomes(t))
	}
}

func TestVerdictRecoveryInstallationLimit(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	enabled := func(on bool) {
		t.Helper()
		v.WsExec(t, `INSERT INTO setting (key,value) VALUES (@key,to_jsonb(@on::boolean)) ON CONFLICT (key) DO UPDATE SET value=excluded.value`, pgx.StrictNamedArgs{"key": approvals.AutoApplyEnabled.Key(), "on": on})
	}
	enabled(false)
	v.run(t)
	if v.lane.calls != 0 || v.amountCorrections(t) != 0 {
		t.Fatal("installation limit ignored")
	}
	enabled(true)
	v.run(t)
	v.run(t)
	if v.lane.calls != 1 || v.amountCorrections(t) != 1 {
		t.Fatalf("installation resumed: %s", v.outcomes(t))
	}
}
