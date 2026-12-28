import type { Translator } from "../i18n";
import type { MessageKey } from "../i18n/en";

// One sentence per code a parked or bounced delivery carries
// (`reason_code` on EmailDelivery, `delivery_reason_code` on ScheduledSend).
// Each says what stopped the message and who can fix it. Consent codes are
// the consent engine's own; the rest come from backend deliveryreason.
const REASON_KEYS: Readonly<Record<string, MessageKey>> = {
  sent_by_hand: "deliveryReason.sentByHand",
  footer_incomplete: "deliveryReason.footer",
  legal_requirements: "deliveryReason.legal",
  marketing_objection: "deliveryReason.objected",
  consent_withdrawn: "deliveryReason.objected",
  subject_request: "deliveryReason.objected",
  opted_out_after_request: "deliveryReason.objected",
  processing_restricted: "deliveryReason.restricted",
  no_marketing_consent: "deliveryReason.noPermission",
  marketing_permission_required: "deliveryReason.noPermission",
  marketing_consent_required: "deliveryReason.noPermission",
  unconfirmed_double_opt_in: "deliveryReason.unconfirmed",
  no_compatible_evidence: "deliveryReason.noReason",
  deal_not_requested: "deliveryReason.noReason",
  lawful_basis_unconfirmed: "deliveryReason.noReason",
  legacy_transactional_unevidenced: "deliveryReason.noReason",
  claim_contradicts_resolution: "deliveryReason.noReason",
  unknown_purpose: "deliveryReason.noReason",
  frequency_cap_reached: "deliveryReason.tooMany",
  recipient_resolves_to_no_single_subject: "deliveryReason.noSingleContact",
  subject_label_missing: "deliveryReason.label",
  subject_labels_conflict: "deliveryReason.label",
  hard_bounce: "deliveryReason.bouncedBefore",
  bounced: "deliveryReason.bounced",
  consent_refused: "deliveryReason.refused",
  send_scope_missing: "deliveryReason.sendScope",
  connection_rejected: "deliveryReason.connectionRejected",
  no_mailbox: "deliveryReason.noMailbox",
  mailbox_cannot_send: "deliveryReason.cannotSend",
  shared_mailbox_gone: "deliveryReason.sharedMailbox",
  sender_inactive: "deliveryReason.senderInactive",
  file_unavailable: "deliveryReason.fileGone",
  files_not_carried: "deliveryReason.filesNotCarried",
  caption_too_long: "deliveryReason.captionTooLong",
  retries_exhausted: "deliveryReason.retries",
  outcome_unknown: "deliveryReason.outcomeUnknown",
  deferred_too_long: "deliveryReason.waitedTooLong",
  mail_setup_incomplete: "deliveryReason.setup",
  reply_window_closed: "deliveryReason.replyWindowClosed",
  chat_with_colleague: "deliveryReason.chatWithColleague",
  recipient_refused: "deliveryReason.recipientRefused",
  recipient_not_allowed: "deliveryReason.recipientNotAllowed",
  undelivered: "deliveryReason.undelivered",
};

// The codes whose sentence names a mailbox. A chat reply goes out through a
// messaging account, so it gets the same cause in that account's words.
const CHANNEL_REASON_KEYS: Readonly<Record<string, MessageKey>> = {
  no_mailbox: "deliveryReason.channelNotConnected",
  mailbox_cannot_send: "deliveryReason.channelNotConnected",
  shared_mailbox_gone: "deliveryReason.channelNotReader",
  sender_inactive: "deliveryReason.channelSenderInactive",
  retries_exhausted: "deliveryReason.channelRetries",
};

/**
 * Why a message did not arrive, as a plain sentence in the reader's language.
 * An unknown or missing code gets one neutral sentence, never the stored text,
 * which is written for an operator. `channelProvider` names the network of a
 * channel message; a mail message has none.
 */
export function deliveryReasonSentence(
  t: Translator,
  code: string | null | undefined,
  channelProvider?: string,
): string {
  if (code && channelProvider) {
    if (code === "connection_rejected")
      return t(channelCredentialKey(channelProvider));
    const channelKey = CHANNEL_REASON_KEYS[code];
    if (channelKey) return t(channelKey);
  }
  return t((code && REASON_KEYS[code]) || "deliveryReason.other");
}

// Each card fixes a refused credential with its own action: the Telegram bot
// replaces its token, a messaging account replaces its credentials.
function channelCredentialKey(channelProvider: string): MessageKey {
  return channelProvider === "telegram"
    ? "deliveryReason.connectionRejectedBot"
    : "deliveryReason.connectionRejectedChannel";
}

/**
 * True when the provider may have accepted the message and never said so.
 * Such a delivery is worded as unconfirmed, never as failed.
 */
export function deliveryUnconfirmed(code: string | null | undefined): boolean {
  return code === "outcome_unknown";
}
