// The lead's time on one axis, as events for `StandingTimeline`: when it
// arrived, our first answer, their newest message, and a meeting booked
// ahead. Read from the lead's own fields, the newest messages the server
// dated over every row, and the activity page for the meeting.

import type { components } from "../../api/schema";
import type {
  TimelineEvent,
  TimelineGap,
} from "../../design-system/standingtimeline";
import {
  type ActivityMoment,
  activityDay,
  activityDaysAway,
  activityPlacedAt,
} from "../../format/activitywhen";
import {
  formatDayMonth,
  formatDuration,
  formatNumber,
} from "../../format/format";
import { leadIdentityName } from "../../lib/leadname";
import { nextBookedMeeting } from "../../lib/standingmarks";
import type { ReadingContext } from "./leadstandingparts";

type Lead = components["schemas"]["Lead"];
type Activity = components["schemas"]["Activity"];

export type LeadTimeline = Readonly<{
  events: TimelineEvent[];
  gap?: TimelineGap;
}>;

export type LastMessages = Readonly<{
  inbound?: Activity;
  outbound?: Activity;
}>;

export function leadTimeline(
  lead: Lead,
  activities: readonly Activity[],
  last: LastMessages,
  source: string,
  ctx: ReadingContext,
): LeadTimeline {
  const { t, locale, zone } = ctx;
  const day = (at: string) => formatDayMonth(at, locale, zone);
  const name = leadIdentityName(lead) || t("lead.unnamed");
  const dayOf = (row: Activity) =>
    activityDay(
      row.occurred_at,
      row.occurred_precision,
      locale,
      zone,
      formatDayMonth,
    );
  const placedAt = (row: Activity) =>
    activityPlacedAt(
      { at: row.occurred_at, precision: row.occurred_precision },
      zone,
    );
  const theirs = last.inbound;
  const ours = last.outbound;
  const events: TimelineEvent[] = [
    {
      key: "received",
      at: lead.created_at,
      precision: "instant",
      title: source,
      sub: t("lead.timeline.received", { at: day(lead.created_at) }),
      kind: "done",
    },
  ];
  const answer = firstResponseEvent(lead, ctx);
  if (answer) {
    events.push(answer);
  }
  const theirsIsLast =
    theirs &&
    (!ours || Date.parse(theirs.occurred_at) >= Date.parse(ours.occurred_at));
  if (theirs) {
    events.push({
      key: `inbound-${theirs.id}`,
      at: placedAt(theirs),
      precision: "instant",
      title: t("standing.wrote", { name }),
      sub: theirsIsLast
        ? t("lead.timeline.lastContact", { at: dayOf(theirs) })
        : dayOf(theirs),
      kind: theirsIsLast ? "last" : "done",
      activityIds: [theirs.id],
    });
  }
  const meeting = nextBookedMeeting(activities, ctx.asOf, ctx.record);
  if (meeting) {
    events.push({
      key: `meeting-${meeting.id}`,
      at: placedAt(meeting),
      precision: "instant",
      title: meeting.subject?.trim() || t("lead.figure.nextMeeting"),
      sub: t("lead.timeline.booked", { at: dayOf(meeting) }),
      kind: "ahead",
    });
  }
  const newest = theirsIsLast ? theirs : ours;
  return {
    events,
    gap:
      newest &&
      silence(
        lead,
        { at: newest.occurred_at, precision: newest.occurred_precision },
        Boolean(theirsIsLast),
        ctx,
      ),
  };
}

// A stamp written by a status move claims no reply, only who moved the lead.
function firstResponseTitle(lead: Lead, ctx: ReadingContext): string {
  if (!lead.first_response_marked_by) {
    return ctx.t("lead.timeline.weReplied");
  }
  return ctx.markedBy
    ? ctx.t("lead.timeline.markedContacted", { user: ctx.markedBy })
    : ctx.t("lead.timeline.markedContactedNoName");
}

// Our first answer, with how long the lead waited for it.
function firstResponseEvent(
  lead: Lead,
  ctx: ReadingContext,
): TimelineEvent | undefined {
  const at = lead.first_response_at;
  if (!at) {
    return undefined;
  }
  const day = formatDayMonth(at, ctx.locale, ctx.zone);
  const span = Date.parse(at) - Date.parse(lead.arrived_at ?? lead.created_at);
  return {
    key: "first-response",
    at,
    precision: "instant",
    title: firstResponseTitle(lead, ctx),
    sub:
      span >= 0
        ? ctx.t("lead.timeline.repliedIn", {
            at: day,
            span: formatDuration(span, ctx.locale),
          })
        : day,
    kind: "done",
  };
}

// The days since the newest exchange, while the lead is open: their message
// last leaves the move with us, ours last leaves it with them. Under a day is
// no silence worth drawing.
function silence(
  lead: Lead,
  from: ActivityMoment,
  yourMove: boolean,
  ctx: ReadingContext,
): TimelineGap | undefined {
  const asOf = Date.parse(ctx.asOf);
  const days = -activityDaysAway(
    from.at,
    from.precision,
    asOf,
    ctx.zone,
    ctx.record,
  );
  if (lead.archived_at || days < 1) {
    return undefined;
  }
  return {
    from: from.at,
    title: ctx.t("contact.strip.days", {
      count: formatNumber(days, ctx.locale),
    }),
    sub: ctx.t(yourMove ? "lead.gap.yourMove" : "lead.gap.theirMove"),
  };
}
