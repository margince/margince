// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { activityDay, activityDaysAgo } from "../format/activitywhen";
import { formatNumber } from "../format/format";
import { formatDayMonth } from "../format/format.dates";
import type { Locale, PluralTranslator, Translator } from "../i18n";
import type {
  TimelineEvent,
  TimelineGap,
  TimelineMark,
} from "./standingtimeline";
import { instant } from "./standingtimeline.layout";

/** The most stops the line names in words; every other one is a marker. */
export const STOPS_NAMED = 3;
// A title longer than this names its stop by its kind instead of being cut.
const STOP_TITLE_CHARS = 24;
// Fewer days than this since they last wrote is no silence worth marking.
const QUIET_DAYS = 14;
const DAY_MS = 86_400_000;

type StopWords = Readonly<{ t: Translator; locale: Locale; record: string }>;

/** A stop the line may name: the point it names and its wordings, each a
 *  stronger lead and a quieter rest. */
export type Stop = Readonly<{
  key: string;
  at: string;
  // A decided deal's stop stands over its flag rather than on the axis.
  tone: "late" | "gap" | "decided" | "plain";
  wordings: readonly (readonly [string, string])[];
}>;

/**
 * The stops a reader most needs named, most first. That is a deal's outcome,
 * the overdue promise, the silence, the horizon, the next date ahead and the
 * last contact. A line with fewer than two of those names what happened too, newest
 * first. A stop whose title is too long to read at a glance is named by its
 * `noun`; one with neither is left unnamed.
 */
export function stopsOf(
  shown: readonly TimelineEvent[],
  gap: TimelineGap | undefined,
  { t, locale, record }: StopWords,
): Stop[] {
  const dayOf = (event: TimelineEvent) =>
    activityDay(event.at, event.precision, locale, record, formatDayMonth);
  const named = (event: TimelineEvent, kindWord?: string): Stop => {
    const day = dayOf(event);
    const own: [string, string][] =
      event.title.length <= STOP_TITLE_CHARS ? [[event.title, day]] : [];
    const noun = kindWord ?? event.noun;
    return {
      key: event.key,
      at: event.at,
      tone: stopTone(event),
      wordings: noun && noun !== event.title ? [...own, [noun, day]] : own,
    };
  };
  const pending = shown.filter((event) => !event.outcome);
  // The longest-owed, whose day opens the overdue stretch its words stand by.
  const late = pending.find((event) => event.kind === "late");
  const ahead = pending.find((event) => event.kind === "ahead");
  // The silence starts at their last word when that is what it counts from,
  // so the silence's own words already name it.
  const last = pending
    .filter(
      (event) =>
        event.kind === "last" &&
        !(gap && Math.abs(instant(event.at) - instant(gap.from)) < DAY_MS),
    )
    .at(-1);
  const end = pending.find((event) => event.kind === "end");
  const silence: Stop[] = gap
    ? [
        {
          key: "gap",
          at: gap.from,
          tone: "gap",
          wordings: [
            [gap.title, gap.sub ?? ""],
            [gap.title, ""],
          ],
        },
      ]
    : [];
  const telling = [
    ...shown.filter((event) => event.outcome).map((event) => named(event)),
    // Overdue is named by its state, as the step's badge is, whatever the
    // task's title. The title is in its marker's card.
    ...(late
      ? [
          {
            ...named(late),
            wordings: [
              [t("standing.timeline.stop.late"), dayOf(late)],
            ] as const,
          },
        ]
      : []),
    ...silence,
    ...(end ? [named(end)] : []),
    ...(ahead
      ? [
          named(
            ahead,
            ahead.noun ? undefined : t("standing.timeline.stop.next"),
          ),
        ]
      : []),
    ...(last
      ? [named(last, last.noun ? undefined : t("standing.timeline.stop.last"))]
      : []),
  ];
  const happened =
    telling.length < 2
      ? pending
          .filter((event) => event.kind === "done")
          .reverse()
          .map((event) => named(event))
      : [];
  return [...telling, ...happened];
}

function stopTone(event: TimelineEvent): Stop["tone"] {
  if (event.outcome) {
    return "decided";
  }
  return event.kind === "late" ? "late" : "plain";
}

/**
 * The time since they last wrote, as the line's silence, for a caller that
 * names none of its own. Under two weeks it is no silence, and a record they
 * never wrote on has nothing to count from.
 */
export function quietGap(
  marks: readonly TimelineMark[],
  today: number,
  {
    t,
    plural,
    locale,
    record,
  }: Readonly<{
    t: Translator;
    plural: PluralTranslator;
    locale: Locale;
    record: string;
  }>,
): TimelineGap | undefined {
  const newest = marks
    .filter((mark) => mark.side === "theirs")
    .reduce<TimelineMark | undefined>(
      (latest, mark) =>
        latest && instant(latest.at) >= instant(mark.at) ? latest : mark,
      undefined,
    );
  if (!newest) {
    return undefined;
  }
  const days = activityDaysAgo(newest, today, record);
  if (days < QUIET_DAYS) {
    return undefined;
  }
  return {
    from: newest.at,
    title: plural("standing.days", days, { count: formatNumber(days, locale) }),
    sub: t("standing.timeline.quiet"),
  };
}
