// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

// ProviderAcceptedSQL holds for a comms_outbound row whose message the provider
// took, also when its receipt was lost. A provider may answer with an empty id.
func ProviderAcceptedSQL(delivery string) string {
	return `(` + delivery + `.status = 'sent' OR ` + delivery + `.status = 'parked' AND ` + delivery + `.provider_message_id IS NOT NULL)`
}

// SentInstantSQL is when the provider took an accepted message. A lost receipt
// leaves no sent_at, so the handover, committed before each provider call, dates it.
func SentInstantSQL(delivery string) string {
	return `coalesce(` + delivery + `.sent_at, ` + delivery + `.handover_at)`
}

// DeliveryStatusSQL is the status a reader is told: an accepted message is sent.
func DeliveryStatusSQL(delivery string) string {
	return `CASE WHEN ` + ProviderAcceptedSQL(delivery) + ` THEN 'sent' ELSE ` + delivery + `.status END`
}
