// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/commitmentparty"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/platform/mailidentity"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// extractKindReadiness is the event kind for a buyer showing readiness to buy
// without asking for anything. It is stored as a buying_intent signal on the
// deal the cited message belongs to, with the readiness kind in its evidence.
const extractKindReadiness = "buyer_readiness"

// validateReadinessEvidence holds a readiness event to what the cited message
// says. The words are the buyer's own, so the message must be inbound and the
// quote must be a passage of its current text.
func validateReadinessEvidence(event extractedEvent, thread settledThread) string {
	if event.Kind != extractKindReadiness {
		return ""
	}
	if !buyerreadiness.Valid(event.ReadinessKind) {
		return fmt.Sprintf("a readiness event names the kind %q, which is not one this site records", clampToken(event.ReadinessKind))
	}
	if strings.TrimSpace(event.Quote) == "" || utf8.RuneCountInString(event.Quote) > maxExtractQuote {
		return "a readiness event quotes the buyer's passage in at most one clause"
	}
	message, found := citedMessage(thread, mustParseID(event.MessageID))
	if !found {
		return "a readiness event cites a message outside the conversation"
	}
	if message.Direction != string(crmcontracts.ActivityDirectionInbound) {
		return "readiness is what the buyer wrote, so the cited message must be inbound"
	}
	if message.Machine {
		return "readiness is what a buyer wrote, and this message came from a sending system"
	}
	if _, quoted := evidenceSpan(textlang.CurrentMessage(message.Body), event.Quote); !quoted {
		return "a readiness event quotes words its sender did not write in this message"
	}
	if readinessBuyer(event, message) == nil {
		return "a readiness event names as buyer_ref the verified outside contact who sent the cited message (its From), and nobody else"
	}
	return ""
}

// readinessBuyer is the contact who sent the message, when buyer_ref names that
// sender. The sender is a verified outside contact in the From line. A
// colleague, a copied contact or a sending system never counts. It is nil
// otherwise.
func readinessBuyer(event extractedEvent, message threadMessage) *ids.UUID {
	party, found := commitmentparty.Referenced(event.BuyerRef, message.Parties)
	if !found || party.Role != commitmentSenderRole || party.Contact == nil || party.Seat != nil ||
		mailidentity.IsMachineAddress(party.Address) {
		return nil
	}
	return party.Contact
}

func mustParseID(text string) ids.UUID {
	id, err := ids.Parse(text)
	if err != nil {
		return ids.UUID{}
	}
	return id
}

// readinessContact is the verified contact who wrote the passage, or nil.
func readinessContact(event extractedEvent, thread settledThread) *ids.UUID {
	for _, message := range thread.Messages {
		if message.ID.String() == event.MessageID {
			return readinessBuyer(event, message)
		}
	}
	return nil
}

// recordReadinessSignal files a readiness event as a buying_intent signal on
// the one open deal the cited message is filed against. A message filed on
// several open deals gives no signal. A message filed against no open deal
// keeps the signal on its account.
func recordReadinessSignal(
	ctx context.Context, tx pgx.Tx, thread settledThread, event extractedEvent, cited ids.UUID, now time.Time,
) (bool, error) {
	open, err := openDealsFiledOn(ctx, tx, cited)
	if err != nil {
		return false, err
	}
	open, tied := readinessDeals(open)
	if !tied {
		return false, nil
	}
	raised := false
	for _, deal := range open {
		evidence := eventSignalEvidence(event, cited, thread)
		evidence.BuyerContactID = readinessContact(event, thread)
		evidence.Fields = map[string]any{buyerreadiness.FieldKey: event.ReadinessKind, "passage": event.Quote}
		written, err := signals.RecordDerived(ctx, tx, signals.DerivedSignal{
			Kind:        buyerreadiness.SignalKind,
			CompanyID:   thread.CompanyID,
			DealID:      deal,
			Summary:     event.Summary,
			Severity:    extractKinds[event.Kind],
			Fingerprint: fingerprintOf(buyerreadiness.SignalKind, event.ReadinessKind, thread.CompanyID.String(), cited.String(), deal.String()),
			Evidence:    []signals.DerivedEvidence{evidence},
			PrivateTo:   thread.PrivateTo,
			Audit: map[string]any{
				paramKind: event.Kind, "thread_key": thread.Key, buyerreadiness.FieldKey: event.ReadinessKind,
				extractionConfidenceKey: float64(event.Confidence),
			},
		}, now)
		if err != nil {
			return raised, err
		}
		raised = raised || written
	}
	return raised, nil
}

// readinessDeals is where the signal goes. The extractor names no deal, so a
// message filed on several open deals cannot be tied to one of them: ambiguous
// means no signal. A message on no open deal keeps the signal on its account,
// which is the zero deal id.
func readinessDeals(open []ids.UUID) ([]ids.UUID, bool) {
	switch len(open) {
	case 0:
		return []ids.UUID{{}}, true
	case 1:
		return open, true
	}
	return nil, false
}

// openDealsFiledOn lists the open deals a message is filed against.
func openDealsFiledOn(ctx context.Context, tx pgx.Tx, activity ids.UUID) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT d.id FROM activity_link l JOIN deal d ON d.id = l.deal_id
		 WHERE l.activity_id = $1 AND d.status = 'open' AND d.archived_at IS NULL
		 ORDER BY d.id`, activity)
	if err != nil {
		return nil, fmt.Errorf("signal extract: reading the deals a message is filed on: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}
