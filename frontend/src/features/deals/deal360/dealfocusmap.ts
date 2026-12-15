// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The deal's Focus card, worked out from what the deal page already reads.
// Each function maps served fields to the card's words in one place. So a
// field the server adds for the status or its driver changes one branch here.

import type { ReactNode } from "react";
import type { components } from "../../../api/schema";
import type {
  FocusSignal,
  FocusStatus,
} from "../../../design-system/focuscard";
import { activityDay } from "../../../format/activitywhen";
import {
  calendarDaysBetween,
  formatDayMonth,
  formatMoneyCompact,
  formatNumber,
  formatPercent,
} from "../../../format/format";
import { formatDayMonthNearYear } from "../../../format/format.dates";
import {
  type Locale,
  type PluralBase,
  type Translator,
  translatePlural,
} from "../../../i18n";
import { dealAmountWithheld } from "../../../lib/dealamount";
import { valueFor } from "../../../lib/labelfor";
import { meetingSentence } from "../../../lib/readingprose";
import { nextBookedMeeting } from "../../../lib/standingmarks";
import type { StandingVerdict } from "../../../lib/standingverdict";
import { RISK_LABELS } from "../dealsignals";
import { committeeContacts } from "./dealcommittee";
import { closeProseOf, stageSentence, valueSentence } from "./dealfocusprose";
import { closeWords } from "./dealheaderfacts";
import type { DealStandingHead } from "./dealhowitstands";
import {
  type Committee,
  closeTone,
  committeeOf,
  committeeTone,
  type DealStandingInputs,
  type StageTime,
} from "./dealstanding";

export type DealFocusWords = Readonly<{
  t: Translator;
  locale: Locale;
  zone: string;
}>;

// A sentence ends where a stop is followed by a space and a capital letter.
const SENTENCE_END = /[.!?]\s+(?=\p{Lu})/gu;

/**
 * The card's move as a step. Its last sentence names what to do and is the
 * title. The sentences before it say why and sit under it. A reason of one
 * sentence is the title alone.
 */
export function moveWords(reason: string): { title: string; why?: string } {
  let cut = -1;
  for (const match of reason.matchAll(SENTENCE_END)) {
    cut = match.index + match[0].length;
  }
  if (cut <= 0) {
    return { title: reason };
  }
  return { title: reason.slice(cut), why: reason.slice(0, cut).trim() };
}

/** The keys of the deal's signals, which the status line may name as its driver. */
export type DealSignalKey =
  | "value"
  | "stage"
  | "meeting"
  | "committee"
  | "closed"
  | "cycle"
  | "project";

export type DealFocusStatus = Readonly<{
  status: FocusStatus;
  // The signal the word rests on, drawn in its tone.
  driving?: DealSignalKey;
  // True when the line was read off the record now rather than off the card.
  fromRecords: boolean;
}>;

type VerdictDriver = components["schemas"]["DealVerdictDriver"];

/**
 * The status line of an open deal. `open` is the verdict `openDealVerdict`
 * reached. Where it is the card's own call, the server's driver is the fact
 * beside the word and names the signal it rests on. A model's sentence keeps
 * its place, since the receipts under the line cite it.
 */
export function openDealStatus(
  head: DealStandingHead,
  open: StandingVerdict,
  { deal, asOf, card }: Pick<DealStandingInputs, "deal" | "asOf" | "card">,
  { t, locale, zone }: DealFocusWords,
): DealFocusStatus {
  const fromRecords =
    open.word !== head.verdict.word || open.sentence !== head.verdict.sentence;
  const served = fromRecords ? undefined : card?.verdict?.driver;
  // The meeting move's own sentence counts the days since the last exchange,
  // so the status line beside it says only that nothing is agreed.
  const moveCounts =
    served?.kind === "no_next_step" &&
    card?.next?.recommendation?.rule === "meeting_request";
  const servedWords =
    served && head.sources.by !== "model"
      ? driverWords(moveCounts ? { ...served, days: undefined } : served, {
          t,
          locale,
        })
      : undefined;
  const driver: ReactNode =
    servedWords ??
    open.sentence ??
    (deal.last_activity_at
      ? t("deal.standing.momentum.activeSub", {
          date: activityDay(
            deal.last_activity_at,
            deal.last_activity_precision ?? "instant",
            locale,
            zone,
            formatDayMonth,
          ),
        })
      : undefined);
  return {
    status: {
      word: open.word,
      tone: open.tone,
      driver,
      updated: fromRecords
        ? undefined
        : staleSince(head.readAt, asOf, { t, locale, zone }),
    },
    driving: fromRecords
      ? recordedSignal(deal, { t, locale, zone })
      : served && driverSignal(served.kind),
    fromRecords,
  };
}

/**
 * The server's driver in words. A kind this build does not know yet has
 * none, so the line falls back on the call's own sentence.
 */
export function driverWords(
  driver: Omit<VerdictDriver, "kind"> & Readonly<{ kind: string }>,
  { t, locale }: Pick<DealFocusWords, "t" | "locale">,
): string | undefined {
  const { kind, days, count } = driver;
  const counted = (key: PluralBase, n: number) =>
    translatePlural(locale, key, n, { count: formatNumber(n, locale) });
  // The coverage kinds are the coverage reading's own findings, so they keep
  // its words.
  const coverage = valueFor(RISK_LABELS, kind, undefined);
  if (coverage) {
    return t(coverage);
  }
  switch (kind) {
    case "reply_owed":
      return days
        ? counted("deal.focus.driver.replyOwedDays", days)
        : t("deal.focus.driver.replyOwed");
    case "overdue_task":
      return count
        ? counted("deal.focus.driver.overdueTasks", count)
        : t("deal.focus.driver.overdueTask");
    case "no_activity":
      return t("deal.focus.driver.noActivity");
    case "stalled":
      return days
        ? counted("deal.focus.driver.stalledDays", days)
        : t("deal.focus.driver.stalled");
    case "close_passed":
      return days
        ? counted("deal.focus.driver.closePassedDays", days)
        : t("deal.focus.driver.closePassed");
    case "no_next_step":
      return days
        ? counted("deal.focus.driver.noNextStepDays", days)
        : t("deal.focus.driver.noNextStep");
    case "health":
      return t("deal.focus.driver.health");
    case "meeting_booked":
      return days
        ? counted("deal.focus.driver.meetingInDays", days)
        : t("deal.focus.driver.meetingToday");
    case "next_step_open":
      return t("deal.focus.driver.nextStepOpen");
    default:
      return undefined;
  }
}

// Where the driver shows among the signals. A booking or its absence lights
// the meeting tile, and a passed close the value tile. A silence lights the
// stage tile, and who sits on the deal the committee tile. A reply owed or an
// overdue task has no tile; the step says it.
export function driverSignal(kind: string): DealSignalKey | undefined {
  switch (kind) {
    case "meeting_booked":
    case "no_next_step":
    case "going_cold":
      return "meeting";
    case "close_passed":
      return "value";
    case "stalled":
    case "no_activity":
      return "stage";
    default:
      return Object.hasOwn(RISK_LABELS, kind) ? "committee" : undefined;
  }
}

// A reading a day old or more says when it was made; a fresh one does not.
const STALE_AFTER_MS = 24 * 60 * 60 * 1000;

function staleSince(
  readAt: string | undefined,
  asOf: string,
  {
    t,
    locale,
    zone,
  }: Readonly<{ t: Translator; locale: Locale; zone: string }>,
): string | undefined {
  if (!readAt || Date.parse(asOf) - Date.parse(readAt) < STALE_AFTER_MS) {
    return undefined;
  }
  return t("focus.updated", {
    date: formatDayMonthNearYear(readAt, locale, zone, new Date(asOf)),
  });
}

// The signal a recorded fact rests on: a silence on the stage tile's age, a
// passed close date on the value tile.
function recordedSignal(
  deal: DealStandingInputs["deal"],
  { t, locale, zone }: DealFocusWords,
): DealSignalKey | undefined {
  if (deal.stalled || !deal.last_activity_at) {
    return "stage";
  }
  const daysLeft = closeWords(deal, locale, zone, t).daysLeft;
  return closeTone(deal, daysLeft) === "danger" ? "value" : undefined;
}

/** The signals of an open deal: value with its close, stage with its age, the
 *  next meeting, and who is engaged. A tile with nothing to say is left out. */
export function openDealSignals(
  { deal, stages, activities, asOf, coverage }: DealStandingInputs,
  stageTime: StageTime | undefined,
  { t, locale, zone }: DealFocusWords,
): FocusSignal[] {
  const value = valueSignal(deal, { t, locale, zone });
  const stage = stages.find((each) => each.id === deal.stage_id);
  return [
    ...(value ? [value] : []),
    ...(stage
      ? [
          {
            key: "stage",
            label: t("deals.stage"),
            value: stage.name,
            detail: stageTime
              ? translatePlural(locale, "deal.focus.inStage", stageTime.days, {
                  count: formatNumber(stageTime.days, locale),
                })
              : undefined,
            sentence: stageSentence(stage.name, stageTime?.days, {
              t,
              locale,
            }),
          },
        ]
      : []),
    meetingSignal(activities, asOf, { t, locale, zone }),
    ...committeeSignal(
      committeeOf(coverage.coverage, coverage.withheld),
      coverage,
      {
        t,
        locale,
        zone,
      },
    ),
  ];
}

function valueSignal(
  deal: DealStandingInputs["deal"],
  { t, locale, zone }: DealFocusWords,
): FocusSignal | undefined {
  // A closed deal's close day has a tile of its own.
  const close = closeWords(deal, locale, zone, t);
  const closeLine =
    close.date && deal.status === "open"
      ? [...close.parts, close.date].join(" · ")
      : undefined;
  const closeProse = closeProseOf(deal, close);
  if (dealAmountWithheld(deal)) {
    return {
      key: "value",
      label: t("deals.amount"),
      value: t("record.notShown"),
      absent: true,
      detail: closeLine,
      sentence: valueSentence({ withheld: true }, closeProse, t),
    };
  }
  const money =
    deal.amount_minor != null && deal.currency
      ? formatMoneyCompact(deal.amount_minor, deal.currency, locale)
      : undefined;
  const probability =
    deal.status === "open" && deal.win_probability != null
      ? formatPercent(deal.win_probability / 100, locale)
      : undefined;
  if (!money && !probability && !closeLine) {
    return undefined;
  }
  return {
    key: "value",
    label: t("deals.amount"),
    value: [money ?? t("field.unset"), probability].filter(Boolean).join(" · "),
    detail: closeLine,
    tone:
      deal.status === "open" && closeTone(deal, close.daysLeft) === "danger"
        ? "danger"
        : undefined,
    sentence: valueSentence(
      { money, odds: probability, withheld: false },
      closeProse,
      t,
    ),
  };
}

// The booked meeting ahead of the read. None booked is a fact on an open deal,
// so the tile stays and says so.
function meetingSignal(
  activities: DealStandingInputs["activities"],
  asOf: string,
  { t, locale, zone }: DealFocusWords,
): FocusSignal {
  const next = nextBookedMeeting(activities, asOf, zone);
  const label = t("deal.focus.meeting");
  if (!next) {
    return {
      key: "meeting",
      label,
      value: t("deal.focus.noMeeting"),
      absent: true,
      sentence: t("focus.prose.meeting.none"),
    };
  }
  const date = activityDay(
    next.occurred_at,
    next.occurred_precision,
    locale,
    zone,
    formatDayMonth,
  );
  return {
    key: "meeting",
    label,
    value: date,
    detail: next.subject ?? undefined,
    tone: "success",
    sentence: meetingSentence(t, date, next.subject),
  };
}

// Who on the buying side is engaged, by name. A committee the page could not
// read is left out; one withheld from this reader says so.
function committeeSignal(
  committee: Committee,
  { coverage, withheld }: DealStandingInputs["coverage"],
  { t, locale }: DealFocusWords,
): FocusSignal[] {
  const label = t("deal.focus.engaged");
  if (committee.state === "unknown") {
    return withheld
      ? [
          {
            key: "committee",
            label,
            value: t("record.notShown"),
            absent: true,
            sentence: t("focus.prose.committee.notShown"),
          },
        ]
      : [];
  }
  if (committee.named === 0) {
    return [
      {
        key: "committee",
        label,
        value: t("deal.standing.committee.none"),
        absent: true,
        tone: committeeTone(committee),
        sentence: t("focus.prose.committee.none"),
      },
    ];
  }
  const engaged = committeeContacts(coverage?.stakeholders ?? [])
    .filter((contact) => contact.engaged && contact.contact_name)
    .map((contact) => contact.contact_name);
  return [
    {
      key: "committee",
      label,
      value: t("deal.focus.engagedOf", {
        engaged: formatNumber(committee.engaged, locale),
        named: formatNumber(committee.named, locale),
      }),
      detail: engaged.length > 0 ? engaged.slice(0, 2).join(", ") : undefined,
      tone: committeeTone(committee),
      sentence: translatePlural(
        locale,
        "focus.prose.committee.engaged",
        committee.engaged,
        {
          count: formatNumber(committee.engaged, locale),
          named: formatNumber(committee.named, locale),
        },
      ),
    },
  ];
}

/** The signals of a won or lost deal: value, the close day, how long it ran,
 *  and the project it went to. */
export function closedDealSignals(
  { deal, asOf }: Pick<DealStandingInputs, "deal" | "asOf">,
  project: Readonly<{ name?: string; withheld: boolean }>,
  { t, locale, zone }: DealFocusWords,
): FocusSignal[] {
  const value = valueSignal(deal, { t, locale, zone });
  const signals: FocusSignal[] = value ? [value] : [];
  if (deal.closed_at) {
    const date = formatDayMonthNearYear(
      deal.closed_at,
      locale,
      zone,
      new Date(asOf),
    );
    signals.push({
      key: "closed",
      label: t("deal.focus.closed"),
      value: date,
      sentence: t("focus.prose.closed.on", { date }),
    });
    const days = calendarDaysBetween(
      new Date(deal.created_at),
      new Date(deal.closed_at),
      zone,
    );
    if (days >= 0) {
      const count = formatNumber(days, locale);
      signals.push({
        key: "cycle",
        label: t("deal.focus.cycle"),
        value: translatePlural(locale, "standing.days", days, { count }),
        sentence: translatePlural(locale, "focus.prose.cycle", days, { count }),
      });
    }
  }
  if (project.withheld || project.name) {
    signals.push({
      key: "project",
      label: t("deal.project"),
      value: project.name ?? t("record.notShown"),
      absent: !project.name,
      sentence: project.name
        ? t("focus.prose.project.named", { name: project.name })
        : t("focus.prose.project.notShown"),
    });
  }
  return signals;
}
