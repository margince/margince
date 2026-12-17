// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { CalendarDays } from "lucide-react";
import type { ReactNode } from "react";
import type { components } from "../api/schema";
import {
  Badge,
  Button,
  type ButtonVariant,
  EmptyState,
} from "../design-system/atoms";
import { MenuGroup, OverflowMenu } from "../design-system/overflowmenu";
import { Panel, PanelBody, PanelRow } from "../design-system/panel";
import { LoadMoreButton } from "../design-system/querystates";
import {
  type TimelineFilters,
  useRecordTimeline,
} from "../design-system/recordtimeline";
import {
  type SectionState,
  SurfaceState,
  sectionState,
} from "../design-system/surfacestate";
import { formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";
import { entityTimelineKeys } from "../lib/activitykeys";
import { useActivity } from "../lib/activityread";
import {
  type BriefMeeting,
  factsOfActivity,
  factsOfNext,
} from "./meetingbrief/facts";
import type { MeetingFacts } from "./meetingbrief/header";
import { type NextMeeting, NextMeetingCard } from "./meetingnext";
import { MeetingRhythm } from "./meetingrhythm";
import { MeetingRow, MeetingRowsPending } from "./meetingrows";
import { HeldMeetingsList, PastMeetingRow } from "./meetingsheld";
import {
  bookedCount,
  canStartMeetingList,
  type MeetingsView,
  pastState,
  splitMeetings,
  timelineRead,
  useAnswers,
  useFaces,
  useRhythmLabels,
} from "./recordmeetings.read";

type Activity = components["schemas"]["Activity"];
type Listed = ReturnType<typeof useRecordTimeline>;

// The brief verb for one meeting, booked or already held. Read afterwards, a
// brief is how a reader recovers what a room agreed.
//
// Every reason not to offer it is decided here, so no caller can forget one:
//
//   - no id, or no drawer to open: nothing to ask for.
//   - a row that is not a meeting: the endpoint answers 404 for other kinds.
//   - a meeting the reader may discover but not read (`content_state:
//     "withheld"`). The brief endpoint applies that stricter content gate.
export function MeetingBriefAction({
  activity,
  onBriefMeeting,
  facts,
  variant,
  past = false,
}: Readonly<{
  activity: Pick<Activity, "id" | "kind" | "content_state"> | undefined;
  onBriefMeeting?: BriefMeeting;
  // Names the meeting in the drawer it opens.
  facts?: MeetingFacts;
  // Filled for the next meeting: a reader is about to walk in, and the verb is
  // the row's lead. In a row's menu it takes the menu's glyph instead.
  variant?: ButtonVariant | "menu";
  // A meeting already held has a brief to read back, not one to prepare.
  past?: boolean;
}>) {
  const t = useT();
  if (!activity?.id || !onBriefMeeting) {
    return null;
  }
  if (activity.kind !== "meeting" || activity.content_state === "withheld") {
    return null;
  }
  const activityId = activity.id;
  const verb = t(past ? "contact.meeting.readBrief" : "contact.meeting.brief");
  return (
    <Button
      variant={variant === "menu" ? undefined : variant}
      action={variant === "menu" ? "review" : undefined}
      onClick={() => onBriefMeeting(activityId, facts)}
    >
      {verb}
    </Button>
  );
}

const MEETINGS_ONLY: TimelineFilters = { kind: "meeting" };

/** A record's own ways to start a meeting, in the Upcoming panel's head. */
export type MeetingBooking = Readonly<{
  // Filled only while nothing is booked: then booking is the tab's next move.
  verbs: (lead: boolean) => ReactNode;
  // What a failed copy of the booking link leaves for the reader to copy.
  notice?: ReactNode;
}>;

/** A record's Meetings tab. The lists are the record's activity read narrowed
 *  to meetings, so a company's tab holds its contacts' meetings, as its History does. */
export function RecordMeetings({
  entity,
  recordId,
  view,
  loading,
  startListWhileLoading = false,
  next,
  onBriefMeeting,
  booking,
  nextNote,
  nextVerbs,
  waiting,
  knownContacts = new Map(),
  name,
  emptyNote,
}: Readonly<{
  entity: "contact" | "company";
  recordId: string | undefined;
  view?: MeetingsView;
  loading: boolean;
  startListWhileLoading?: boolean;
  next?: NextMeeting;
  onBriefMeeting?: BriefMeeting;
  booking?: MeetingBooking;
  // Margince's line about why the next meeting is worth reading ahead of, and
  // the verbs that line offers beside the brief.
  nextNote?: Readonly<{ by: string; whyNow: string }>;
  nextVerbs?: ReactNode;
  // Invitations still waiting on an answer, drawn between booked and past.
  // Given only while some wait, so a tab with them is never called empty.
  waiting?: ReactNode;
  // Contact names the tab already holds, by id, for the faces on its rows.
  knownContacts?: ReadonlyMap<string, string>;
  // The record's own name, for a screen reader's name of the rhythm.
  name?: string;
  // Replaces the empty tab's line, for a record whose ways to start a meeting
  // depend on what the reader has set up.
  emptyNote?: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const rhythmLabels = useRhythmLabels(name);
  const listed = useRecordTimeline(entity, recordId ?? "", {
    filters: MEETINGS_ONLY,
    enabled: canStartMeetingList(recordId, view, startListWhileLoading),
  });
  const invalidateKeys = recordId ? entityTimelineKeys(entity, recordId) : [];
  const answers = useAnswers(invalidateKeys);
  const facesOf = useFaces(
    listed.activities,
    knownContacts,
    entity === "contact" ? recordId : undefined,
  );
  const { ahead, held, pastReached } = splitMeetings(
    listed.activities,
    view?.as_of ?? "",
    next?.activity_id,
  );
  const upcoming = sectionState(
    view,
    "next_meeting",
    Boolean(view),
    (next ? 1 : 0) + ahead.length,
    loading,
  );
  const past = pastState(view, loading, listed, held.length);
  const { withheld, ...timeline } = timelineRead(view, listed);
  const booked = bookedCount(upcoming, timeline, pastReached, [next, ...ahead]);
  if (upcoming === "empty" && past === "empty" && !listed.isError && !waiting)
    return (
      <div className="record-stack meetingrows-tab">
        <EmptyState
          title={t("contact.meetings.emptyTitle")}
          action={booking?.verbs(true)}
        >
          {emptyNote ?? t(`contact.meetings.emptyNote.${entity}`)}
        </EmptyState>
        {booking?.notice}
      </div>
    );
  const rhythmed =
    (upcoming === "ready" || upcoming === "empty") && !listed.isError;
  const briefOf = (activity: Activity, past: boolean) => (
    <MeetingBriefAction
      activity={activity}
      onBriefMeeting={onBriefMeeting}
      facts={factsOfActivity(activity, knownContacts)}
      variant="menu"
      past={past}
    />
  );
  return (
    <div className="record-stack meetingrows-tab">
      {view && rhythmed && (
        <MeetingRhythm
          meetings={listed.activities}
          next={next}
          asOf={view.as_of}
          labels={rhythmLabels}
          withheld={withheld}
        />
      )}
      <Panel
        title={t("contact.meetings.upcoming")}
        titleAction={
          <>
            {upcoming === "ready" && booked !== null && (
              <Badge job="count">{formatNumber(booked, locale)}</Badge>
            )}
            {booking?.verbs(upcoming === "empty")}
          </>
        }
      >
        {booking?.notice && <PanelBody>{booking.notice}</PanelBody>}
        <UpcomingBody
          state={upcoming}
          listed={listed}
          lead={
            view &&
            next && (
              <NextMeetingLead
                next={next}
                asOf={view.as_of}
                listed={listed}
                note={nextNote}
                verbs={
                  <>
                    <MeetingBriefAction
                      // next_meeting has no content_state: the composite
                      // read withholds the whole section, never one row.
                      activity={{
                        id: next.activity_id,
                        kind: "meeting",
                      }}
                      onBriefMeeting={onBriefMeeting}
                      facts={factsOfNext(next)}
                      variant="ai"
                    />
                    {nextVerbs}
                  </>
                }
              />
            )
          }
        >
          {ahead.map((activity) => (
            <MeetingRow
              key={activity.id}
              activity={activity}
              asOf={view?.as_of}
              faces={facesOf(activity)}
              menu={
                onBriefMeeting &&
                activity.content_state !== "withheld" && (
                  <RowMenu activity={activity}>
                    {briefOf(activity, false)}
                  </RowMenu>
                )
              }
            />
          ))}
        </UpcomingBody>
      </Panel>
      {waiting}
      <PastPanel
        state={past}
        held={held}
        listed={listed}
        row={(activity) => (
          <PastMeetingRow
            key={activity.id}
            activity={activity}
            faces={facesOf(activity)}
            invalidateKeys={invalidateKeys}
            onAnswered={answers.onAnswered(activity)}
            followUp={answers.followUpOf(activity)}
            brief={briefOf(activity, true)}
          />
        )}
      />
    </div>
  );
}

// What is behind the reader, month by month. Its count shows once every page
// that may hold one is read.
function PastPanel({
  state,
  held,
  listed,
  row,
}: Readonly<{
  state: SectionState;
  held: readonly Activity[];
  listed: Listed;
  row: (activity: Activity) => ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const ready = state === "ready";
  const more = listed.hasNextPage ? "+" : "";
  // The one list feeds both panels, so its failure is told once, under the
  // next meeting, with the one Retry.
  if (state === "failed") return null;
  return (
    <Panel
      title={t("contact.meetings.past")}
      titleAction={
        ready &&
        held.length > 0 && (
          <Badge job="count">{`${formatNumber(held.length, locale)}${more}`}</Badge>
        )
      }
      footer={
        ready && listed.hasNextPage ? (
          <LoadMoreButton
            query={listed}
            label={t("contact.meetings.showOlder")}
          />
        ) : null
      }
    >
      {ready ? (
        <HeldMeetingsList held={held} row={row} />
      ) : (
        <PanelState
          state={state}
          label={t("contact.meetings.past")}
          emptyLabel={t("contact.meetings.noneLogged")}
          onRetry={() => void listed.refetch()}
        />
      )}
    </Panel>
  );
}

// A booked meeting's menu: its brief waits here, so the next meeting's filled
// brief is the one in view.
function RowMenu({
  activity,
  children,
}: Readonly<{ activity: Activity; children: ReactNode }>) {
  const t = useT();
  return (
    <OverflowMenu
      label={t("record.moreActionsFor", {
        subject: activity.subject ?? t("contact.meetings.untitled"),
      })}
      glyphs="action"
    >
      <MenuGroup>{children}</MenuGroup>
    </OverflowMenu>
  );
}

// A panel's state other than its rows: loading as rows, the rest in words.
function PanelState({
  state,
  label,
  emptyLabel,
  onRetry,
  asRow = false,
}: Readonly<{
  state: SectionState;
  label: string;
  emptyLabel: string;
  onRetry?: () => void;
  // Under a row of the same panel, where a body's seam would run edge to edge.
  asRow?: boolean;
}>) {
  if (state === "loading") return <MeetingRowsPending label={label} />;
  const Frame = asRow ? PanelRow : PanelBody;
  return (
    <Frame>
      {state === "empty" ? (
        <EmptyState glyph={CalendarDays}>{emptyLabel}</EmptyState>
      ) : (
        <SurfaceState
          state={state}
          loadingLabel={label}
          emptyLabel={emptyLabel}
          detail={onRetry ? { onRetry } : undefined}
        >
          {null}
        </SurfaceState>
      )}
    </Frame>
  );
}

// What is booked: the next meeting, then the rest. A list that failed says so
// under the next meeting, which the record's own read still carries.
function UpcomingBody({
  state,
  listed,
  lead,
  children,
}: Readonly<{
  state: SectionState;
  listed: Listed;
  lead: ReactNode;
  children: ReactNode;
}>) {
  const t = useT();
  const label = t("contact.meetings.upcoming");
  const failed = (asRow: boolean) => (
    <PanelState
      state="failed"
      label={label}
      emptyLabel={t("contact.meetings.noneBooked")}
      onRetry={() => void listed.refetch()}
      asRow={asRow}
    />
  );
  if (state !== "ready") {
    if (state === "empty" && listed.isError) return failed(false);
    const waiting = state === "empty" && listed.isPending;
    return (
      <PanelState
        state={waiting ? "loading" : state}
        label={label}
        emptyLabel={t("contact.meetings.noneBooked")}
      />
    );
  }
  return (
    <>
      {lead}
      {listed.isPending ? <MeetingRowsPending rows={2} /> : children}
      {listed.isError && failed(true)}
    </>
  );
}

// The booked meeting, drawn large. The meeting's own row says whether it was
// booked through Margince. The record's list carries it unless a busy
// calendar pushed it past the first page; then it is read on its own.
function NextMeetingLead({
  next,
  asOf,
  listed,
  note,
  verbs,
}: Readonly<{
  next: NextMeeting;
  asOf: string;
  listed: Listed;
  note?: Readonly<{ by: string; whyNow: string }>;
  verbs: ReactNode;
}>) {
  const listedRow = listed.activities.find(
    (activity) => activity.id === next.activity_id,
  );
  const ownRow = useActivity(
    next.activity_id,
    !listedRow && listed.isSuccess && listed.hasNextPage,
  );
  return (
    <NextMeetingCard
      next={next}
      asOf={asOf}
      activity={listedRow ?? ownRow.data}
      note={note}
      verbs={verbs}
    />
  );
}
