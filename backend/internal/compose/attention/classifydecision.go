// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// What a staged decision IS, for the queue that has to rank it against a
// customer.
//
// Split from the other classifiers on the file-length ceiling, and it is the
// right seam: everything here answers one question the rest do not — whether a
// decision holds up a contact, or is the routine tidying that groups.

import (
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func classifyDecision(item briefapi.AttentionItem, asOf time.Time) ranked {
	level, consequence, why := levelRoutine, briefapi.WorklistItemConsequence("data_drifts"), "routine"
	if item.Kind != nil {
		switch *item.Kind {
		case "advance_deal", "progress_deal":
			level, consequence, why = levelAgreed, valueNone, ""
		}
	}
	if blocksCustomerWork(item) {
		level, consequence, why = levelBlocking, "work_blocked", "blocks_customer_work"
	}
	// A deal the evidence says should exist is a possible opportunity. It
	// ranks above cleanup and below what a customer or a promise waits on.
	// Matched on source, since its kind shares the approval kinds' names.
	if item.Source == sourceDealSuggestion {
		level, consequence, why = levelBlocking, valueNone, ""
	}
	if item.Staged != nil && item.Staged.AccountTermination != nil && *item.Staged.AccountTermination {
		level, consequence, why = levelWaiting, "work_blocked", "account_termination"
	}
	row := base(item, level, "decisions", consequence)
	if why != "" {
		row.Because = []briefapi.WorklistReason{reason(briefapi.WorklistReasonKind(why), nil)}
	}
	// The two facts a routine contact decision is grouped by, from the typed
	// field the feed fills out of the staged payload — the verdict engine
	// already decided who the address belongs to, and deriving it again here
	// would put one decision in two groups across two reads.
	facts := stagedFactsOf(item)
	return ranked{
		item:          row,
		ownerRef:      decisionOwner(item),
		occurredAt:    occurredOf(item, asOf),
		machineSender: facts.MachineSender,
		knownCompany:  facts.KnownCompany,
	}
}

func decisionOwner(item briefapi.AttentionItem) ownerRef {
	if item.RequestedDeciderId != nil {
		return ownedBy(ids.UUID(*item.RequestedDeciderId))
	}
	return unassigned()
}

// stagedFactsOf reads what the feed already worked out about a contact
// decision, so the queue groups it without reading the proposal a second time.
//
// From the TYPED field. These were two marker words written into `detail` and a
// substring match to read them back, which cost this source its supporting line
// entirely: a client drawing that field faithfully would have shown a rep
// "machine_sender".
//
// An item carrying none is not "not a machine sender" — it is a decision of a
// kind this question is never asked about. Both read false here, which is the
// same answer for grouping and the safe direction: an ungrouped question is
// still shown, where a wrongly grouped one disappears behind a fold.
func stagedFactsOf(item briefapi.AttentionItem) StagedFacts {
	if item.Staged == nil {
		return StagedFacts{}
	}
	return StagedFacts{
		MachineSender: item.Staged.MachineSender != nil && *item.Staged.MachineSender,
		KnownCompany:  item.Staged.KnownCompany != nil && *item.Staged.KnownCompany,
	}
}

// blocksCustomerWork reports whether a staged decision is holding up something
// a customer is waiting on, as opposed to tidying the database.
//
// The list is the approval kinds whose SUBJECT is an outbound act. A kind absent
// here does not assert that somebody outside is waiting on the decision.
func blocksCustomerWork(item briefapi.AttentionItem) bool {
	if item.Kind == nil {
		return false
	}
	switch *item.Kind {
	// site_lead is deliberately absent: a contact scraped off the company's own
	// site has nobody outside waiting on the decision, so it is hygiene however
	// fresh the page is.
	case "send_email", "send_company_email", "send_message",
		"book_meeting",
		"deal_follow_up":
		return true
	case "commitment_task":
		// A promise between colleagues has nobody outside waiting; the
		// proposal records whether it was made to an outside contact.
		return item.Staged != nil && item.Staged.OwedOutside != nil && *item.Staged.OwedOutside
	case kindScheduledSend:
		// A message the rep already MEANT to send, stopped at send time. The
		// accept verb on it reads "yes, still send this", and somebody is
		// waiting at the other end — so it blocks a customer exactly as a send
		// does, and never groups.
		return true
	case kindHeldDraft:
		// A message the product WROTE and is holding: a suggestion nobody has
		// agreed to yet. Five hundred of them are one kind of work, and
		// treating each as its own urgent row is what made the old page
		// unreadable, so they group and the group sits where routine work sits.
		return false
	default:
		return false
	}
}

func accountTerminationPreview(approval commonapi.Approval) bool {
	if approval.Kind != "lifecycle_change" || approval.RequestedDeciderId == nil ||
		approval.Preview == nil || approval.Preview.State != "ready" {
		return false
	}
	for _, change := range approval.Preview.Changes {
		if change.Field == "status" && change.After.Text == string(companiesapi.CompanyStatusFormerCustomer) {
			return true
		}
	}
	return false
}
