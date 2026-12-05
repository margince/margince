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
    "addChannel.step.checks",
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
    "addChannel.step.connect",
    "addChannel.step.webhook",
    "addChannel.step.firstMessage",
  ],
};

/** Where the first message stands. `starting` is before the listening has
 *  read what came earlier, so no test message is asked for yet. */
export type Arrival =
  | Readonly<{ state: "starting" }>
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
  if (baseline === undefined) return { state: "starting" };
  const received = account?.lastReceivedAt;
  if (!received || received === baseline) {
    return { state: "listening" };
  }
  const processed = account.lastProcessedAt;
  if (processed && Date.parse(processed) >= Date.parse(received)) {
    return { state: "filed", at: received };
  }
  if (account.lastErrorClass) return { state: "failed", at: received };
  return { state: "received", at: received };
}

/**
 * The newest message the company bot carried that was not in the capture
 * activity when the listening began. `seen` holds the ids read then.
 */
export function botArrival(
  entries: readonly TraceEntry[] | undefined,
  seen: ReadonlySet<string> | undefined,
): Arrival {
  if (!entries || !seen) return { state: "starting" };
  const entry = entries.find(
    (candidate) =>
      candidate.connector === "telegram" && !seen.has(candidate.id),
  );
  if (!entry) return { state: "listening" };
  // Only a captured message is on a contact's History: a suppressed one is
  // filed under nobody, and a deferred one waits for its sender check.
  return entry.outcome_now === "captured"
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

/**
 * The links the owner-link step offers, and the one it goes on with. The
 * link picked earlier stays offered once approved, so Back from a later step
 * still finds it; any other approved link is not offered.
 */
export function linkChoices(
  links: readonly BusinessLink[] | undefined,
  picked: string | undefined,
): Readonly<{ choices: BusinessLink[]; chosen: BusinessLink | undefined }> {
  const pending = pendingLinks(links);
  const approved = links?.find(
    (link) => link.id === picked && link.status === "connected",
  );
  const choices = approved ? [approved, ...pending] : pending;
  return {
    choices,
    chosen: choices.find((link) => link.id === picked) ?? choices.at(0),
  };
}

/** The answer of the last check that finished, or undefined while a check
 *  runs or after it failed, so no step goes on from an older answer. */
export function settledAnswer<T>(
  check: Readonly<{ data?: T; isFetching: boolean; isError: boolean }>,
): T | undefined {
  return check.isFetching || check.isError ? undefined : check.data;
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
