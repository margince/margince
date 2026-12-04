// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { ChecklistStepState } from "../../design-system/checklist";
import type { MessageKey } from "../../i18n/en";

type TraceEntry = components["schemas"]["CaptureTraceEntry"];
type BusinessLink = components["schemas"]["TelegramBusinessConnection"];

export const CUSTOMER_CHANNELS = [
  "bot",
  "account",
  "whatsapp",
  "zalo",
] as const;
export type CustomerChannel = (typeof CUSTOMER_CHANNELS)[number];

/** The steps of each channel, in the order its setup works. */
export const CHANNEL_STEPS: Readonly<
  Record<CustomerChannel, readonly MessageKey[]>
> = {
  bot: [
    "addChannel.step.token",
    "addChannel.step.checks",
    "addChannel.step.firstMessage",
  ],
  account: [
    "addChannel.step.before",
    "addChannel.step.ownerLinks",
    "addChannel.step.approve",
    "addChannel.step.firstMessage",
  ],
  whatsapp: [
    "addChannel.step.connect",
    "addChannel.step.webhook",
    "addChannel.step.firstMessage",
  ],
  zalo: [
    "addChannel.step.console",
    "addChannel.step.values",
    "addChannel.step.webhook",
    "addChannel.step.firstMessage",
  ],
};

/** Where the first message stands since the listening began. */
export type Arrival =
  | Readonly<{ state: "listening" }>
  | Readonly<{ state: "received"; at: string }>
  | Readonly<{ state: "filed"; at: string; entry?: TraceEntry }>
  | Readonly<{ state: "failed"; at: string; entry?: TraceEntry }>;

type AccountTimes = Readonly<{
  lastReceivedAt?: string | null;
  lastProcessedAt?: string | null;
  lastErrorClass?: string | null;
}>;

/**
 * A business account's first message after `baseline`, the receipt time read
 * when the listening began. Times are compared as the server wrote them, so a
 * browser clock that runs wrong cannot make an old message read as new.
 */
export function accountArrival(
  account: AccountTimes | undefined,
  baseline: string | null | undefined,
): Arrival {
  const received = account?.lastReceivedAt;
  if (baseline === undefined || !received || received === baseline) {
    return { state: "listening" };
  }
  const processed = account.lastProcessedAt;
  if (processed && Date.parse(processed) >= Date.parse(received)) {
    return { state: "filed", at: received };
  }
  if (account.lastErrorClass) return { state: "failed", at: received };
  return { state: "received", at: received };
}

// A landed message is on a contact's History, whatever the sender check says
// about the sender later. The other two outcomes never reached a record.
const LANDED: ReadonlySet<TraceEntry["outcome"]> = new Set([
  "captured",
  "deferred",
  "suppressed",
]);

/**
 * The newest message the company bot carried that was not in the capture
 * activity when the listening began. `seen` holds the ids read then.
 */
export function botArrival(
  entries: readonly TraceEntry[] | undefined,
  seen: ReadonlySet<string> | undefined,
): Arrival {
  if (!entries || !seen) return { state: "listening" };
  const entry = entries.find(
    (candidate) =>
      candidate.connector === "telegram" && !seen.has(candidate.id),
  );
  if (!entry) return { state: "listening" };
  return LANDED.has(entry.outcome_now)
    ? { state: "filed", at: entry.occurred_at, entry }
    : { state: "failed", at: entry.occurred_at, entry };
}

/** Links that wait for an admin, newest first. */
export function pendingLinks(
  links: readonly BusinessLink[] | undefined,
): BusinessLink[] {
  return (links ?? [])
    .filter((link) => link.status === "pending_approval")
    .sort((a, b) => Date.parse(b.connectedAt) - Date.parse(a.connectedAt));
}

/** One condition an account link needs before its owner links the bot. */
export type Readiness = Readonly<{
  id: "bot" | "business" | "team";
  state: Exclude<ChecklistStepState, "waiting">;
}>;

/**
 * What a Telegram account link needs first, in order: a bot that polls,
 * Business Mode on it, and a team to read the account. The first not done is
 * current. `businessMode` is undefined until Telegram has answered.
 */
export function accountReadiness(
  conditions: Readonly<{
    botPolling: boolean;
    businessMode: boolean | undefined;
    teams: number | undefined;
  }>,
): Readiness[] {
  const done = {
    bot: conditions.botPolling,
    business: conditions.businessMode === true,
    team: (conditions.teams ?? 0) > 0,
  };
  const order = ["bot", "business", "team"] as const;
  const next = order.find((id) => !done[id]);
  return order.map((id) => {
    if (done[id]) return { id, state: "done" };
    return { id, state: id === next ? "current" : "open" };
  });
}
