// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../api/schema";
import { AppLink } from "../design-system/applink";
import { Badge, PendingBody, Skeleton } from "../design-system/atoms";
import { AvatarStack } from "../design-system/avatarstack";
import { DateTile, type DateTileLook } from "../design-system/meetingchange";
import { PanelRow } from "../design-system/panel";
import {
  useDetailTooltip,
  useTruncationTooltipAround,
} from "../design-system/tooltip";
import {
  activityDaysAway,
  activityTimeSpan,
  type OccurredPrecision,
} from "../format/activitywhen";
import { formatNumber } from "../format/format";
import { useLocale, usePlural, useT } from "../i18n";
import { meetingNotesText } from "../lib/meetingrecord";
import { routeHash } from "../lib/router";
import { useViewerZone } from "../lib/viewerzone";
import { InvitationBadge } from "./booking-meeting-parts";
import "./meetingrows.css";

type Activity = components["schemas"]["Activity"];
type InvitationStatus = components["schemas"]["MeetingInvitation"]["status"];

/** One face a meeting row shows: a contact or a colleague. */
export type MeetingFace = Readonly<{
  name: string;
  identity: string;
  photo?: string | null;
}>;

/**
 * Whether a meeting has a page of its own to open: one booked through
 * Margince, which the reader may read. The invitation behind it answers the
 * content gate, so a row the reader may only discover offers no way in.
 */
export function opensMeetingPage(
  activity: Pick<Activity, "invitation_status" | "content_state"> | undefined,
): boolean {
  return Boolean(
    activity?.invitation_status && activity.content_state !== "withheld",
  );
}

/** A meeting called off keeps its date but is never upcoming. */
export function calledOff(
  activity: Pick<Activity, "meeting_status" | "invitation_status">,
): boolean {
  return (
    activity.meeting_status === "canceled" ||
    activity.invitation_status === "canceled" ||
    activity.invitation_status === "canceling"
  );
}

function tileLook(activity: Activity): DateTileLook {
  if (calledOff(activity)) return "off";
  return activity.meeting_status === "no_show" ? "missed" : "plain";
}

// When a recorded meeting ends, from its start and its length. A meeting
// logged without a length has no end to show.
export function endOf(activity: Activity): string | undefined {
  const seconds = activity.duration_seconds ?? 0;
  if (seconds <= 0) return undefined;
  return new Date(
    Date.parse(activity.occurred_at) + seconds * 1000,
  ).toISOString();
}

// Null for a meeting whose day alone is known: the date tile says all there is.
export function useMeetingSpan(
  start: string,
  end: string | undefined,
  precision: OccurredPrecision,
): string | null {
  const { locale } = useLocale();
  const zone = useViewerZone();
  return activityTimeSpan(start, end, precision, locale, zone);
}

// How far off a meeting still ahead is, counted in the calendar its date tile
// is drawn in and from the read's own `as_of`.
export function DaysAway({
  at,
  precision,
  asOf,
  lead,
}: Readonly<{
  at: string;
  precision: OccurredPrecision;
  asOf: string;
  lead?: boolean;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const days = activityDaysAway(at, precision, Date.parse(asOf), zone, zone);
  if (days < 0) return null;
  const label =
    days === 0
      ? t("contact.meetings.today")
      : days === 1
        ? t("contact.meetings.tomorrow")
        : plural("contact.meetings.inDays", days, {
            days: formatNumber(days, locale),
          });
  return (
    <Badge job="status" tone={lead ? "accent" : "default"}>
      {label}
    </Badge>
  );
}

/** The name a meeting goes by: a blank or whitespace subject names nothing. */
export function meetingTitle(
  subject: string | null | undefined,
): string | undefined {
  return subject?.trim() || undefined;
}

// The subject a row shows, redacted the same way the timeline's own row is.
export function meetingSubject(
  activity: Pick<Activity, "content_state" | "subject">,
  t: ReturnType<typeof useT>,
): string {
  return activity.content_state === "withheld"
    ? t("timeline.withheld")
    : (meetingTitle(activity.subject) ?? t("contact.meetings.untitled"));
}

// The subject, and the way into the meeting's own page where it has one. Two
// lines at most; the whole title shows on hover or focus once it is cut.
export function MeetingTitle({
  activityId,
  opens,
  lead,
  children,
}: Readonly<{
  activityId: string;
  opens: boolean;
  lead?: boolean;
  children: string;
}>) {
  const { ref, trigger, tip } =
    useTruncationTooltipAround<HTMLSpanElement>(children);
  const className = lead
    ? "meetingrows-title meetingrows-title-lead"
    : "meetingrows-title";
  return (
    <span ref={ref} {...trigger} className={className}>
      {opens ? (
        <AppLink
          className="entity-link"
          href={routeHash({ screen: "book", id: `meeting-${activityId}` })}
        >
          {children}
        </AppLink>
      ) : (
        children
      )}
      {tip}
    </span>
  );
}

// What became of a meeting, said only where it is not the ordinary answer.
export function MeetingStatus({
  outcome,
  invitation,
  canceledBy,
  awaiting,
}: Readonly<{
  outcome?: Activity["meeting_status"];
  invitation?: InvitationStatus | null;
  canceledBy?: Activity["meeting_canceled_by"];
  awaiting?: boolean;
}>) {
  const t = useT();
  if (invitation && invitation !== "confirmed")
    return <InvitationBadge status={invitation} />;
  if (awaiting)
    return (
      <Badge job="status" tone="warning">
        {t("contact.meetings.outcomeMissing")}
      </Badge>
    );
  if (outcome === "rescheduled")
    return (
      <Badge job="status">
        {t("history.value.meeting_status.rescheduled")}
      </Badge>
    );
  if (outcome === "no_show")
    return (
      <Badge job="status" tone="warning">
        {t("contact.meetings.noShow")}
      </Badge>
    );
  if (outcome === "canceled")
    return (
      <Badge job="status">
        {canceledBy
          ? t(`contact.meetings.canceledBy.${canceledBy}`)
          : t("contact.meetings.canceled")}
      </Badge>
    );
  return null;
}

/** Up to three faces, the whole list of names on hover or focus. */
function MeetingFaces({ faces }: Readonly<{ faces: readonly MeetingFace[] }>) {
  const t = useT();
  const names = faces.map((face) => face.name).join(", ");
  const { ref, trigger, tip } = useDetailTooltip<HTMLSpanElement>(names);
  if (faces.length === 0) return null;
  return (
    <span
      ref={ref}
      {...trigger}
      className="meetingrows-faces"
      role="img"
      aria-label={t("contact.meetings.with", { names })}
    >
      <AvatarStack contacts={faces} max={3} />
      {tip}
    </span>
  );
}

// The first line of a held meeting's notes, so a reader scanning the list sees
// what each one settled without opening it.
function notesExcerpt(activity: Activity): string | null {
  if (
    activity.meeting_status !== "held" ||
    activity.content_state === "withheld"
  )
    return null;
  const first = meetingNotesText(activity)
    .split("\n")
    .map((line) => line.replace(/^[\s#>*\-+]+|^\d+[.)]\s+/, "").trim())
    .find(Boolean);
  return first ?? null;
}

/** One meeting as a row of a panel. `below` takes a whole line under the text,
 *  so a question asked there never narrows the title's column. */
export function MeetingRow({
  activity,
  asOf,
  faces = [],
  verb,
  menu,
  below,
  verbTrack = false,
}: Readonly<{
  activity: Activity;
  // The read's own clock, for a meeting still ahead: it then says how far off.
  asOf?: string;
  faces?: readonly MeetingFace[];
  verb?: ReactNode;
  menu?: ReactNode;
  below?: ReactNode;
  // Reserves the verb's room even when this row has none, so rows of one
  // list keep their faces at one place.
  verbTrack?: boolean;
}>) {
  const t = useT();
  const span = useMeetingSpan(
    activity.occurred_at,
    endOf(activity),
    activity.occurred_precision,
  );
  const excerpt = notesExcerpt(activity);
  const side = faces.length > 0 || verb || verbTrack;
  return (
    <PanelRow>
      <article className="meetingrows-row">
        <DateTile
          at={activity.occurred_at}
          precision={activity.occurred_precision}
          look={tileLook(activity)}
        />
        <div className="meetingrows-body">
          <div className="meetingrows-headline">
            <MeetingTitle
              activityId={activity.id}
              opens={opensMeetingPage(activity)}
            >
              {meetingSubject(activity, t)}
            </MeetingTitle>
            <span className="meetingrows-badges">
              {asOf && (
                <DaysAway
                  at={activity.occurred_at}
                  precision={activity.occurred_precision}
                  asOf={asOf}
                />
              )}
              <MeetingStatus
                outcome={activity.meeting_status}
                invitation={activity.invitation_status}
                canceledBy={activity.meeting_canceled_by}
                // The question under the row says it already.
                awaiting={activity.awaiting_outcome && !below}
              />
            </span>
          </div>
          {span && <p className="t-caption t-num meetingrows-meta">{span}</p>}
          {excerpt && (
            <p className="t-caption meetingrows-excerpt">{excerpt}</p>
          )}
        </div>
        {(side || menu) && (
          <div className="meetingrows-end">
            {side && (
              <div
                className={
                  verbTrack
                    ? "meetingrows-side meetingrows-side-tracked"
                    : "meetingrows-side"
                }
              >
                <MeetingFaces faces={faces} />
                {verb}
              </div>
            )}
            {menu && <div className="meetingrows-menu">{menu}</div>}
          </div>
        )}
        {below && <div className="meetingrows-below">{below}</div>}
      </article>
    </PanelRow>
  );
}

const PENDING_ROWS = ["first", "second", "third"] as const;

/** A meetings panel while its rows load, drawn in their shape so the panel
 *  does not jump when they arrive. The rows are the panel's own children, so
 *  they take the same rules as real ones; the status line comes last so the
 *  first row is still the first. Without a `label` the rows stand under a
 *  panel that is already announced, such as one that leads with a ready row. */
export function MeetingRowsPending({
  label,
  rows = PENDING_ROWS.length,
}: Readonly<{ label?: string; rows?: number }>) {
  return (
    <>
      {PENDING_ROWS.slice(0, rows).map((row) => (
        <PanelRow key={row}>
          <div className="meetingrows-pending-row" aria-hidden="true">
            <Skeleton width="3.25rem" height="3.875rem" />
            <div className="meetingrows-pending-lines">
              <Skeleton width="60%" />
              <Skeleton width="35%" height={12} />
            </div>
          </div>
        </PanelRow>
      ))}
      {label && <PendingBody label={label} lines={0} />}
    </>
  );
}
