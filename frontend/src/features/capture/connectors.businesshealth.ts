// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ProviderRowTone } from "../../design-system/providerrow";
import type { PluralTranslator, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { errorClassKey } from "../../lib/connector-status";
import { valueFor } from "../../lib/labelfor";
import type { ZaloHealth } from "./connectors.businessapi";

type BusinessHealth = Readonly<{
  status: string;
  captureEnabled?: boolean;
  lastReceivedAt?: string | null;
  lastProcessedAt?: string | null;
  lastErrorClass?: string | null;
  failedEvents?: boolean;
  refusedDeliveries?: number;
  refusedSince?: string | null;
  failedMediaDownloads?: number;
  failedMediaSince?: string | null;
  canAskColleagues?: boolean | null;
  readerTeamId?: string | null;
  linkChangedAt?: string | null;
  heldForApproval?: number | null;
}>;

/** What a row knows beyond the account itself. `now` turns on the lag check;
 *  `botStopped` says the Telegram bot that carries the account is not polling. */
export type BusinessHealthContext = Readonly<{
  now?: number;
  botStopped?: boolean;
  /** Why the bot stopped, when its own row knows, in place of the plain wait. */
  botCause?: MessageKey;
  /** The account's credentials are the bot's, so a failure points at the bot
   *  row: a Telegram Business row has no Replace credentials of its own. */
  credentialsOnBot?: boolean;
  /** The sentence `refusalReason` wrote, which leads the row's reason. */
  refusal?: string | null;
  /** The sentence `reapprovalReason` wrote, which replaces the undated one. */
  reapproval?: string | null;
  /** The provider's own sentence on why its credentials were refused, such as
   *  `renewalRefusalReason`'s, which replaces the plain advice to renew access. */
  renewal?: string | null;
  /** Sentences after the explanation, such as a Zalo OA's colleague batches. */
  after?: readonly string[];
  /** Times after the receipt times, such as a Zalo OA's token renewal. */
  times?: readonly string[];
  /** Where a WhatsApp number's Meta access stands (`metaAccess`). */
  metaAccess?: MetaAccess;
}>;

// The worker files a message within seconds. Two minutes leaves room for a
// retry; ten minutes since anything was filed is no longer a slow batch.
const FILING_GRACE_MS = 2 * 60_000;
const FILING_LAG_MS = 10 * 60_000;

/** Whether the newest received message waits unfiled past what a working
 *  worker needs. Steady traffic hides a stopped worker until the next pause:
 *  the account reports receipt and success times, never a queue age. */
export function filingDelayed(
  account: BusinessHealth,
  now: number | undefined,
): boolean {
  if (now === undefined || !account.lastReceivedAt) return false;
  const received = Date.parse(account.lastReceivedAt);
  const processed = account.lastProcessedAt
    ? Date.parse(account.lastProcessedAt)
    : undefined;
  if (processed !== undefined && processed >= received) return false;
  return (
    now - received > FILING_GRACE_MS &&
    now - (processed ?? received) > FILING_LAG_MS
  );
}

/** Whether the server judged the bot silent: no poll within the grace its
 *  poll cadence needs. The browser clock plays no part in it. */
export function pollStopped(
  bot: Readonly<{ pollingStopped?: boolean }>,
): boolean {
  return bot.pollingStopped === true;
}

/** Whether the bot polled within that grace: a bot never polled has not. */
export function polledRecently(
  bot: Readonly<{ lastPolledAt?: string | null; pollingStopped?: boolean }>,
): boolean {
  return Boolean(bot.lastPolledAt) && !pollStopped(bot);
}

/** Whether a connected bot waits for its first poll and the server still calls
 *  that wait normal. A parked bot does not wait: nothing polls it. */
export function awaitingFirstPoll(
  bot: Readonly<{
    status: string;
    lastPolledAt?: string | null;
    pollingStopped?: boolean;
  }>,
): boolean {
  return bot.status === "connected" && !bot.lastPolledAt && !pollStopped(bot);
}

/** Why a connected bot is silent: when it last polled, that its first poll is
 *  on its way, or that it never polled within the grace. */
export function notPolledReason(
  bot: Readonly<{ lastPolledAt?: string | null; pollingStopped?: boolean }>,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
): string {
  if (bot.lastPolledAt) {
    return t("connectors.telegramNotPolled", { date: date(bot.lastPolledAt) });
  }
  return pollStopped(bot)
    ? t("connectors.telegramNeverPolled")
    : t("connectors.telegramFirstPoll");
}

/** When an account approved before waits again, the dated sentence that says
 *  what the wait has cost so far. The server dates only such a wait. */
export function reapprovalReason(
  account: BusinessHealth,
  words: Readonly<{ t: ReturnType<typeof useT>; plural: PluralTranslator }>,
  formatCount: (count: number) => string,
  date: (instant: string) => string,
): string | null {
  if (account.status !== "pending_approval" || !account.linkChangedAt)
    return null;
  const held = account.heldForApproval ?? 0;
  const on = date(account.linkChangedAt);
  return held > 0
    ? words.plural("connectors.tgbiz.changedHeld", held, {
        count: formatCount(held),
        date: on,
      })
    : words.t("connectors.tgbiz.changedOn", { date: on });
}

/** Whether deliveries naming the account fail their signature check. A stored
 *  message sets the server's count back to zero, so any count is current. */
export function deliveriesRefused(account: BusinessHealth): boolean {
  return (account.refusedDeliveries ?? 0) > 0;
}

/** The sentence that counts the refused deliveries, or null when none are.
 *  `base` names the secret the provider signs with. */
export function refusalReason(
  account: BusinessHealth,
  base:
    | "connectors.business.refusedWhatsApp"
    | "connectors.business.refusedZalo",
  plural: PluralTranslator,
  formatCount: (count: number) => string,
  date: (instant: string) => string,
): string | null {
  if (!deliveriesRefused(account) || !account.refusedSince) return null;
  const count = account.refusedDeliveries ?? 0;
  return plural(base, count, {
    count: formatCount(count),
    date: date(account.refusedSince),
  });
}

/** The sentence that counts the files the account's messages lost because
 *  their download failed, or null when none did. A message whose files were
 *  all kept sets the server's count back to zero. */
export function mediaFailureReason(
  account: BusinessHealth,
  plural: PluralTranslator,
  formatCount: (count: number) => string,
  date: (instant: string) => string,
): string | null {
  const count = account.failedMediaDownloads ?? 0;
  if (count === 0 || !account.failedMediaSince) return null;
  return plural("connectors.business.mediaFailed", count, {
    count: formatCount(count),
    date: date(account.failedMediaSince),
  });
}

// A refused credential or permission is fixed by the admin, never by Retry.
// It mirrors the server's credentialChatClasses, and a gate holds them equal.
const CREDENTIAL_ERROR_CLASSES: ReadonlySet<string> = new Set([
  "auth",
  "forbidden",
]);

// Every other failure is retried by the work's own job. Until its tries run
// out and leave failed work, the row keeps its state and asks nothing.
function stillRetrying(account: BusinessHealth): boolean {
  const errorClass = account.lastErrorClass ?? "";
  return (
    errorClass !== "" &&
    !CREDENTIAL_ERROR_CLASSES.has(errorClass) &&
    account.failedEvents !== true
  );
}

/** Whether to offer Retry failed events: where System health counts the
 *  account's unfiled work (`messagingConcernOf` on the server), which is work
 *  that ran out of its retries. A paused account replays nothing. */
export function retainsFailedWork(account: BusinessHealth): boolean {
  return account.captureEnabled !== false && account.failedEvents === true;
}

export function businessAccountState(
  account: BusinessHealth,
  context: BusinessHealthContext = {},
): {
  tone: ProviderRowTone;
  label: MessageKey;
} {
  if (account.status === "pending_approval")
    return { tone: "warning", label: "connectors.tgbiz.statusPending" };
  if (account.status === "disconnected")
    return { tone: "default", label: "connectors.business.disconnected" };
  if (context.metaAccess === "ended")
    return { tone: "warning", label: "connectors.whatsapp.accessEnded" };
  if (
    account.status !== "connected" ||
    (account.lastErrorClass && !stillRetrying(account)) ||
    account.canAskColleagues === false
  )
    return { tone: "warning", label: "connectors.business.attention" };
  if (deliveriesRefused(account))
    return { tone: "warning", label: "connectors.business.refused" };
  if (context.metaAccess === "ending")
    return { tone: "warning", label: "connectors.whatsapp.accessEnding" };
  if (account.captureEnabled === false)
    return { tone: "default", label: "connectors.business.captureOff" };
  if (context.botStopped)
    return { tone: "warning", label: "connectors.tgbiz.statusPaused" };
  if (filingDelayed(account, context.now))
    return { tone: "warning", label: "connectors.business.delayed" };
  return {
    tone: account.lastReceivedAt ? "success" : "default",
    label: account.lastReceivedAt
      ? "connectors.business.receiving"
      : "connectors.business.awaiting",
  };
}

// Each sentence names a fix the row offers. A Telegram Business row's
// credentials are the bot's, so its token problems point at the bot row.
// Retry replays only work failed since capture last resumed. It is offered
// only while capture is on, so a paused row cannot send its reader there.
function errorExplanation(
  account: BusinessHealth,
  paused: boolean,
  context: BusinessHealthContext,
): MessageKey {
  if (context.credentialsOnBot && account.lastErrorClass === "auth")
    return "connectors.tgbiz.botTokenRefused";
  if (
    context.credentialsOnBot &&
    account.lastErrorClass === "forbidden" &&
    account.failedEvents !== true
  )
    return "connectors.tgbiz.permissionRefused";
  if (!context.credentialsOnBot && account.lastErrorClass === "forbidden")
    return "connectors.business.permissionHelp";
  if (!context.credentialsOnBot && account.lastErrorClass === "auth") {
    if (account.failedEvents !== true)
      return "connectors.business.authErrorReplace";
    return paused
      ? "connectors.business.authErrorPaused"
      : "connectors.business.authError";
  }
  if (paused) return "connectors.business.processingErrorPaused";
  return context.credentialsOnBot
    ? "connectors.tgbiz.processingError"
    : "connectors.business.processingError";
}

// The one sentence that says what holds the account up, most urgent first.
function progressExplanation(
  account: BusinessHealth,
  paused: boolean,
  context: BusinessHealthContext,
): MessageKey | undefined {
  if (account.canAskColleagues === false)
    return "connectors.tgbiz.replyPermissionMissing";
  if (account.status === "pending_approval")
    return account.readerTeamId
      ? "connectors.tgbiz.approveAgain"
      : "connectors.tgbiz.approveBeforeTest";
  if (account.status === "reauth_required")
    return context.renewal ? undefined : "connectors.business.reauthHelp";
  if (account.lastErrorClass && !stillRetrying(account))
    return errorExplanation(account, paused, context);
  if (deliveriesRefused(account)) return undefined;
  if (!paused && context.botStopped)
    return context.botCause ?? "connectors.tgbiz.botStopped";
  if (paused) return undefined;
  return capturingExplanation(account, context);
}

// The sentence for a row that captures and needs no one. A provider that
// limits or cannot be reached names itself; a delay outranks any other retry,
// since a stopped worker retries nothing.
function capturingExplanation(
  account: BusinessHealth,
  context: BusinessHealthContext,
): MessageKey | undefined {
  const errorClass = account.lastErrorClass;
  if (
    stillRetrying(account) &&
    (errorClass === "rate_limited" || errorClass === "unreachable")
  )
    return errorClassKey(errorClass);
  if (filingDelayed(account, context.now))
    return "connectors.business.delayedHelp";
  if (stillRetrying(account)) return "connectors.business.retrying";
  // The hint is for a row that has had no message yet. After one, the row
  // reports health; the full test stays in the setup guide.
  return account.lastReceivedAt ? undefined : "connectors.business.testSetup";
}

export function businessAccountProgress(
  account: BusinessHealth,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
  context: BusinessHealthContext = {},
): string {
  return businessAccountProgressLines(account, t, date, context).join(" ");
}

/** businessAccountProgress as two lines: why the row needs someone, then its
 *  times. Either may be missing. */
export function businessAccountProgressLines(
  account: BusinessHealth,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
  context: BusinessHealthContext = {},
): string[] {
  if (account.status === "disconnected")
    return [t("connectors.tgbiz.offReason")];
  const paused = account.captureEnabled === false;
  const explanation = progressExplanation(account, paused, context);
  const reapproval =
    account.status === "pending_approval" ? (context.reapproval ?? null) : null;
  // The dated sentence says more than the plain approval one, so it replaces it.
  const replaced =
    reapproval !== null &&
    (explanation === "connectors.tgbiz.approveAgain" ||
      explanation === "connectors.tgbiz.approveBeforeTest");
  const sentences = [
    paused ? t("connectors.business.captureOffReason") : null,
    context.refusal ?? null,
    context.renewal ?? null,
    explanation && !replaced ? t(explanation) : null,
    reapproval,
    ...(context.after ?? []),
  ];
  // The filed time differs from the received one only while filing lags.
  const times = [
    account.lastReceivedAt
      ? t("connectors.business.lastReceived", {
          date: date(account.lastReceivedAt),
        })
      : null,
    account.lastProcessedAt && filingDelayed(account, context.now)
      ? t("connectors.business.lastProcessed", {
          date: date(account.lastProcessedAt),
        })
      : null,
    ...(context.times ?? []),
  ];
  return [
    sentences.filter(Boolean).join(" "),
    times.filter(Boolean).join(" · "),
  ].filter(Boolean);
}

// Each renewal refusal names what the admin does next. The contract's closed
// list keys the map, so a class without a sentence fails the type check.
const RENEWAL_REFUSAL: Readonly<
  Record<NonNullable<ZaloHealth["tokenRenewalRefusal"]>, MessageKey>
> = {
  grant_refused: "connectors.zalo.renewal.grantRefused",
  renewal_lost: "connectors.zalo.renewal.renewalLost",
  unreachable: "connectors.zalo.renewal.unreachable",
  rate_limited: "connectors.zalo.renewal.rateLimited",
  renewal_failed: "connectors.zalo.renewal.renewalFailed",
};

/** Why the last renewal of a Zalo OA's tokens failed, or null after one that
 *  kept a pair. A class a newer server sends leaves the plain advice. */
export function renewalRefusalReason(
  account: Partial<ZaloHealth>,
  t: ReturnType<typeof useT>,
): string | null {
  if (!account.tokenRenewalRefusal) return null;
  const key = valueFor(RENEWAL_REFUSAL, account.tokenRenewalRefusal, null);
  return key ? t(key) : null;
}

/** Why the provider refused the account's credentials, in its own words: a
 *  Zalo renewal refusal, or the provider's `reauthCopy` once access needs
 *  renewing. */
export function credentialRefusal(
  account: Partial<ZaloHealth> & Readonly<{ status: string }>,
  t: ReturnType<typeof useT>,
  reauthCopy: MessageKey | undefined,
): string | null {
  const renewal = renewalRefusalReason(account, t);
  if (renewal || account.status !== "reauth_required" || !reauthCopy)
    return renewal;
  return t(reauthCopy);
}

/** The sentences that count a Zalo OA's colleague batches, waiting first. */
export function colleagueBatchReasons(
  account: Partial<ZaloHealth>,
  plural: PluralTranslator,
  formatCount: (count: number) => string,
): string[] {
  const held = account.heldColleagueBatches ?? 0;
  const expired = account.expiredColleagueBatches ?? 0;
  return [
    held > 0
      ? plural("connectors.zalo.heldBatches", held, {
          count: formatCount(held),
        })
      : null,
    expired > 0
      ? plural("connectors.zalo.expiredBatches", expired, {
          count: formatCount(expired),
        })
      : null,
  ].filter((sentence) => sentence !== null);
}

/** When a connected Zalo OA's token renews and when it was last renewed. A
 *  renewal past due waits for the next pass, so it reads as due, not as late. */
export function tokenRenewalTimes(
  account: Partial<ZaloHealth> & Readonly<{ status: string }>,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
  relative: (instant: string) => string,
  now: number,
): string[] {
  const times: string[] = [];
  const renewsAt = account.tokenRenewsAt;
  if (account.status === "connected" && renewsAt) {
    times.push(
      Date.parse(renewsAt) > now
        ? t("connectors.zalo.renewsIn", { when: relative(renewsAt) })
        : t("connectors.zalo.renewalDue"),
    );
  }
  if (account.lastRenewedAt) {
    times.push(
      t("connectors.zalo.lastRenewed", { date: date(account.lastRenewedAt) }),
    );
  }
  return times;
}

/** Where a WhatsApp number's Meta access stands. Only a number connected with
 *  Meta has `tokenWarnsAt`; the server sets it, so the window lives there. */
export type MetaAccess = "lasting" | "ending" | "ended";

type MetaToken = Readonly<{
  tokenExpiresAt?: string | null;
  tokenWarnsAt?: string | null;
}>;

export function metaAccess(account: MetaToken, now: number): MetaAccess {
  if (!account.tokenWarnsAt || !account.tokenExpiresAt) return "lasting";
  if (now >= Date.parse(account.tokenExpiresAt)) return "ended";
  return now >= Date.parse(account.tokenWarnsAt) ? "ending" : "lasting";
}

/** The sentence that names the day Meta ends a number's access, once the
 *  number warns of it, with Connect with Meta again as the fix. */
export function metaAccessReason(
  account: MetaToken,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
  now: number,
): string | null {
  const access = metaAccess(account, now);
  if (access === "lasting" || !account.tokenExpiresAt) return null;
  return t(
    access === "ended"
      ? "connectors.whatsapp.accessEndedReason"
      : "connectors.whatsapp.accessEndingReason",
    { date: date(account.tokenExpiresAt) },
  );
}

/** Until when Meta accepts a number's token, while no warning names it. */
export function metaAccessTimes(
  account: MetaToken,
  t: ReturnType<typeof useT>,
  date: (instant: string) => string,
  now: number,
): string[] {
  if (!account.tokenWarnsAt || !account.tokenExpiresAt) return [];
  if (metaAccess(account, now) !== "lasting") return [];
  return [
    t("connectors.whatsapp.accessUntil", {
      date: date(account.tokenExpiresAt),
    }),
  ];
}
