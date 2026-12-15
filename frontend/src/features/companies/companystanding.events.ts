import type { components } from "../../api/schema";
import type {
  TimelineEvent,
  TimelineGap,
} from "../../design-system/standingtimeline";
import {
  type ActivityMoment,
  activityDay,
  activityDaysAway,
  activityHasHappened,
  activityPlacedAt,
  activityTimeOfDay,
  type OccurredPrecision,
} from "../../format/activitywhen";
import { formatMoneyCompact, formatNumber } from "../../format/format";
import { formatDayMonth } from "../../format/format.dates";
import type { Locale, PluralTranslator, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { companyTabRoute } from "../../lib/companytab";
import { labelFor } from "../../lib/labelfor";
import { routeHash } from "../../lib/router";
import { readerOpens } from "../../lib/standingmarks";
import { dueOnDay } from "../../lib/standingpeeks";
import { ENGAGEMENT_LABELS } from "./company360.strip";
import { upcomingMeeting } from "./companynextmeeting";
import { activityHeadline } from "./companyrecent";

type Company360 = components["schemas"]["Company360"];
type Activity = NonNullable<Company360["activities"]>["data"][number];

export type TimelineWords = Readonly<{
  t: Translator;
  plural: PluralTranslator;
  locale: Locale;
  zone: string;
  /** The company's zone, which counts a task that has only a date. */
  companyZone?: string;
}>;

// How many earlier exchanges the axis draws beside the last contact. More
// history than this lives on the History tab.
const PAST_EVENTS = 6;
// How many stops the axis keeps for them once the clusters are folded.
const PAST_STOPS = 3;
// Exchanges this close together share one stop: their labels would otherwise
// sit on top of each other along the axis.
const CLUSTER_MS = 7 * 24 * 60 * 60 * 1000;

const KIND_WORD: Record<Activity["kind"], MessageKey> = {
  email: "co.recent.kind.email",
  call: "co.recent.kind.call",
  meeting: "co.recent.kind.meeting",
  note: "co.recent.kind.note",
  task: "co.recent.kind.task",
  message: "co.recent.kind.message",
};

// A meeting that never took place is not something that happened here.
const DID_NOT_HAPPEN = new Set(["canceled", "no_show", "rescheduled"]);

/**
 * The account's time on a dated line: what happened, the last contact,
 * what is owed or booked ahead, and the expected close. Read from the 360
 * alone, dated by `as_of`, never by the clock.
 */
export function companyTimeline(
  view: Company360,
  words: TimelineWords,
): { events: TimelineEvent[]; gap?: TimelineGap } {
  const asOf = Date.parse(view.as_of);
  const last = view.last_contact;
  const rows = view.activities?.data ?? [];
  const past = rows
    .filter(
      (row) =>
        row.kind !== "task" &&
        row.id !== last?.activity_id &&
        readerOpens(row) &&
        !DID_NOT_HAPPEN.has(row.meeting_status ?? "") &&
        activityHasHappened(row, asOf, words.zone),
    )
    .sort((a, b) => Date.parse(b.occurred_at) - Date.parse(a.occurred_at))
    .slice(0, PAST_EVENTS);
  const happened = clusters(past)
    .slice(0, PAST_STOPS)
    .reverse()
    .flatMap((cluster) => pastStop(cluster, words));
  return {
    events: [
      ...happened,
      ...lastContact(view, rows, words),
      ...owedAhead(view, words),
    ],
    gap: silence(view, words),
  };
}

// Groups exchanges, newest first, into runs that share one week. A busy week
// is then one stop that counts its exchanges rather than a pile of labels.
function clusters(newestFirst: readonly Activity[]): Activity[][] {
  const runs: Activity[][] = [];
  let runStart: number | undefined;
  let current: Activity[] = [];
  for (const row of newestFirst) {
    const at = Date.parse(row.occurred_at);
    if (runStart !== undefined && runStart - at < CLUSTER_MS) {
      current.push(row);
      continue;
    }
    current = [row];
    runs.push(current);
    runStart = at;
  }
  return runs;
}

// One stop for a run: the exchange itself when it stands alone, else how many
// there were across which days.
function pastStop(
  run: readonly Activity[],
  words: TimelineWords,
): TimelineEvent[] {
  const dayOf = (row: Activity) =>
    activityStopDay(row.occurred_at, row.occurred_precision, words);
  const [newest] = run;
  const oldest = run.at(-1);
  if (!newest || !oldest) {
    return [];
  }
  const alone = run.length === 1;
  return [
    {
      key: `activity-${newest.id}`,
      at: activityPlacedAt(
        { at: newest.occurred_at, precision: newest.occurred_precision },
        words.zone,
      ),
      precision: "instant",
      title: alone
        ? activityHeadline(newest, words.t)
        : words.t("co.spine.exchangeCount", {
            count: formatNumber(run.length, words.locale),
          }),
      sub: alone
        ? `${dayOf(newest)} · ${words.t(labelFor(KIND_WORD, newest.kind))}`
        : `${dayOf(oldest)}–${dayOf(newest)}`,
      kind: "done",
      activityIds: run.map((row) => row.id),
    },
  ];
}

// An activity's day on the spine; a `day` entry reads its own date.
function activityStopDay(
  at: string,
  precision: OccurredPrecision,
  words: TimelineWords,
): string {
  return activityDay(at, precision, words.locale, words.zone, formatDayMonth);
}

function lastContact(
  view: Company360,
  rows: readonly Activity[],
  words: TimelineWords,
): TimelineEvent[] {
  const last = view.last_contact;
  if (!last) {
    return [];
  }
  const row = rows.find((candidate) => candidate.id === last.activity_id);
  return [
    {
      key: "last-contact",
      at: activityPlacedAt(
        { at: last.at, precision: last.occurred_precision },
        words.zone,
      ),
      precision: "instant",
      title: row
        ? activityHeadline(row, words.t)
        : words.t("co.spine.lastSpoke"),
      sub: `${activityStopDay(last.at, last.occurred_precision, words)} · ${words.t(row ? "co.spine.lastSpoke" : labelFor(KIND_WORD, last.kind))}`,
      kind: "last",
      activityIds: [last.activity_id],
    },
  ];
}

function owedAhead(view: Company360, words: TimelineWords): TimelineEvent[] {
  const events: TimelineEvent[] = [];
  const day = (iso: string) => formatDayMonth(iso, words.locale, words.zone);
  // The two the spine always drew: a longer list is the Tasks tab.
  for (const step of (view.next_steps?.data ?? []).slice(0, 2)) {
    if (step.due_at) {
      const due = dueOnDay(
        words,
        step.due_at,
        step.due_has_time,
        step.due_intent,
      );
      const at = due.at;
      const dueDay = (iso: string) =>
        formatDayMonth(iso, words.locale, due.zone);
      events.push({
        key: `step-${step.activity_id}`,
        at,
        precision: "instant",
        title: step.subject,
        // The card says how late it is beside this, so it names who owes it.
        sub: [words.t("co.next.due", { when: dueDay(at) }), step.assignee_name]
          .filter(Boolean)
          .join(" · "),
        kind: step.overdue ? "late" : "ahead",
        href: routeHash(companyTabRoute(view.company.id, "tasks")),
      });
    }
  }
  const meeting = upcomingMeeting(view, words.companyZone ?? words.zone);
  if (meeting) {
    events.push({
      key: `meeting-${meeting.activity_id}`,
      at: activityPlacedAt(
        { at: meeting.starts_at, precision: meeting.occurred_precision },
        words.zone,
      ),
      precision: "instant",
      title: meeting.subject,
      sub: meetingWhenWho(meeting, words),
      kind: "ahead",
      href: routeHash(companyTabRoute(view.company.id, "meetings")),
    });
  }
  const close = view.state_strip?.commercial?.next_close_on;
  if (close) {
    const rows = closingDeals(view, close, words);
    events.push({
      key: "close",
      at: close,
      precision: "day",
      title: words.t("co.spine.expectedClose"),
      sub: day(close),
      kind: "end",
      rows: rows.length > 0 ? rows : undefined,
    });
  }
  return events;
}

// The booked meeting's day and time and who comes, for its card.
function meetingWhenWho(
  meeting: NonNullable<Company360["next_meeting"]>,
  words: TimelineWords,
): string {
  const when = activityStopDay(
    meeting.starts_at,
    meeting.occurred_precision,
    words,
  );
  const names = meeting.participants.map((who) => who.display_name);
  const more = (meeting.participants_more ?? 0) + Math.max(names.length - 2, 0);
  const others =
    more > 0
      ? words.plural("standing.timeline.more", more, {
          count: formatNumber(more, words.locale),
        })
      : undefined;
  const time = activityTimeOfDay(
    meeting.starts_at,
    meeting.occurred_precision,
    words.locale,
    words.zone,
  );
  return [
    time === null ? when : `${when}, ${time}`,
    [names.slice(0, 2).join(", "), others].filter(Boolean).join(" "),
  ]
    .filter(Boolean)
    .join(" · ");
}

// The open deals that close on the strip's date, each a door to the deal.
function closingDeals(view: Company360, close: string, words: TimelineWords) {
  return (view.deals?.data ?? [])
    .filter(
      (deal) => deal.status === "open" && deal.expected_close_date === close,
    )
    .map((deal) => ({
      key: deal.deal_id,
      title: deal.name,
      sub: [
        deal.stage_name,
        deal.stalled ? words.t("deal.stalledBadge") : undefined,
      ]
        .filter(Boolean)
        .join(" · "),
      right:
        deal.amount?.amount_minor != null && deal.amount.currency
          ? formatMoneyCompact(
              deal.amount.amount_minor,
              deal.amount.currency,
              words.locale,
            )
          : undefined,
      href: routeHash({ screen: "deals", id: deal.deal_id }),
    }));
}

// The wait since the last word, on the server's own reading of whose move it
// is. It runs from our last message when they owe a reply, from theirs when
// we do.
function silence(
  view: Company360,
  words: TimelineWords,
): TimelineGap | undefined {
  const state = view.state_strip?.engagement?.state;
  const since: ActivityMoment | undefined =
    state === "waiting_on_them" && view.last_outbound_at
      ? {
          at: view.last_outbound_at,
          precision: view.last_outbound_precision ?? "instant",
        }
      : state === "waiting_on_us" && view.last_inbound_at
        ? {
            at: view.last_inbound_at,
            precision: view.last_inbound_precision ?? "instant",
          }
        : undefined;
  if (!since || (state !== "waiting_on_them" && state !== "waiting_on_us")) {
    return undefined;
  }
  const from = since.at;
  const asOf = Date.parse(view.as_of);
  const days = -activityDaysAway(
    from,
    since.precision,
    asOf,
    words.zone,
    words.zone,
  );
  if (days < 1) {
    return undefined;
  }
  return {
    from,
    title: words.plural("standing.days", days, {
      count: formatNumber(days, words.locale),
    }),
    sub: words.t(labelFor(ENGAGEMENT_LABELS, state)),
  };
}
