// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The deal's Offers card lists a proposal our side emailed, from files as
// capture stores them: marked Email attachment, never marked by a test.

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// proposalPageSizeForTest is more files than the card reads in one page.
const proposalPageSizeForTest = 100

// listedNames is the file names the deal's card lists as sent proposals.
func (w *adviceWorld) listedNames(deal ids.UUID) []string {
	w.t.Helper()
	card := w.card(deal)
	var names []string
	if card.Evidence != nil && card.Evidence.Proposals != nil {
		for _, proposal := range *card.Evidence.Proposals {
			names = append(names, proposal.Filename)
		}
	}
	slices.Sort(names)
	return names
}

// setCategory changes a file's category the way the app does: through the
// metadata write the handler calls, as a signed-in seat.
func (w *adviceWorld) setCategory(file ids.UUID, category string) {
	w.t.Helper()
	if _, err := w.store.UpdateAttachmentMetadataByUser(w.reader, file, activities.DocumentMetadata{Category: &category}); err != nil {
		w.t.Fatalf("setting the category %q: %v", category, err)
	}
}

func TestTheOffersCardListsTheProposalsOurSideEmailedByName(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Named files")
	at := clocktest.Now(t).Add(-24 * time.Hour).Truncate(time.Minute)
	for _, name := range []string{
		"Proposal.pdf", "Angebot_v2.pdf", "Báo giá tháng 6.pdf", "SOW.pdf", "Vertrag.pdf", "Invoice.pdf", "Proposal_Newsletter.pdf",
	} {
		w.sentFile(deal, name, at)
	}
	w.mailFile(deal, "Proposal.pdf", "inbound", at)

	got := w.listedNames(deal)
	want := []string{"Angebot_v2.pdf", "Báo giá tháng 6.pdf", "Proposal.pdf"}
	if !slices.Equal(got, want) {
		t.Fatalf("the card lists %v, want %v: a contract, an invoice, a newsletter and the customer's own file stay off", got, want)
	}
}

func TestAMarkSetByHandDecidesWhetherTheCardListsAFile(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Marked files")
	at := clocktest.Now(t).Add(-24 * time.Hour).Truncate(time.Minute)
	_, named := w.sentFile(deal, "Proposal.pdf", at)
	_, neutral := w.sentFile(deal, "Pricing_2026.pdf", at)

	w.setCategory(named, "other")
	w.markOffer(neutral)
	got := w.listedNames(deal)
	if want := []string{"Pricing_2026.pdf"}; !slices.Equal(got, want) {
		t.Fatalf("the card lists %v, want %v: Other removes a named file and Proposal/Offer adds a neutral one", got, want)
	}

	w.setCategory(named, "contract")
	if got := w.listedNames(deal); !slices.Equal(got, []string{"Pricing_2026.pdf"}) {
		t.Fatalf("a file marked SOW/Contract is listed: %v", got)
	}
}

func TestAnOldProposalStaysOnTheCardBehindManyNewerMailsAndFiles(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Busy deal")
	now := clocktest.Now(t)
	w.sentFile(deal, "Proposal.pdf", now.Add(-90*24*time.Hour).Truncate(time.Minute))
	for i := range 30 {
		w.sentFile(deal, fmt.Sprintf("Notes_%d.pdf", i), now.Add(-time.Duration(i+1)*time.Hour).Truncate(time.Minute))
	}

	if got := w.listedNames(deal); !slices.Equal(got, []string{"Proposal.pdf"}) {
		t.Fatalf("the card lists %v, want the old Proposal.pdf behind 30 newer mails and files", got)
	}
}

func TestAnOutboundProposalStaysListedBehindManyNewerInboundOnes(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Customer sends proposals too")
	now := clocktest.Now(t)
	w.sentFile(deal, "Proposal.pdf", now.Add(-90*24*time.Hour).Truncate(time.Minute))
	for i := range proposalPageSizeForTest + 5 {
		w.mailFile(deal, "Proposal.pdf", "inbound", now.Add(-time.Duration(i+1)*time.Hour).Truncate(time.Minute))
	}

	if got := w.listedNames(deal); !slices.Equal(got, []string{"Proposal.pdf"}) {
		t.Fatalf("the card lists %v, want only our own older Proposal.pdf", got)
	}
}

func TestTheOffersCardLeavesOutAProposalInAMailTheReaderMayNotOpen(t *testing.T) {
	t.Parallel()
	w := newAdviceWorld(t)
	deal := w.deal("Private mail")
	mail, _ := w.sentFile(deal, "Proposal.pdf", clocktest.Now(t).Add(-24*time.Hour).Truncate(time.Minute))
	colleague := w.e.As(w.e.Rep2, []ids.UUID{w.e.Team1}, integration.AdminPerms)

	read := func() int {
		card, err := w.svc.ReadFacts(colleague, ids.From[ids.DealKind](deal))
		if err != nil {
			t.Fatal(err)
		}
		if card.Evidence == nil || card.Evidence.Proposals == nil {
			return 0
		}
		return len(*card.Evidence.Proposals)
	}
	if n := read(); n != 1 {
		t.Fatalf("a colleague sees %d proposals before the mail is restricted, want 1", n)
	}
	w.e.WsExec(t, `UPDATE activity SET audience = 'participants' WHERE id = $1`, mail)
	if n := read(); n != 0 {
		t.Fatalf("a colleague outside the mail's audience sees %d proposals, want 0", n)
	}
}
