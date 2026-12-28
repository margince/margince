// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/margince/margince/backend/internal/compose/dealscout"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/schema"
)

// Envelope validation binds each event to the supplied conversation.
// Evidence is checked per event before writing, so one refusal cannot hide a valid risk notice.
func validateExtractEnvelope(payload extractPayload, thread settledThread) string {
	if payload.Events == nil {
		return "the reply carries no events key, so it did not answer the question"
	}
	events := payload.events()
	if len(events) > thread.eventCap() {
		return fmt.Sprintf("the conversation yielded %d events, and at most %d may be reported",
			len(events), thread.eventCap())
	}
	supplied := map[string]bool{}
	for _, message := range thread.Messages {
		supplied[message.ID.String()] = true
	}
	for _, event := range events {
		// Model output may echo untrusted mail. Bound it before logging or retrying.
		if _, ok := extractKinds[event.Kind]; !ok {
			return fmt.Sprintf("event kind %q is not one this site records", clampToken(event.Kind))
		}
		if !supplied[event.MessageID] {
			return fmt.Sprintf("event cites message %q, which was not in the conversation",
				clampToken(event.MessageID))
		}
		if strings.TrimSpace(event.Summary) == "" {
			return "an event carries no summary, so nothing on the card would say what happened"
		}
		if event.Confidence < 0 || event.Confidence > 1 {
			return fmt.Sprintf("confidence %v is outside [0,1]", event.Confidence)
		}
	}
	return ""
}

func validateExtractPayload(payload extractPayload, thread settledThread) string {
	if msg := validateExtractEnvelope(payload, thread); msg != "" {
		return msg
	}
	for _, event := range payload.events() {
		if msg := validateEventEvidence(event, thread); msg != "" {
			return msg
		}
	}
	return ""
}

// extractSchema is the generation-time shape guardrail.
func extractSchema(thread settledThread) json.RawMessage {
	sent := make([]string, len(thread.Messages))
	for i, message := range thread.Messages {
		sent[i] = thread.messageLabel(message.ID.String())
	}
	return schema.Must(schema.Object(
		map[string]schema.Node{
			"events": schema.Array(schema.Object(
				map[string]schema.Node{
					commitmentMeaningField:  commitmentMeaningSchema(),
					paramKind:               schema.Enum("contract_ended", extractKindOpportunity, "commitment_made", extractKindReadiness),
					"message_id":            requestedIDNode(sent),
					"summary":               schema.String(),
					claimQuoteKey:           schema.String(),
					"due_date":              schema.String(),
					"restated_message_id":   requestedIDNode(append(slices.Clone(sent), "")),
					"restated_quote":        schema.String(),
					"promiser_ref":          schema.String(),
					commitmentRecipientsKey: schema.Array(schema.String()),
					"lifecycle_scope": schema.Enum("", lifecycleScopeCompany, lifecycleScopeWorkstream, lifecycleScopeUnknown).
						Describe("Empty for new_opportunity and commitment_made. Only contract_ended uses company, workstream or unknown."),
					"workstream": schema.String().
						Describe("Empty unless contract_ended explicitly names an engagement and lifecycle_scope is company or workstream. Copy only that engagement name from the cited message; never describe tasks, context or reasoning."),
					"buyer_ref": schema.String().
						Describe("Verified external contact: reference requesting our company’s work. Never an own seat: reference. Empty unless commercial_role is buyer."),
					"commercial_role": schema.Enum(commercialRoleBuyer, commercialRoleSupplier, commercialRolePartner, commercialRoleProvider, commercialRoleUnknown).
						Describe("The external counterparty’s source-established role relative to our company. Our own purchase makes them supplier. Use unknown unless the source text establishes their specific role; relaying an unidentified company’s need alone does not establish a partner relationship."),
					extractionConfidenceKey: schema.Number(),
					dealscout.RequestKindKey: schema.Enum("", dealscout.RequestKindExplicit, dealscout.RequestKindNeed).
						Describe("For new_opportunity: explicit_request when the buyer asks us outright for a quotation, proposal, offer, RFI, RFQ or vendor brief; need for any other need. Empty for other kinds."),
					dealscout.BudgetQuoteKey: schema.String().
						Describe("For new_opportunity: the cited message's own words that state their budget, copied exactly, or empty."),
					"readiness_kind": schema.Enum(append([]string{""}, buyerreadiness.Kinds...)...).
						Describe("For buyer_readiness: what the buyer showed. Empty for every other kind."),
					dealscout.ModelDecisionDateKey: schema.String().
						Describe("For new_opportunity: the day they say they decide or need it by, as YYYY-MM-DD resolved against the message date, or empty."),
				},
				paramKind, "message_id", "summary", claimQuoteKey, "due_date", "promiser_ref", extractionConfidenceKey,
				commitmentMeaningField, "restated_message_id", "restated_quote", commitmentRecipientsKey,
				"buyer_ref", "commercial_role", "lifecycle_scope", "workstream",
				dealscout.RequestKindKey, dealscout.BudgetQuoteKey, dealscout.ModelDecisionDateKey, "readiness_kind",
			)),
		},
		"events",
	))
}
