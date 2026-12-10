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

/** A step as the page address names it. */
export type StepId =
  | "token"
  | "checks"
  | "owner"
  | "approve"
  | "app"
  | "connect"
  | "webhook"
  | "message";

export const STEP_TITLES: Readonly<Record<StepId, MessageKey>> = {
  token: "addChannel.step.token",
  checks: "addChannel.step.checks",
  owner: "addChannel.step.ownerLinks",
  approve: "addChannel.step.approve",
  app: "addChannel.step.zaloApp",
  connect: "addChannel.step.connect",
  webhook: "addChannel.step.webhook",
  message: "addChannel.step.firstMessage",
};

/** The steps of each channel, in the order its setup works. */
export const CHANNEL_STEPS: Readonly<
  Record<CustomerChannel, readonly StepId[]>
> = {
  bot: ["token", "checks", "message"],
  account: ["checks", "owner", "approve", "message"],
  whatsapp: ["connect", "webhook", "message"],
  zalo: ["app", "webhook", "connect", "message"],
};

/** The step that makes or picks the account the later steps work on. A later
 *  step whose account is missing or gone goes back to it. */
export const ACCOUNT_STEP: Readonly<Record<CustomerChannel, StepId>> = {
  bot: "token",
  account: "owner",
  whatsapp: "connect",
  zalo: "connect",
};

/** Whether `step` comes after the step that names the account. */
export function needsAccount(channel: CustomerChannel, step: StepId): boolean {
  const steps = CHANNEL_STEPS[channel];
  return steps.indexOf(step) > steps.indexOf(ACCOUNT_STEP[channel]);
}

/** How a business account was connected: `meta` is Embedded Signup. */
export type ConnectedVia = "meta";

/** Steps an account connected `via` has no need of. Meta checks a signup
 *  number's callback before it subscribes it, so no webhook is pasted. */
export function skippedSteps(
  channel: CustomerChannel,
  via: ConnectedVia | undefined,
): readonly StepId[] {
  return channel === "whatsapp" && via === "meta" ? ["webhook"] : [];
}

/** The first step after `channel`'s account step that the account still needs. */
export function stepAfterConnect(
  channel: CustomerChannel,
  via: ConnectedVia | undefined,
): StepId {
  const steps = CHANNEL_STEPS[channel];
  const skipped = skippedSteps(channel, via);
  const after = steps
    .slice(steps.indexOf(ACCOUNT_STEP[channel]) + 1)
    .find((step) => !skipped.includes(step));
  return after ?? "message";
}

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

/** Where the reply from the provider's own app stands, asked for once the
 *  test message is filed. `arrived` is a newer delivery that is no filed
 *  reply yet: maybe the reply on its way, maybe another message. `failed` says
 *  the account could not file its newest delivery. `late` has waited past
 *  `ECHO_WAIT_MS` with nothing new, and still listens. */
export type ReplyEcho =
  | Readonly<{ state: "listening" }>
  | Readonly<{ state: "late" }>
  | Readonly<{ state: "filed"; at: string }>
  | Readonly<{ state: "arrived"; at: string; failed: boolean }>;

/** Typing the reply takes the admin a minute or two, and the provider and
 *  the filing take seconds. Past this, the step says why none came. */
export const ECHO_WAIT_MS = 3 * 60_000;

type EchoTimes = AccountTimes & Readonly<{ lastEchoAt?: string | null }>;

const later = (time: string, than: string) =>
  Date.parse(time) > Date.parse(than);

/** Where the wait for the app reply starts: the receipt of the filed test
 *  message, and the account's newest echo when the setup step began. */
export type EchoStart = Readonly<{ receivedAt: string; echoAt: string | null }>;

/**
 * The account's app reply since `from`. Any echo newer than the one the
 * account had when the step began is the reply. It is not compared with the
 * test message's receipt: a reply that lands in the same poll, or while the
 * tab is in the background, can be read as that receipt. Only `waitedMs`,
 * measured on the browser's own clock from when the line showed, ends the
 * wait.
 */
export function replyEcho(
  account: EchoTimes | undefined,
  from: EchoStart,
  waitedMs: number,
): ReplyEcho {
  const echo = account?.lastEchoAt;
  if (echo && (from.echoAt === null || later(echo, from.echoAt))) {
    return { state: "filed", at: echo };
  }
  const received = account?.lastReceivedAt;
  const processed = account?.lastProcessedAt;
  if (
    received &&
    later(received, from.receivedAt) &&
    !(processed && Date.parse(processed) >= Date.parse(received))
  ) {
    return {
      state: "arrived",
      at: received,
      failed: Boolean(account.lastErrorClass),
    };
  }
  return waitedMs >= ECHO_WAIT_MS ? { state: "late" } : { state: "listening" };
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
