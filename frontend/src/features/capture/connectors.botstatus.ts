// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { MessageKey } from "../../i18n/en";
import { statusLabel } from "../../lib/connector-status";

type ChannelConnection = components["schemas"]["ChannelConnection"];

// Why a stopped Telegram bot stopped, one remedy per cause. The poller parks a
// bot as `error` when another reader holds its updates. It parks it as
// `reauth_required` when Telegram refuses its token.
const TELEGRAM_STOP_REASON: Partial<
  Readonly<Record<ChannelConnection["status"], MessageKey>>
> = {
  error: "connectors.telegramRivalReason",
  reauth_required: "connectors.telegramTokenReason",
};

// The same causes as worded on a linked account's row, which sends the reader
// to the bot row, where the fix is.
const LINKED_STOP_REASON: typeof TELEGRAM_STOP_REASON = {
  error: "connectors.tgbiz.botRival",
  reauth_required: "connectors.tgbiz.botTokenRefused",
};

/** Why a stopped bot's linked accounts receive nothing, when the bot's status
 *  says. */
export function linkedStopReason(
  status: ChannelConnection["status"],
): MessageKey | undefined {
  return LINKED_STOP_REASON[status];
}

/** Whether a bot no longer polls, so nothing reaches its linked accounts. */
export function botStopped(status: ChannelConnection["status"]): boolean {
  return Object.hasOwn(TELEGRAM_STOP_REASON, status);
}

/** The statuses the retry endpoint accepts; any other bot has nothing to replay. */
const RETRYABLE_STATUSES: ReadonlySet<ChannelConnection["status"]> = new Set([
  "connected",
  "reauth_required",
]);

/** Whether "Retry failed events" can act on a bot in this status. */
export function botRetryable(status: ChannelConnection["status"]): boolean {
  return RETRYABLE_STATUSES.has(status);
}

// A chat link bot (Dispact, Slack, Teams) is parked as `reauth_required` when
// its service refuses the token; it has no other stop.
const CHAT_BOT_STOP_REASON: typeof TELEGRAM_STOP_REASON = {
  reauth_required: "connectors.botTokenReason",
};

/** Why a stopped chat link bot stopped, and what fixes it. */
export function chatBotStopReason(
  status: ChannelConnection["status"],
): MessageKey | undefined {
  return CHAT_BOT_STOP_REASON[status];
}

/** Why a stopped Telegram bot stopped, and what fixes it. */
export function botStopReason(
  status: ChannelConnection["status"],
): MessageKey | undefined {
  return TELEGRAM_STOP_REASON[status];
}

/** The badge of a messaging row. A broken account reads "Needs attention" and
 *  its reason line names the cause, as the catalog's ProviderRow asks. */
export function messagingStatusLabel(
  status: ChannelConnection["status"],
): MessageKey {
  return status === "reauth_required" || status === "error"
    ? "connectors.business.attention"
    : statusLabel(status);
}
