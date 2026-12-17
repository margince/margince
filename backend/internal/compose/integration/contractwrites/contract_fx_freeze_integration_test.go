// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contractwrites

// A contract freezes its conversion at activation, which is what makes its
// base-currency value the one the parties agreed to rather than the one a
// report happens to be run on.
//
// The schema documented the freeze and nothing wrote it, so every activated
// foreign-currency contract carried NULL — and the base-currency freeze guard
// counts a contract by its frozen rate, so an installation holding only
// contract rows could still change its base currency and silently restate them.

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// seedRate loads a published rate the freeze can find.
func seedRate(t *testing.T, e *integration.Env, from, to string, rate string, on time.Time) {
	t.Helper()
	if err := database.WithTx(e.Admin(), e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(),
			`INSERT INTO fx_rate (from_currency, to_currency, rate, rate_date)
			 VALUES ($1, $2, $3::numeric, $4)
			 ON CONFLICT (from_currency, to_currency, rate_date) WHERE superseded_at IS NULL DO UPDATE SET rate = EXCLUDED.rate`,
			from, to, rate, on.UTC().Truncate(24*time.Hour))
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// draftValueMinor is the value every draftInCurrency fixture carries, shared
// with the callers that restate it: a hand-copied literal would keep passing
// if the fixture's value ever changed, silently testing a re-price instead of
// the restatement it names.
const draftValueMinor = int64(250_000)

// draftInCurrency stages a contract carrying a value in the named currency.
func draftInCurrency(t *testing.T, e *integration.Env, company ids.UUID, currency string) ids.ContractID {
	t.Helper()
	value := draftValueMinor
	created, err := e.Contracts.CreateContract(e.Admin(), contracts.CreateContractInput{
		CompanyID:  ids.From[ids.CompanyKind](company),
		Title:      "A foreign-currency agreement",
		ValueMinor: &value,
		Currency:   &currency,
		ValueBasis: contracts.BasisTotal,
		Source:     "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.ContractKind](ids.UUID(created.Id))
}

func TestActivationFreezesTheContractsConversion(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", nil)
	seedRate(t, e, "USD", "EUR", "0.9", time.Now())

	id := draftInCurrency(t, e, company, "USD")
	activated, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusActive, nil)
	if err != nil {
		t.Fatalf("activating a contract whose rate is published: %v", err)
	}

	if activated.FxRateToBase == nil {
		t.Fatal("an activated foreign-currency contract carries no frozen rate — the base-currency " +
			"freeze guard counts a contract by that rate, so this one is invisible to it")
	}
	// Compared as a NUMBER, not as text: the column is numeric with a scale, so
	// the rate reads back as 0.9000000000 — the same form a closing deal
	// freezes, and a text comparison here would be asserting the scale rather
	// than the rate.
	frozen, err := strconv.ParseFloat(*activated.FxRateToBase, 64)
	if err != nil {
		t.Fatalf("the frozen rate %q does not parse as a number: %v", *activated.FxRateToBase, err)
	}
	if frozen != 0.9 {
		t.Errorf("the frozen rate is %v, want the published 0.9", frozen)
	}
	// Both, always together: a rate without its date is not a frozen
	// conversion, which is what contract_fx_pair holds in the schema.
	if activated.FxRateDate == nil {
		t.Error("the rate was frozen without the day it is the rate FOR")
	}
}

// The freeze is at ACTIVATION and never re-read: a contract that already
// carries a rate keeps it, so re-activating after a cancellation does not
// re-price an agreement nobody renegotiated.
func TestReActivationDoesNotRePriceTheAgreement(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", nil)
	seedRate(t, e, "USD", "EUR", "0.9", time.Now())

	id := draftInCurrency(t, e, company, "USD")
	first, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusActive, nil)
	if err != nil {
		t.Fatalf("activating: %v", err)
	}

	// The market moves.
	seedRate(t, e, "USD", "EUR", "0.5", time.Now())

	again, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusActive, nil)
	if err != nil {
		t.Fatalf("re-asserting the status: %v", err)
	}
	if again.FxRateToBase == nil || first.FxRateToBase == nil || *again.FxRateToBase != *first.FxRateToBase {
		t.Errorf("the frozen rate moved to %v — it is what the agreement was worth when it was "+
			"made, not what it is worth when somebody re-asserts its status", again.FxRateToBase)
	}
}

// The currency is part of what froze. Swapping it under the frozen rate leaves
// the rate naming money the row no longer holds, and every rollup then restates
// what the agreement was worth — so an activated contract refuses the swap, while
// a draft, which has frozen nothing, still takes it.
func TestAnActivatedContractKeepsTheCurrencyItsRateWasFrozenFor(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", nil)
	seedRate(t, e, "USD", "EUR", "0.9", time.Now())

	id := draftInCurrency(t, e, company, "USD")
	if _, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusActive, nil); err != nil {
		t.Fatalf("activating: %v", err)
	}

	eur := "EUR"
	_, err := e.Contracts.UpdateContract(e.Admin(), id, crmcontracts.UpdateContractRequest{Currency: &eur}, nil, nil)
	var refused *contracts.ContractCheckError
	if !errors.As(err, &refused) || refused.Field != "currency" {
		t.Fatalf("swapping an activated contract's currency answered %v, want a refusal on currency", err)
	}
	read, err := e.Contracts.GetContract(e.Admin(), id)
	if err != nil {
		t.Fatal(err)
	}
	if read.Currency == nil || *read.Currency != "USD" {
		t.Errorf("the refused swap still moved the currency to %v", read.Currency)
	}

	// Restating the SAME currency is not a swap.
	usd := "USD"
	if _, err := e.Contracts.UpdateContract(e.Admin(), id, crmcontracts.UpdateContractRequest{Currency: &usd}, nil, nil); err != nil {
		t.Errorf("restating the currency the rate was frozen for: %v", err)
	}

	// A contract that activated with no currency froze nothing — and giving it
	// one now would leave an active foreign-currency contract with no rate.
	bare, err := e.Contracts.CreateContract(e.Admin(), contracts.CreateContractInput{
		CompanyID:  ids.From[ids.CompanyKind](company),
		Title:      "An agreement priced later",
		ValueBasis: contracts.BasisTotal,
		Source:     "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	bareID := ids.From[ids.ContractKind](ids.UUID(bare.Id))
	if _, err := e.Contracts.ChangeStatus(e.Admin(), bareID, contracts.StatusActive, nil); err != nil {
		t.Fatalf("activating a contract with no currency: %v", err)
	}
	value := int64(5_000_000)
	_, err = e.Contracts.UpdateContract(e.Admin(), bareID,
		crmcontracts.UpdateContractRequest{ValueMinor: &value, Currency: &usd}, nil, nil)
	if !errors.As(err, &refused) || refused.Field != "currency" {
		t.Fatalf("pricing an active contract that froze no rate answered %v, want a refusal on currency", err)
	}

	// A draft has frozen nothing, so its currency is still the human's to
	// fix — but a currency move must resend every populated figure
	// (refuseARedenominatedDraft). This draft's price is unchanged in the
	// new code, so the same numeral is resent on purpose.
	draft := draftInCurrency(t, e, company, "USD")
	restated := draftValueMinor
	moved, err := e.Contracts.UpdateContract(e.Admin(), draft,
		crmcontracts.UpdateContractRequest{Currency: &eur, ValueMinor: &restated}, nil, nil)
	if err != nil {
		t.Fatalf("correcting a draft's currency: %v", err)
	}
	if moved.Currency == nil || *moved.Currency != "EUR" {
		t.Errorf("the draft's currency reads %v after the correction, want EUR", moved.Currency)
	}
}

// No rate to freeze is a refusal, not a NULL. The alternative is an activated
// contract the freeze guard cannot count, which is the state this exists to
// end.
func TestActivationRefusesWhenNoRateIsPublished(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", nil)

	id := draftInCurrency(t, e, company, "JPY")
	_, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusActive, nil)

	if _, ok := errors.AsType[*deals.MissingFxRateError](err); !ok {
		t.Fatalf("activating with no published rate answered %v, want the missing-rate refusal", err)
	}

	// And nothing moved: a refused activation leaves the contract a draft.
	read, err := e.Contracts.GetContract(e.Admin(), id)
	if err != nil {
		t.Fatal(err)
	}
	if read.Status == nil || string(*read.Status) != contracts.StatusDraft {
		t.Errorf("the contract is %v after a refused activation, want it left as a draft", read.Status)
	}
}

// A contract returned to draft sheds the conversion it froze, so the walk back
// through draft cannot leave a rate naming a currency the row no longer holds.
//
// Each step is legal on its own, which is what made the sequence reachable:
// active is not terminal so it may go back to draft, a draft's currency is the
// human's to correct, and an activation never re-freezes a rate the row already
// carries. Composed, they restated an agreement's base-currency worth with
// nobody renegotiating it — the rollup multiplies the new figure by a rate
// frozen for the old currency.
func TestReturningAContractToDraftClearsTheFrozenConversion(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", nil)
	seedRate(t, e, "USD", "EUR", "0.9", time.Now())
	seedRate(t, e, "JPY", "EUR", "0.006", time.Now())

	id := draftInCurrency(t, e, company, "USD")
	activated, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusActive, nil)
	if err != nil {
		t.Fatalf("activating: %v", err)
	}
	if activated.FxRateToBase == nil {
		t.Fatal("the activation froze no rate, so this test would prove nothing about clearing one")
	}

	reverted, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusDraft, nil)
	if err != nil {
		t.Fatalf("returning the contract to draft: %v", err)
	}
	if reverted.FxRateToBase != nil || reverted.FxRateDate != nil {
		// Dereferenced, because the rate is a *string and the failure has to
		// name the figure the row kept rather than where it is in memory.
		rate := "none"
		if reverted.FxRateToBase != nil {
			rate = *reverted.FxRateToBase
		}
		t.Fatalf("a contract back in draft still carries the conversion it froze (rate %s, dated %v) — "+
			"its currency is the human's to correct again, so the rate would go on pricing money "+
			"the row is free to stop holding", rate, reverted.FxRateDate)
	}

	// The redenomination the draft state exists to allow, with the figure
	// restated in the new currency as refuseARedenominatedDraft requires.
	jpy := "JPY"
	restated := int64(30_000_000)
	moved, err := e.Contracts.UpdateContract(e.Admin(), id,
		crmcontracts.UpdateContractRequest{Currency: &jpy, ValueMinor: &restated}, nil, nil)
	if err != nil {
		t.Fatalf("restating the draft in another currency: %v", err)
	}
	if moved.Currency == nil || *moved.Currency != "JPY" {
		t.Fatalf("the draft's currency reads %v after the restatement, want JPY", moved.Currency)
	}

	// Re-activation freezes for the currency the row actually holds now.
	again, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusActive, nil)
	if err != nil {
		t.Fatalf("re-activating: %v", err)
	}
	if again.FxRateToBase == nil {
		t.Fatal("the re-activated contract carries no frozen rate")
	}
	frozen, err := strconv.ParseFloat(*again.FxRateToBase, 64)
	if err != nil {
		t.Fatalf("the frozen rate %q does not parse as a number: %v", *again.FxRateToBase, err)
	}
	if frozen != 0.006 {
		t.Errorf("the re-activated contract converts at %v, want the published JPY rate 0.006 — "+
			"any other figure is a rate frozen for a currency this agreement no longer names", frozen)
	}
}

// A contract with no currency has nothing to convert, and freezing nothing is
// the right answer rather than a refusal.
func TestAContractWithNoCurrencyActivatesWithoutARate(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	company := e.SeedCompany(t, "Acme", nil)

	created, err := e.Contracts.CreateContract(e.Admin(), contracts.CreateContractInput{
		CompanyID:  ids.From[ids.CompanyKind](company),
		Title:      "An agreement with no money in it",
		ValueBasis: contracts.BasisTotal,
		Source:     "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	id := ids.From[ids.ContractKind](ids.UUID(created.Id))

	activated, err := e.Contracts.ChangeStatus(e.Admin(), id, contracts.StatusActive, nil)
	if err != nil {
		t.Fatalf("activating a contract with no currency: %v", err)
	}
	if activated.FxRateToBase != nil {
		t.Errorf("a contract with nothing to convert froze %q", *activated.FxRateToBase)
	}
}
