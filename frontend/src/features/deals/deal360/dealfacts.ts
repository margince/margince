// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Three facts about a deal's next step, kept apart, and the three questions
// the overview answers from them. Nothing here rates the deal. Each line says
// what the records hold and where it came from.

import type { components } from "../../../api/schema";
import type { ReadingTone } from "../../../design-system/readingtone";
import type { StandingDim } from "../../../design-system/standingdims";
import { activityDay, activityDayNearYear } from "../../../format/activitywhen";
import { taskDueOnDay, taskDueZone } from "../../../format/calendarday";
import {
  formatDateTime,
  formatDayMonth,
  formatDayMonthNearYear,
} from "../../../format/format";
import { type Locale, type Translator, translatePlural } from "../../../i18n";
import { routeHash } from "../../../lib/router";
import { committeeContacts } from "./dealcommittee";
import type { DealStandingInputs } from "./dealstanding";

type Evidence = components["schemas"]["DealAdviceEvidence"];
type AdviceTask = components["schemas"]["DealAdviceTask"];
type AdviceMeeting = components["schemas"]["DealAdviceMeeting"];

type Words = Readonly<{
  t: Translator;
  locale: Locale;
  zone: string;
  // The calendar a date-only task counts its day on. It is the reader's zone
  // when absent.
  companyZone?: string;
}>;

export type DealStatement = Readonly<{
  key: "meeting" | "agreed" | "review";
  text: string;
  sub?: string;
  tone: ReadingTone;
}>;

function dayOf(iso: string, { locale, zone }: Words, asOf: string): string {
  return formatDayMonthNearYear(iso, locale, zone, new Date(asOf));
}

function momentOf(meeting: AdviceMeeting, words: Words, asOf: string): string {
  return meeting.at_precision === "day"
    ? activityDayNearYear(
        meeting.at,
        meeting.at_precision,
        words.locale,
        words.zone,
        new Date(asOf),
      )
    : formatDateTime(meeting.at, words.locale, words.zone);
}

// The instant a task is due. A date-only task is due at the end of its chosen
// day on the company's calendar, the same reading the task rows use.
function dueInstant(task: AdviceTask, words: Words): string | undefined {
  if (!task.due_at) {
    return undefined;
  }
  const zone = taskDueZone(
    task.due_has_time,
    words.zone,
    words.companyZone ?? words.zone,
  );
  return taskDueOnDay(task.due_at, task.due_has_time, task.due_intent, zone);
}

function taskDue(task: AdviceTask, words: Words, asOf: string) {
  const due = dueInstant(task, words);
  if (!due) {
    return undefined;
  }
  return task.due_has_time === false
    ? formatDayMonthNearYear(
        due,
        words.locale,
        words.companyZone ?? words.zone,
        new Date(asOf),
      )
    : dayOf(due, words, asOf);
}

function overdue(task: AdviceTask, words: Words, asOf: string): boolean {
  const due = dueInstant(task, words);
  return due ? Date.parse(due) < Date.parse(asOf) : false;
}

/**
 * The three statements: a meeting that is booked, a step the buyer agreed, and
 * the review Margince set. Each stands alone, so a missing meeting says nothing
 * about the review and a review is never counted as an agreed step.
 */
export function dealStatements(
  evidence: Evidence | undefined,
  { asOf }: Pick<DealStandingInputs, "asOf">,
  words: Words,
): DealStatement[] {
  if (!evidence) {
    return [];
  }
  const out = [meetingStatement(evidence, words, asOf)];
  const agreed = agreedStatement(evidence, words, asOf);
  if (agreed) {
    out.push(agreed);
  }
  const review = reviewStatement(evidence, words, asOf);
  if (review) {
    out.push(review);
  }
  return out;
}

function meetingStatement(
  evidence: Evidence,
  words: Words,
  asOf: string,
): DealStatement {
  const { t } = words;
  const held = evidence.last_held_meeting;
  const next = evidence.next_meeting;
  return {
    key: "meeting",
    text: next
      ? t("deal.facts.meeting", { when: momentOf(next, words, asOf) })
      : t("deal.facts.noMeeting"),
    sub: held?.filed_at
      ? t("deal.facts.held", {
          held: momentOf(held, words, asOf),
          filed: formatDateTime(held.filed_at, words.locale, words.zone),
        })
      : undefined,
    tone: "neutral",
  };
}

// A booked meeting is agreed with the buyer, and the meeting line says so.
function agreedStatement(
  evidence: Evidence,
  words: Words,
  asOf: string,
): DealStatement | undefined {
  const steps = evidence.next_steps ?? [];
  const agreed = steps.find((step) => step.origin === "buyer_agreed");
  const own = steps.find((step) => step.origin === "own");
  if (!agreed && evidence.next_meeting) {
    return undefined;
  }
  return {
    key: "agreed",
    text: agreed
      ? taskLine(
          agreed,
          "deal.facts.agreed",
          "deal.facts.agreedUndated",
          words,
          asOf,
        )
      : words.t("deal.facts.noAgreed"),
    sub: own
      ? taskLine(
          own,
          "deal.facts.ownReminder",
          "deal.facts.ownReminderUndated",
          words,
          asOf,
        )
      : undefined,
    tone: "neutral",
  };
}

function reviewStatement(
  evidence: Evidence,
  words: Words,
  asOf: string,
): DealStatement | undefined {
  const review = evidence.review;
  if (!review) {
    return undefined;
  }
  const due = taskDue(review, words, asOf);
  const late = overdue(review, words, asOf);
  return {
    key: "review",
    text: due
      ? words.t(late ? "deal.facts.reviewOverdue" : "deal.facts.review", {
          date: due,
        })
      : words.t("deal.facts.reviewUndated"),
    sub: words.t("deal.facts.reviewBy"),
    tone: late ? "warning" : "neutral",
  };
}

function taskLine(
  task: AdviceTask,
  dated: "deal.facts.agreed" | "deal.facts.ownReminder",
  undated: "deal.facts.agreedUndated" | "deal.facts.ownReminderUndated",
  words: Words,
  asOf: string,
): string {
  const subject = task.subject?.trim() || "";
  const due = taskDue(task, words, asOf);
  // A step another seat holds is named for that seat, never as the reader's own.
  if (dated === "deal.facts.ownReminder" && task.assigned_to_you === false) {
    const name = task.assignee_name ?? words.t("deal.facts.colleague");
    return due
      ? words.t("deal.facts.otherReminder", { name, subject, date: due })
      : words.t("deal.facts.otherReminderUndated", { name, subject });
  }
  return due
    ? words.t(dated, { subject, date: due })
    : words.t(undated, { subject });
}

/**
 * Who has engaged. The count comes from the seats, the line under it from the
 * newest exchange that counts as contact, and says which side wrote it.
 */
export function engagedQuestion(
  inputs: DealStandingInputs,
  words: Words,
): StandingDim {
  const { t, locale, zone } = words;
  const base = { key: "engaged", label: t("deal.question.engaged") };
  const { coverage, withheld } = inputs.coverage;
  const exchange = inputs.card?.evidence?.last_exchange;
  const when = exchange
    ? activityDay(
        exchange.at,
        exchange.at_precision,
        locale,
        zone,
        formatDayMonth,
      )
    : undefined;
  const sub = !exchange
    ? t("deal.question.engaged.noExchange")
    : t(
        exchange.written_by === "theirs"
          ? "deal.question.engaged.theyWrote"
          : exchange.written_by === "ours"
            ? "deal.question.engaged.weWrote"
            : "deal.question.engaged.last",
        { date: when ?? "" },
      );
  if (!coverage?.stakeholders || withheld) {
    return { ...base, value: t("record.notShown"), sub, tone: "neutral" };
  }
  const engaged = committeeContacts(coverage.stakeholders).filter(
    (contact) => contact.engaged,
  );
  return {
    ...base,
    value:
      engaged.length === 0
        ? t("deal.question.engaged.none")
        : translatePlural(
            locale,
            "deal.question.engaged.count",
            engaged.length,
            {
              count: String(engaged.length),
            },
          ),
    sub,
    tone: "neutral",
    peek:
      engaged.length > 0
        ? {
            head: t("deal.question.engaged"),
            items: engaged.map((contact) => ({
              key: contact.contact_id,
              title: contact.contact_name ?? t("coverage.seatWithheld"),
              href: contact.contact_name
                ? routeHash({ screen: "contacts", id: contact.contact_id })
                : undefined,
            })),
          }
        : undefined,
  };
}

/** Whether a contact on the deal holds the champion role, from the seats. */
export function championQuestion(
  inputs: DealStandingInputs,
  words: Words,
): StandingDim {
  const { t } = words;
  const base = { key: "champion", label: t("deal.question.champion") };
  const { coverage, withheld } = inputs.coverage;
  if (!coverage?.stakeholders || withheld) {
    return { ...base, value: t("record.notShown"), tone: "neutral" };
  }
  const champions = committeeContacts(coverage.stakeholders).filter((contact) =>
    contact.roles.includes("champion"),
  );
  if (champions.length === 0) {
    return {
      ...base,
      value: t("deal.question.champion.none"),
      sub: t("deal.question.champion.source"),
      tone: "neutral",
    };
  }
  return {
    ...base,
    value: champions
      .map((contact) => contact.contact_name ?? t("coverage.seatWithheld"))
      .join(", "),
    sub: t("deal.question.champion.source"),
    tone: "success",
  };
}

type Dated = Readonly<{
  what: string;
  due: string;
  day: string;
  late: boolean;
}>;

// The dated obligations the records hold: the review, the open steps and the
// booked meeting, with the day each falls on.
function datedObligations(
  evidence: Evidence | undefined,
  words: Words,
  asOf: string,
): Dated[] {
  if (!evidence) {
    return [];
  }
  const tasks = [
    ...(evidence.review ? [evidence.review] : []),
    ...(evidence.next_steps ?? []),
  ].flatMap((task) =>
    task.due_at
      ? [
          {
            what: task.subject?.trim() || words.t("task.untitled"),
            due: dueInstant(task, words) ?? task.due_at,
            day: taskDue(task, words, asOf) ?? "",
            late: overdue(task, words, asOf),
          },
        ]
      : [],
  );
  const meeting = evidence.next_meeting;
  const all = meeting
    ? [
        ...tasks,
        {
          what: words.t("deal.facts.meeting", {
            when: momentOf(meeting, words, asOf),
          }),
          due: meeting.at,
          day: dayOf(meeting.at, words, asOf),
          late: false,
        },
      ]
    : tasks;
  return all.sort((a, b) => Date.parse(a.due) - Date.parse(b.due));
}

/**
 * Whether a dated obligation is at risk: one past its date, or a request the
 * buyer made that is still owed. It is named with its day. With none at risk,
 * the next dated one is named, so the line states a fact.
 */
export function obligationQuestion(
  inputs: DealStandingInputs,
  words: Words,
  atRisk: readonly string[] = [],
): StandingDim {
  const { t, locale } = words;
  const base = { key: "obligation", label: t("deal.question.obligation") };
  const dated = datedObligations(inputs.card?.evidence, words, inputs.asOf);
  const late = dated.filter((each) => each.late);
  const [first] = late.length > 0 ? late : dated;
  const count = late.length + atRisk.length;
  if (count > 0) {
    const named = atRisk[0] ?? (first ? `${first.what}, ${first.day}` : "");
    return {
      ...base,
      value: translatePlural(locale, "deal.question.obligation.atRisk", count, {
        count: String(count),
      }),
      sub: named,
      tone: "warning",
    };
  }
  return {
    ...base,
    value: t("deal.question.obligation.none"),
    sub: first
      ? t("deal.question.obligation.next", {
          what: `${first.what}, ${first.day}`,
        })
      : t("deal.question.obligation.nothingDated"),
    tone: "neutral",
  };
}
