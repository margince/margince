// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { formatMomentShort } from "../format/activitywhen";
import { calendarDay } from "../format/calendarday";
import { calendarDaysUntil } from "../format/daysuntil";
import {
  formatDueCompact,
  formatMoneyWhole,
  formatNumber,
  formatTimeOfDay,
} from "../format/format";
import { formatRelativeTime } from "../format/relativetime";
import { type Locale, pluralKey, type Translator } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { recordRoute } from "./entity";
import type { HomeDealRow, HomeDealState } from "./homedeals";
import { routeHash } from "./router";

/** What colours the row's mark: a deal's state, or Other work. */
export type HomeMark =
  | "act_now"
  | "suggested"
  | "review"
  | "scheduled"
  | "waiting"
  | "other";

export type HomeRowAmount =
  | Readonly<{ kind: "amount"; text: string }>
  | Readonly<{ kind: "masked" }>;

/** A line under the sentence: a colleague's part, or why the action is held. */
export type HomeRowNote = Readonly<{ tone: "info" | "warning"; text: string }>;

/** The reader's words, clock and zone: what a row's text is made from. */
export type RowWords = Readonly<{
  t: Translator;
  locale: Locale;
  zone: string;
  now: number;
}>;

/** The five states, in the order Home lists and filters them. */
export const DEAL_STATES = [
  "act_now",
  "suggested",
  "review",
  "scheduled",
  "waiting",
] as const satisfies readonly HomeDealState[];

const STATE_WORD: Partial<Record<string, MessageKey>> = {
  act_now: "home.state.act_now",
  suggested: "home.state.suggested",
  review: "home.state.review",
  scheduled: "home.state.scheduled",
  waiting: "home.state.waiting",
};

export const stateWord = (state: string, t: Translator): string => {
  const key = STATE_WORD[state];
  return key ? t(key) : "";
};

/** The first word of a name, as a verb addresses its contact ("Call Lan"). */
export const firstName = (name: string | undefined) =>
  name?.split(" ")[0] ?? "";

/** The day or the clock a due time reads as: "11:00", "today", "15 Dec". */
export function whenText(
  at: string,
  hasTime: boolean,
  { t, locale, zone, now }: RowWords,
): string {
  const sameDay =
    calendarDay(new Date(at), zone) === calendarDay(new Date(now), zone);
  if (sameDay) {
    return hasTime ? formatTimeOfDay(at, locale, zone) : t("home.due.today");
  }
  // Date and time stay on one line.
  return formatDueCompact(
    at,
    hasTime,
    locale,
    zone,
    undefined,
    new Date(now),
  ).replace(/ /g, "\u00a0");
}

/** "Mira asked: before 11:00", "Your follow-up: 15 Dec", "Margince checks again: 14 Dec". */
export function dueText(row: HomeDealRow, words: RowWords): string | undefined {
  const { due } = row;
  if (!due) return undefined;
  const when = whenText(due.at, due.has_time, words);
  const { t } = words;
  if (due.owner === "buyer") {
    const who = firstName(row.source.party?.name);
    if (due.window_passed) {
      return who
        ? t("home.due.windowPassed", { name: who, when })
        : t("home.due.windowPassedAnon", { when });
    }
    const before = due.has_time ? t("home.due.before", { when }) : when;
    return who
      ? t("home.due.buyer", { name: who, when: before })
      : t("home.due.buyerAnon", { when: before });
  }
  if (due.owner === "seller") return t("home.due.seller", { when });
  if (due.owner === "margince") return t("home.due.margince", { when });
  return when;
}

export function isUrgent(row: HomeDealRow, now: number): boolean {
  return (
    row.state === "act_now" &&
    !!row.due &&
    Date.parse(row.due.at) <= now + 3_600_000
  );
}

/** Rows fold under one key only when every part agrees, so a fold never hides
 *  a row whose state or timer differs from the rows it stands for. */
export const foldKey = (...parts: readonly (string | boolean)[]): string =>
  parts.join("|");

export function dealFoldKey(row: HomeDealRow, words: RowWords): string {
  const late =
    !!row.due && lateText(row.due.at, row.due.has_time, words) !== undefined;
  return foldKey(row.state, isUrgent(row, words.now), late, row.sentence.text);
}

const NAMED_SOURCE: Record<string, readonly [MessageKey, MessageKey]> = {
  request: ["home.source.request", "home.source.requestAnon"],
  exchange: ["home.source.exchange", "home.source.exchangeAnon"],
};

const SOURCE_KIND: Record<string, MessageKey> = {
  task: "home.source.task",
  meeting: "home.source.meeting",
  follow_up: "home.source.followUp",
  readiness: "home.source.readiness",
  review: "home.source.review",
};

/** Today and yesterday are said as the day word and the time, the rest as a date. */
export function sourceWhen(
  at: string,
  { locale, zone, now }: RowWords,
): string {
  return formatMomentShort(at, locale, zone, new Date(now));
}

// The source line names the mail, call or meeting a request or exchange rests
// on. Each has a form with the buyer's name and one without.
const ACTIVITY_SOURCE: Record<string, readonly [MessageKey, MessageKey]> = {
  email: ["home.source.mailFrom", "home.source.mailFromAnon"],
  message: ["home.source.mailFrom", "home.source.mailFromAnon"],
  call: ["home.source.callWith", "home.source.callWithAnon"],
  meeting: ["home.source.meetingWith", "home.source.meetingWithAnon"],
};

/** The one source line: what it is, who, and when. */
export function sourceText(
  row: HomeDealRow,
  words: RowWords,
): string | undefined {
  const { source } = row;
  const { t } = words;
  if (source.booked_at) {
    return [
      t("home.source.bookedByBuyer"),
      sourceWhen(source.booked_at, words),
    ].join(" · ");
  }
  const named = NAMED_SOURCE[source.kind];
  const kinds = named && ACTIVITY_SOURCE[source.activity_kind ?? ""];
  const pair = kinds ?? named;
  const key = pair ? pair[source.party ? 0 : 1] : SOURCE_KIND[source.kind];
  if (!key) return undefined;
  const what = t(key, { name: source.party?.name ?? "" });
  const when = noted(source, words);
  return [what, when].filter(Boolean).join(" · ");
}

const WHEN_WORD: Partial<Record<string, MessageKey>> = {
  call: "home.source.noted",
  task: "home.source.noted",
  note: "home.source.noted",
};

const KIND_WORD: Record<string, MessageKey> = {
  email: "home.sourceKind.mail",
  message: "home.sourceKind.mail",
  call: "home.sourceKind.call",
  meeting: "home.sourceKind.meeting",
  task: "home.sourceKind.task",
  note: "home.sourceKind.note",
};

export function sourceParts(
  row: HomeDealRow,
  words: RowWords,
):
  | Readonly<{ party: string; href?: string; activity?: string; rest: string }>
  | undefined {
  const { source } = row;
  const kind = KIND_WORD[source.activity_kind ?? ""];
  if (!source.party || source.booked_at || !kind) return undefined;
  const { ref } = source;
  const route = ref ? recordRoute(ref.type, ref.id) : undefined;
  return {
    party: source.party.name,
    href: route ? routeHash(route) : undefined,
    activity: ref?.type === "activity" ? ref.id : undefined,
    rest: [words.t(kind), noted(source, words)].filter(Boolean).join(" · "),
  };
}

// A cited mail is received only when the buyer sent it, as a request or a
// reply; any other may be the seller's own, so it keeps its time alone.
function whenWord(source: HomeDealRow["source"]): MessageKey | undefined {
  const kind = source.activity_kind ?? "";
  if (kind !== "email" && kind !== "message") return WHEN_WORD[kind];
  return source.kind === "request" || source.is_reply
    ? "home.source.received"
    : undefined;
}

function noted(source: HomeDealRow["source"], words: RowWords): string {
  if (!source.at) return "";
  const when = sourceWhen(source.at, words);
  const key = whenWord(source);
  return key ? words.t(key, { when }) : when;
}

/** In words, so lateness never rests on colour. */
export function lateText(
  at: string,
  hasTime: boolean,
  { t, locale, zone, now }: RowWords,
): string | undefined {
  const days = -calendarDaysUntil(at, zone, new Date(now));
  if (days >= 1) {
    return t(pluralKey(locale, "home.due.daysLate", days), {
      count: formatNumber(days, locale),
    });
  }
  return hasTime && Date.parse(at) < now ? t("home.due.late") : undefined;
}

export function amountOf(
  row: HomeDealRow,
  locale: Locale,
): HomeRowAmount | undefined {
  if (row.amount_masked) return { kind: "masked" };
  const { amount_minor, currency } = row.amount ?? {};
  if (amount_minor == null || !currency) return undefined;
  return {
    kind: "amount",
    text: formatMoneyWhole(amount_minor, currency, locale),
  };
}

const CONTACT_KIND: Record<string, MessageKey> = {
  call: "home.colleague.called",
  email: "home.colleague.emailed",
};

export const readersOwn = (row: HomeDealRow): boolean =>
  row.reader_role === "deal_owner" || row.reader_role === "both";

export function ownerText(row: HomeDealRow, t: Translator): string | undefined {
  if (readersOwn(row)) return undefined;
  const owner = row.colleague?.answering;
  if (!owner) return t("home.colleague.unowned");
  return owner.name
    ? t("home.colleague.owner", { name: owner.name })
    : t("home.colleague.ownerUnnamed");
}

export function colleagueNotes(
  row: HomeDealRow,
  words: RowWords,
): HomeRowNote[] {
  const owner = ownerText(row, words.t);
  const notes = exchangeNotes(row, words);
  if (owner) notes.unshift({ tone: "info", text: owner });
  return notes;
}

/** What a colleague has done on the deal, said without their content. */
export function exchangeNotes(
  row: HomeDealRow,
  { t, locale, now }: RowWords,
): HomeRowNote[] {
  const notes: HomeRowNote[] = [];
  const last = row.colleague?.last_contact;
  if (last) {
    notes.push({
      tone: "info",
      text: t(CONTACT_KIND[last.kind] ?? "home.colleague.contacted", {
        name: last.by.name,
        when: formatRelativeTime(last.at, locale, new Date(now)),
      }),
    });
  }
  const holder = row.colleague?.holder;
  if (holder) {
    notes.push({
      tone: "info",
      text: t("home.colleague.holder", {
        name: holder.by.name,
        when: formatRelativeTime(holder.at, locale, new Date(now)),
      }),
    });
  }
  if (row.mail_coverage_partial) {
    notes.push({ tone: "info", text: t("home.note.mailPartial") });
  }
  return notes;
}

/** The softer signal the buyer gave, as a line under the sentence. */
export function softNotes(row: HomeDealRow, t: Translator): HomeRowNote[] {
  const soft = row.soft_signal;
  return soft ? [{ tone: "info", text: t(`home.soft.${soft.kind}`) }] : [];
}

// `consent_unread` in the contact's `missing` list: the permission could not be
// checked. It is not the same as `consent_recorded: false`, which keeps the
// button. The code reads the list as plain strings, so a value the contract
// adds later does not need a new type here.
export function consentUnread(row: HomeDealRow): boolean {
  const missing: readonly string[] = row.contact?.missing ?? [];
  return missing.includes("consent_unread");
}

/**
 * Why the action is held, in the words that sit beside the button. A colleague
 * who is answering holds it; so does a contact with no permitted channel. A
 * channel with no consent on record keeps its button and says so.
 */
export function heldText(
  row: HomeDealRow,
  { t }: RowWords,
): string | undefined {
  const answering = row.colleague?.answering;
  if (answering?.name)
    return t("home.colleague.answering", { name: answering.name });
  if (consentUnread(row)) return t("home.held.consentUnread");
  if (!row.action) {
    const contact = row.contact;
    if (!contact || (!contact.call.permitted && !contact.email.permitted)) {
      return contact
        ? t("home.held.noChannel", { name: firstName(contact.name) })
        : t("home.held.noChannelAnon");
    }
    return undefined;
  }
  const channel =
    row.action.kind === "call"
      ? row.contact?.call
      : row.action.kind === "email"
        ? row.contact?.email
        : undefined;
  if (channel && !channel.consent_recorded) return t("home.held.noConsent");
  return undefined;
}

const ACTION_WORD: Record<string, MessageKey> = {
  call: "home.action.call",
  email: "home.action.email",
  open_task: "home.action.openTask",
  create_task: "home.action.createTask",
  open_meeting_brief: "home.action.openBrief",
  bring_in_manager: "home.action.bringInManager",
};

/** The button's words, from the action's kind and the contact it is for. */
export function actionText(
  row: HomeDealRow,
  t: Translator,
): string | undefined {
  const { action } = row;
  if (!action) return undefined;
  if (
    consentUnread(row) &&
    (action.kind === "call" || action.kind === "email")
  ) {
    return undefined;
  }
  const key = ACTION_WORD[action.kind];
  if (!key) return action.label.verb;
  const name = firstName(action.label.object ?? row.contact?.name);
  if (row.due?.window_passed && action.kind === "email") {
    return name
      ? t("home.action.newTime", { name })
      : t("home.action.newTimeNobody");
  }
  if (!name && (action.kind === "call" || action.kind === "email")) {
    return t(
      action.kind === "call"
        ? "home.action.callNobody"
        : "home.action.emailNobody",
    );
  }
  return t(key, { name });
}

export function dealHref(row: Pick<HomeDealRow, "id">): string {
  const route = recordRoute("deal", row.id);
  return route ? routeHash(route) : "";
}

export function markOf(state: HomeDealRow["state"]): HomeMark {
  return state;
}
