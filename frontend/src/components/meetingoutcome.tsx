// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryKey } from "@tanstack/react-query";
import { useState } from "react";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { OverflowMenu } from "../design-system/overflowmenu";
import { Row } from "../design-system/stack";
import { RowLine } from "../design-system/timelinerowline";
import { MeetingNotesText } from "../design-system/timelinetext";
import { useToast } from "../design-system/toast";
import { useT } from "../i18n";
import { attendeesEditable } from "../lib/attendeeedit";
import { useCanWriteRecord } from "../lib/capability";
import { meetingNotesText } from "../lib/meetingrecord";
import { worklistKey } from "../lib/workkeys";
import { useWriteTo } from "../lib/writeto";
import { EditAttendeesDialog } from "./attendeeedit";
import { MeetingAftermath, openRescheduledMeeting } from "./meetingaftermath";
import {
  type MeetingDialogMode,
  MeetingOutcomeDialog,
} from "./meetingoutcome.dialog";
import { MeetingTranscripts } from "./meetingtranscripts";
import { useMeetingOutcome } from "./taskactions";

type Activity = components["schemas"]["Activity"];

export function MeetingRecordDetails({
  activity,
}: Readonly<{ activity: Activity }>) {
  const t = useT();
  const writable = useCanWriteRecord("activity", activity);
  const invalidateKeys = [
    ["activity", activity.id],
    ["activities"],
    worklistKey,
  ];
  if (activity.kind !== "meeting" || activity.content_state === "withheld")
    return null;
  return (
    <>
      {activity.meeting_notes && activity.meeting_notes !== activity.body && (
        <MeetingNotesText notes={activity.meeting_notes} />
      )}
      <Row>
        <RecordMeetingOutcome
          activity={activity}
          invalidateKeys={invalidateKeys}
        />
        {writable && activity.awaiting_outcome && (
          <OverflowMenu glyphs="action" label={t("record.moreActions")}>
            <MeetingMenuActions
              activity={activity}
              invalidateKeys={invalidateKeys}
            />
          </OverflowMenu>
        )}
      </Row>
    </>
  );
}

export function RecordMeetingOutcome({
  activity,
  invalidateKeys,
}: Readonly<{
  activity: Activity;
  invalidateKeys: readonly QueryKey[];
}>) {
  const t = useT();
  const writable = useCanWriteRecord("activity", activity);
  return (
    <>
      {activity.meeting_canceled_by && (
        <RowLine>
          {t("meeting.calledOffBy")}{" "}
          {t(`meeting.calledOffBy.${activity.meeting_canceled_by}`)}
        </RowLine>
      )}
      {writable && !activity.awaiting_outcome && (
        <HeldMeetingNotes activity={activity} invalidateKeys={invalidateKeys} />
      )}
      <MeetingTranscripts
        key={activity.id}
        activity={activity}
        invalidateKeys={invalidateKeys}
      />
    </>
  );
}

export function MeetingMenuActions({
  activity,
  invalidateKeys,
  onAnswered,
}: Readonly<{
  activity: Activity;
  invalidateKeys: readonly QueryKey[];
  onAnswered?: Parameters<typeof MeetingOutcome>[0]["onAnswered"];
}>) {
  const writable = useCanWriteRecord("activity", activity);
  if (!activity.awaiting_outcome)
    return (
      <EditHeldMeeting activity={activity} invalidateKeys={invalidateKeys} />
    );
  if (
    !writable ||
    activity.kind !== "meeting" ||
    activity.content_state === "withheld"
  )
    return null;
  return (
    <MeetingOutcome
      id={activity.id}
      version={activity.version}
      title={activity.subject ?? undefined}
      invalidateKeys={[...invalidateKeys, worklistKey]}
      onAnswered={onAnswered}
      inMenu
    />
  );
}

// A row's door names the notes it opens, or the act of starting them; the
// menu's verb names the act either way.
function notesLabelKey(door: boolean | undefined, edits: boolean) {
  if (door)
    return edits
      ? "worklist.verb.meetingNotes"
      : "worklist.verb.meetingAddNotes";
  return edits
    ? "worklist.verb.meetingEditNotes"
    : "worklist.verb.meetingAddNotes";
}

/** A held meeting's notes, written later without changing its invitation. As a
 *  `door` it is a record row's one verb: "Notes", or "Add notes" before any. */
export function HeldMeetingNotes({
  activity,
  invalidateKeys,
  door = false,
}: Readonly<{
  activity: Activity;
  invalidateKeys: readonly QueryKey[];
  door?: boolean;
}>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const writable = useCanWriteRecord("activity", activity);
  if (
    (door && !writable) ||
    activity.kind !== "meeting" ||
    activity.meeting_status !== "held" ||
    activity.content_state === "withheld"
  ) {
    return null;
  }
  const title = activity.subject ?? undefined;
  const edits = Boolean(meetingNotesText(activity).trim());
  const name = title
    ? t(
        edits
          ? "worklist.verb.meetingEditNotesFor"
          : "worklist.verb.meetingAddNotesFor",
        { subject: title },
      )
    : undefined;
  return (
    <>
      <Button aria-label={name} onClick={() => setOpen(true)}>
        {t(notesLabelKey(door, edits))}
      </Button>
      {open && (
        <MeetingOutcomeDialog
          id={activity.id}
          title={title}
          invalidateKeys={invalidateKeys}
          mode="notes"
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

/** The shared outcome controls for the Worklist and meeting panel. */
export function MeetingOutcome({
  id,
  version,
  title,
  invalidateKeys,
  onAnswered,
  inMenu,
}: Readonly<{
  inMenu?: boolean;
  id: string;
  version: number | undefined;
  // The reads that show this meeting, so each surface refreshes its own list.
  invalidateKeys: readonly QueryKey[];
  // The row's own heading for the meeting, so the dialog is titled before its read answers.
  title: string | undefined;
  // A surface whose row stays after the answer asks what comes next on that
  // row and confirms it itself; without one, the toast asks.
  onAnswered?: (saved: Activity, status: "no_show" | "canceled") => void;
}>) {
  const t = useT();
  const toast = useToast();
  const [open, setOpen] = useState<MeetingDialogMode | undefined>();
  const writeTo = useWriteTo();
  const record = useMeetingOutcome(invalidateKeys);
  const answer = (status: "no_show" | "canceled" | "rescheduled") => {
    record.mutate(
      { id, version, status },
      {
        onSuccess: (saved) => {
          if (status === "rescheduled") {
            void openRescheduledMeeting(saved, writeTo, t).catch(() =>
              toast.show(t("meeting.nextStepFailed"), { tone: "danger" }),
            );
            return;
          }
          if (onAnswered) {
            onAnswered(saved, status);
            return;
          }
          toast.show(
            <MeetingAftermath
              activity={saved}
              status={status}
              writeTo={writeTo}
            />,
            { sticky: true },
          );
        },
        onError: () =>
          toast.show(t("worklist.verb.meetingOutcomeFailed"), {
            tone: "danger",
          }),
      },
    );
  };
  return (
    <>
      {!inMenu && (
        <span className="t-caption">
          {t("worklist.verb.meetingHowDidItGo")}
        </span>
      )}
      <Button
        action="meetingHeld"
        disabled={record.isPending}
        aria-label={
          title
            ? t("worklist.verb.meetingHeldFor", { subject: title })
            : undefined
        }
        onClick={() => setOpen("held")}
      >
        {t("worklist.verb.meetingHeld")}
      </Button>
      <Button
        action={inMenu ? "meetingNoShow" : undefined}
        disabled={record.isPending}
        onClick={() => answer("no_show")}
      >
        {t("worklist.verb.meetingNoShow")}
      </Button>
      <Button
        action={inMenu ? "meetingCanceled" : undefined}
        disabled={record.isPending}
        onClick={() => answer("canceled")}
      >
        {t("worklist.verb.meetingCanceled")}
      </Button>
      <Button
        action={inMenu ? "meetingRescheduled" : undefined}
        disabled={record.isPending}
        onClick={() => answer("rescheduled")}
      >
        {t("worklist.verb.meetingRescheduled")}
      </Button>
      {open && (
        <MeetingOutcomeDialog
          id={id}
          title={title}
          invalidateKeys={invalidateKeys}
          mode={open}
          onClose={() => setOpen(undefined)}
        />
      )}
    </>
  );
}

/**
 * The edit verb of a logged meeting or call. A held meeting edits its whole
 * outcome. Any other entry typed by hand edits its attendees alone.
 */
export function EditHeldMeeting({
  activity,
  invalidateKeys,
}: Readonly<{
  activity: Activity;
  invalidateKeys: readonly QueryKey[];
}>) {
  const writable = useCanWriteRecord("activity", activity);
  if (!writable || activity.content_state === "withheld") return null;
  if (
    activity.kind === "meeting" &&
    activity.meeting_status === "held" &&
    !activity.awaiting_outcome
  ) {
    return <EditOutcome activity={activity} invalidateKeys={invalidateKeys} />;
  }
  return attendeesEditable(activity) ? (
    <EditAttendees activity={activity} invalidateKeys={invalidateKeys} />
  ) : null;
}

function EditOutcome({
  activity,
  invalidateKeys,
}: Readonly<{
  activity: Activity;
  invalidateKeys: readonly QueryKey[];
}>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button action="edit" onClick={() => setOpen(true)}>
        {t("record.edit")}
      </Button>
      {open && (
        <MeetingOutcomeDialog
          id={activity.id}
          title={activity.subject ?? undefined}
          invalidateKeys={invalidateKeys}
          mode="edit"
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function EditAttendees({
  activity,
  invalidateKeys,
}: Readonly<{
  activity: Activity;
  invalidateKeys: readonly QueryKey[];
}>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button onClick={() => setOpen(true)}>
        {t("meeting.editAttendees")}
      </Button>
      {open && (
        <EditAttendeesDialog
          id={activity.id}
          invalidateKeys={invalidateKeys}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}
