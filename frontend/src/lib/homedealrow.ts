// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { calendarDay, taskDueZone } from "../format/calendarday";
import { calendarDaysUntil } from "../format/daysuntil";
import {
  formatDueCompact,
  formatMoneyWhole,
  formatTimeOfDay,
} from "../format/format";
import { relativeTimeFormat } from "../format/formatters";
import { shortNameOf } from "../format/nametitle";
import { formatRelativeTime } from "../format/relativetime";
import type { Locale, Translator } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { looksLikeEmail } from "./emailshape";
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
  /** Whose calendar a deadline with no time keeps. */
  companyZone: string;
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

function labelName(label?: string | null) {
  return label && !looksLikeEmail(label) ? label.trim() : undefined;
}

const shortName = (name: string | undefined) =>
  labelName(shortNameOf(labelName(name) ?? "")) ?? "";

function sourceName(row: HomeDealRow) {
  const party = row.source.party;
  return (
    labelName(party?.name) ||
    (party?.id && party.id === row.contact?.id
      ? labelName(row.contact.name)
      : undefined)
  );
}

/** The day or the clock a due time reads as: "11:00", "today", "15 Dec". */
export function whenText(
  at: string,
  hasTime: boolean,
  { t, locale, zone: reader, companyZone, now }: RowWords,
): string {
  const zone = taskDueZone(hasTime, reader, companyZone);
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
    const who = shortName(sourceName(row));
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
  if (due.owner === "seller")
    return t(!readersOwn(row) ? "home.due.task" : "home.due.seller", { when });
  if (due.owner === "margince") return t("home.due.margince", { when });
  return when;
}

export function isUrgent(row: HomeDealRow, now: number): boolean {
  return (
    readersOwn(row) &&
    row.counts_for_today &&
    row.state === "act_now" &&
    !!row.due &&
    Date.parse(row.due.at) <= now + 3_600_000
  );
}

const NAMED_SOURCE: Record<string, readonly [MessageKey, MessageKey]> = {
  request: ["home.source.request", "home.source.requestAnon"],
  review: ["home.source.exchange", "home.source.exchangeAnon"],
  exchange: ["home.source.exchange", "home.source.exchangeAnon"],
};

const SOURCE_KIND: Record<string, MessageKey> = {
  task: "home.source.task",
  meeting: "home.source.meeting",
  follow_up: "home.source.followUp",
  readiness: "home.source.readiness",
};

/** Today and yesterday are said as the day word and the time, the rest as a date. */
function sourceWhen(at: string, { locale, zone, now }: RowWords): string {
  const days = calendarDaysUntil(at, zone, new Date(now));
  if (days === 0 || days === -1) {
    const day = relativeTimeFormat(locale, { numeric: "auto" }).format(
      days,
      "day",
    );
    return `${day} ${formatTimeOfDay(at, locale, zone)}`;
  }
  return formatDueCompact(at, true, locale, zone, undefined, new Date(now));
}

// The source line names the mail, call or meeting a request or exchange rests
// on. Each has a form with the buyer's name and one without.
const ACTIVITY_SOURCE: Record<string, readonly [MessageKey, MessageKey]> = {
  email: ["home.source.mailFrom", "home.source.mailFromAnon"],
  message: ["home.source.mailFrom", "home.source.mailFromAnon"],
  call: ["home.source.callWith", "home.source.callWithAnon"],
  meeting: ["home.source.meetingWith", "home.source.meetingWithAnon"],
};

function taskSource(source: HomeDealRow["source"], words: RowWords): string[] {
  const { t } = words;
  const name = labelName(source.task_assignee);
  const assigned = name ? t("home.source.assigned", { name }) : undefined;
  const created = source.at
    ? t("home.source.created", { when: sourceWhen(source.at, words) })
    : undefined;
  const facts = present([assigned, created]);
  return facts.length > 0 ? facts : [t("home.source.task")];
}

const present = (facts: readonly (string | undefined)[]): string[] =>
  facts.filter((fact): fact is string => !!fact);

/** The facts of the one source line: what it is, who, and when. */
export function sourceFacts(row: HomeDealRow, words: RowWords): string[] {
  const { source } = row;
  const { t } = words;
  if (source.delivery_issue) {
    return present([
      t("home.source.mailFromAnon"),
      source.at ? sourceWhen(source.at, words) : undefined,
    ]);
  }
  if (source.booked_at) {
    return [
      t("home.source.bookedByBuyer"),
      sourceWhen(source.booked_at, words),
    ];
  }
  if (source.activity_kind === "task" || source.kind === "task") {
    return taskSource(source, words);
  }
  const named = NAMED_SOURCE[source.kind];
  const kinds = named && ACTIVITY_SOURCE[source.activity_kind ?? ""];
  const pair = kinds ?? named;
  const name = sourceName(row);
  const key = pair ? pair[name ? 0 : 1] : SOURCE_KIND[source.kind];
  if (!key) return [];
  const what = t(key, { name: name ?? "" });
  return present([what, source.at ? sourceWhen(source.at, words) : undefined]);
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

/** Personal urgency is separate from the deadline of a deal on a shared account. */
export function displayState(row: HomeDealRow): HomeDealState {
  if (row.source.delivery_issue) return "review";
  if (row.pause_ends_at && !row.counts_for_today) return "waiting";
  return row.state === "act_now" && (!readersOwn(row) || !row.counts_for_today)
    ? "review"
    : row.state;
}

export function dealStateWord(row: HomeDealRow, t: Translator): string {
  if (row.source.delivery_issue) return t("home.state.failedDelivery");
  if (row.pause_ends_at) return t("home.state.paused");
  if (row.assessment_pending) return t("home.state.pending");
  if (row.state === "waiting" && !row.due) return t("home.state.quiet");
  if (displayState(row) === "review" && row.source.kind === "task" && row.due)
    return t("home.state.task");
  return stateWord(displayState(row), t);
}

/** What a row says, by whose words they are. */
export type DealWords = Readonly<{
  /** Margince's words. */
  said?: string;
  /** They put a step forward, where they otherwise read how things stand. */
  step?: boolean;
  /** An absence, a limit, a fault or a bare source: nobody is speaking. */
  plain?: string;
  /** The buyer's own words, quoted from `email_excerpt`. */
  quote?: string;
}>;

/** `dealWords` as one line of text. */
export function dealSentence(
  row: HomeDealRow,
  t: Translator,
): string | undefined {
  const { said, plain, quote } = dealWords(row, t);
  return [said, plain, quote].filter(Boolean).join(" · ") || undefined;
}

export function dealWords(row: HomeDealRow, t: Translator): DealWords {
  const { text, made_by } = row.sentence;
  const excerpt = row.source.email_excerpt;
  if (text && excerpt && made_by === "rule") {
    const quote = t("commitment.quote", { quote: excerpt });
    return row.pause_ends_at ? { said: text, quote } : { quote };
  }
  const words = ownWords(row);
  if (words === text && isPlainFact(row)) return { plain: words };
  return { said: words, step: asksForAStep(row, words) };
}

// An absence as the server marks it, or a failed send, which is a fault.
function isPlainFact({ source, sentence }: HomeDealRow): boolean {
  return (
    sentence.states_absence === true ||
    (sentence.made_by === "rule" && !!source.delivery_issue)
  );
}

function asksForAStep(row: HomeDealRow, words: string | undefined): boolean {
  const task = row.source.task_title;
  if (task && words?.startsWith(task)) return true;
  return (
    row.sentence.made_by === "rule" &&
    !row.expected_close_past &&
    (row.state === "suggested" ||
      row.state === "review" ||
      row.due?.window_passed === true)
  );
}

function ownWords(row: HomeDealRow): string | undefined {
  if (!row.sentence.text) return row.source.task_title;
  // The live due time outlasts the relative date written in the brief.
  if (
    row.state === "scheduled" &&
    row.due &&
    row.source.kind === "meeting" &&
    row.sentence.made_by === "rule" &&
    !row.pause_ends_at
  )
    return undefined;
  // The dated source already explains a review. The rule cannot tell whether
  // the reader saw it, and the Review chip already names the action.
  if (
    row.state === "review" &&
    row.source.kind === "review" &&
    row.source.at &&
    row.source.activity_kind &&
    !row.pause_ends_at &&
    row.sentence.made_by === "rule"
  )
    return undefined;
  const task = row.source.task_title;
  if (!task || task === row.sentence.text) return row.sentence.text;
  return row.pause_ends_at || row.sentence.made_by === "model"
    ? `${task} · ${row.sentence.text}`
    : task;
}

/**
 * The row for what it says besides its task, or nothing when it says no more.
 * The rule's own line for a task only counts its due day, which the task gives.
 */
export function besideTheTask(row: HomeDealRow): HomeDealRow | undefined {
  const { task_title: task, email_excerpt: excerpt } = row.source;
  if (!task?.trim()) return row;
  const { made_by, text } = row.sentence;
  const own = made_by === "model" || row.pause_ends_at || excerpt;
  return own && text && text !== task
    ? { ...row, source: { ...row.source, task_title: undefined } }
    : undefined;
}

function colleagueName(row: HomeDealRow, party: { id: string; name: string }) {
  const group = row.colleague;
  return [
    party,
    group?.answering,
    group?.last_contact?.by,
    group?.holder?.by,
  ].find((label) => party.id && label?.id === party.id && labelName(label.name))
    ?.name;
}

export function ownerText(row: HomeDealRow, t: Translator): string | undefined {
  if (readersOwn(row)) return undefined;
  const owner = row.colleague?.answering;
  if (!owner) return t("home.colleague.unowned");
  const name = colleagueName(row, owner);
  return name
    ? t("home.colleague.owner", { name })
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
        name: colleagueName(row, last.by) ?? t("deal.facts.colleague"),
        when: formatRelativeTime(last.at, locale, new Date(now)),
      }),
    });
  }
  const holder = row.colleague?.holder;
  if (holder) {
    notes.push({
      tone: "info",
      text: t("home.colleague.holder", {
        name: colleagueName(row, holder.by) ?? t("magic.by.colleague"),
        when: formatRelativeTime(holder.at, locale, new Date(now)),
      }),
    });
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
 * A missing channel can block a personal action. A
 * channel with no consent on record keeps its button and says so.
 */
export function heldText(
  row: HomeDealRow,
  { t }: RowWords,
): string | undefined {
  if (!readersOwn(row)) return undefined;
  if (row.pause_ends_at || row.private_check) return undefined;
  if (consentUnread(row)) return t("home.held.consentUnread");
  if (!row.action) return undefined;
  const kind = row.action.kind;
  const channel =
    kind === "call" || kind === "email" ? row.contact?.[kind] : undefined;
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
  const name = shortName(action.label.object?.trim() || row.contact?.name);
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
