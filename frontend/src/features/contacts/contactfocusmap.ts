// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The contact's Focus card, worked out from the contact's 360. Each function
// maps served fields to the card's words in one place. So a field the server
// adds for the status or a signal changes one branch here and nothing in the
// card. Every date is the server's `last_inbound_at` or `last_contact_at`, so
// the contact and company cards count one clock.

import type { components } from "../../api/schema";
import type { FocusSignal, FocusStatus } from "../../design-system/focuscard";
import type { ReadingTone } from "../../design-system/readingtone";
import { ACTIVITY_KIND_LABEL } from "../../design-system/timelineentry";
import { activityDay } from "../../format/activitywhen";
import { formatMoneyCompact, formatNumber } from "../../format/format";
import { formatDayMonth } from "../../format/format.dates";
import { listFormat } from "../../format/formatters";
import { daysPast } from "../../format/lateness";
import { formatMoneyOrWord } from "../../format/moneyword";
import { translatePlural } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { meetingSentence } from "../../lib/readingprose";
import { dealRoleLabel } from "../../lib/recordlabels";
import { readerOpens } from "../../lib/standingmarks";
import { omitted } from "./contact360";
import { owedPromises } from "./contactpromises";
import type { ContactVerdict } from "./contactstanding";
import {
  daysAgo,
  daysSince,
  lastInbound,
  lastInboundRow,
  type StandingWords,
} from "./contactstandingfigures";

type Contact360 = components["schemas"]["Contact360"];
type ContactMomentRule = components["schemas"]["ContactMomentRule"];
type Activity = components["schemas"]["Activity"];

/** The keys of the contact's signals, which the status line may light. */
export type ContactSignalKey = "lastFrom" | "owe" | "deal" | "meeting";

// The signal each moment rests on. A rule about their silence or their reply
// lights when they last wrote; a promise lights what we owe.
const MOMENT_SIGNAL: Partial<Record<ContactMomentRule, ContactSignalKey>> = {
  re_engaged: "lastFrom",
  awaiting_reply: "lastFrom",
  gone_quiet: "lastFrom",
  overdue_promise: "owe",
  open_promise: "owe",
  meeting_prep: "meeting",
  missing_next_step: "deal",
};

export type ContactFocusStatus = Readonly<{
  status: FocusStatus;
  driving?: ContactSignalKey;
}>;

/**
 * The status line: the verdict's word with its sentence as the driver. Good
 * news never reads green over a weak or empty relationship: they wrote back,
 * and the move is still ours.
 */
export function contactFocusStatus(
  view: Contact360,
  verdict: ContactVerdict | null,
  notShown: string,
): ContactFocusStatus {
  if (!verdict) {
    return { status: { word: notShown, tone: "neutral" } };
  }
  const band = view.strength?.bucket;
  const tone: ReadingTone =
    verdict.tone === "success" && (band === "weak" || band === "none")
      ? "warning"
      : verdict.tone;
  const rule = view.moment?.rule;
  return {
    status: { word: verdict.word, tone, driver: verdict.sentence },
    driving: rule ? MOMENT_SIGNAL[rule] : undefined,
  };
}

/**
 * The four signals: when they last wrote, what we owe them, the open deal and
 * the next meeting. `unanswered` is how many of their items the server still
 * reads as unanswered on any channel, which the email-only flag undercounts.
 */
export function contactFocusSignals(
  view: Contact360,
  words: StandingWords,
  unanswered: number,
): FocusSignal[] {
  return [
    lastFromSignal(view, words),
    oweSignal(view, words, unanswered),
    dealSignal(view, words),
    meetingSignal(view, words),
  ];
}

function lastFromSignal(view: Contact360, words: StandingWords): FocusSignal {
  const { t, locale, zone } = words;
  const base = { key: "lastFrom", label: t("contact.focus.lastFrom") };
  if (omitted(view, "last_touch")) {
    return {
      ...base,
      value: t("record.notShown"),
      absent: true,
      sentence: t("focus.prose.lastFrom.notShown"),
    };
  }
  const inbound = lastInbound(view);
  if (!inbound) {
    // The date counts the messages this reader can open (last_touch_basis),
    // so an absence is about those messages, not proof nobody wrote.
    return {
      ...base,
      value: t("contact.standing.noneAccessible"),
      detail: t("contact.focus.inOpenable"),
      absent: true,
      sentence: t("focus.prose.lastFrom.none"),
    };
  }
  const row = lastInboundRow(view);
  const date = activityDay(
    inbound.at,
    inbound.precision,
    locale,
    zone,
    formatDayMonth,
  );
  const days = daysSince(inbound, view, words);
  return {
    ...base,
    value: date,
    detail: [
      row ? t(labelFor(ACTIVITY_KIND_LABEL, row.kind)) : undefined,
      daysAgo(inbound, view, words),
    ]
      .filter(Boolean)
      .join(" · "),
    sentence:
      days < 1
        ? t("focus.prose.lastFrom.today")
        : translatePlural(locale, "focus.prose.lastFrom.daysAgo", days, {
            count: formatNumber(days, locale),
            date,
          }),
  };
}

// Replies owed and promises open, counted apart: a reply is owed on their
// message, a promise on our word.
function oweSignal(
  view: Contact360,
  words: StandingWords,
  unanswered: number,
): FocusSignal {
  const { t, locale } = words;
  const base = { key: "owe", label: t("contact.focus.owe") };
  const promises = owedPromises(view, t, words);
  if (omitted(view, "activities") || !promises) {
    return {
      ...base,
      value: t("record.notShown"),
      absent: true,
      sentence: t("focus.prose.owe.notShown"),
    };
  }
  const waiting = needsReply(view.activities?.data ?? []);
  // A re-engagement is their reply waiting on ours, on whatever channel.
  const reEngaged = view.moment?.rule === "re_engaged" ? 1 : 0;
  const replies = Math.max(waiting.length, unanswered, reEngaged);
  if (replies === 0 && promises.length === 0) {
    return {
      ...base,
      value: t("contact.focus.oweNone"),
      absent: true,
      sentence: t("focus.prose.owe.none"),
    };
  }
  const asOf = Date.parse(view.as_of);
  const overdue = promises.filter(
    (owed) => owed.due != null && daysPast(Date.parse(owed.due), asOf).late,
  ).length;
  const count = (
    key: "contact.focus.replies" | "contact.focus.promises",
    n: number,
  ) =>
    n > 0
      ? translatePlural(locale, key, n, { count: formatNumber(n, locale) })
      : undefined;
  return {
    ...base,
    value: [
      count("contact.focus.replies", replies),
      count("contact.focus.promises", promises.length),
    ]
      .filter(Boolean)
      .join(" · "),
    detail:
      overdue > 0
        ? translatePlural(locale, "standing.overdue", overdue, {
            count: formatNumber(overdue, locale),
          })
        : (waiting[0]?.subject ?? promises[0]?.title),
    tone: overdue > 0 ? "danger" : "warning",
    sentence: owedSentence(replies, promises.length, overdue, words),
  };
}

// "You owe one commitment, and it is overdue."
function owedSentence(
  replies: number,
  promises: number,
  overdue: number,
  { t, locale }: StandingWords,
): string {
  const owed = (
    key: "focus.prose.replies" | "focus.prose.promises",
    n: number,
  ) =>
    n > 0
      ? [translatePlural(locale, key, n, { count: formatNumber(n, locale) })]
      : [];
  const what = listFormat(locale, { type: "conjunction" }).format([
    ...owed("focus.prose.replies", replies),
    ...owed("focus.prose.promises", promises),
  ]);
  if (overdue === 0) return t("focus.prose.owe.open", { what });
  if (replies + promises === 1) return t("focus.prose.owe.late", { what });
  return translatePlural(locale, "focus.prose.owe.someLate", overdue, {
    what,
    count: formatNumber(overdue, locale),
  });
}

function needsReply(rows: readonly Activity[]): Activity[] {
  return rows.filter(
    (row) => readerOpens(row) && row.email_summary?.move === "needs_reply",
  );
}

function dealSignal(view: Contact360, words: StandingWords): FocusSignal {
  const { t, locale } = words;
  const base = { key: "deal", label: t("contact.commercial.openDeal") };
  const commercial = view.commercial;
  // The first deal the Related deals card lists, so the two name one deal.
  const related = commercial?.related_deals[0];
  const deal = related?.deal;
  if (!commercial || !deal) {
    return {
      ...base,
      value: commercial ? t("contact.standing.none") : t("record.notShown"),
      absent: true,
      sentence: commercial
        ? t("focus.prose.deal.none")
        : t("focus.prose.deal.notShown"),
    };
  }
  const amount = formatMoneyOrWord(
    deal.amount_minor,
    deal.currency,
    locale,
    t("co.strip.unpriced"),
    formatMoneyCompact,
  );
  const priced = deal.amount_minor != null && !!deal.currency;
  return {
    ...base,
    value: amount,
    detail: [deal.title, dealRoleLabel(related?.role ?? "", t)]
      .filter(Boolean)
      .join(" · "),
    sentence: priced
      ? t("focus.prose.deal.worth", { title: deal.title, amount })
      : t("focus.prose.deal.unpriced", { title: deal.title }),
  };
}

function meetingSignal(view: Contact360, words: StandingWords): FocusSignal {
  const { t, locale, zone } = words;
  const base = { key: "meeting", label: t("co.strip.nextMeeting") };
  if (omitted(view, "next_meeting")) {
    return {
      ...base,
      value: t("record.notShown"),
      absent: true,
      sentence: t("focus.prose.meeting.notShown"),
    };
  }
  const meeting = view.next_meeting;
  if (!meeting) {
    return {
      ...base,
      value: t("co.strip.next.none"),
      absent: true,
      sentence: t("focus.prose.meeting.none"),
    };
  }
  const date = activityDay(
    meeting.starts_at,
    meeting.occurred_precision,
    locale,
    zone,
    formatDayMonth,
  );
  return {
    ...base,
    value: date,
    detail: meeting.subject ?? undefined,
    tone: "success",
    sentence: meetingSentence(t, date, meeting.subject),
  };
}
