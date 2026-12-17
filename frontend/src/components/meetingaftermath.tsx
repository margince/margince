// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { useToast } from "../design-system/toast";
import {
  calendarDay,
  dueInstant,
  shiftCalendarDay,
} from "../format/calendarday";
import { useT } from "../i18n";
import { unwrap } from "../lib/problem";
import { navigate } from "../lib/router";
import { bookingPagePaused } from "../lib/scheduling-profile-query";
import { useViewerZone } from "../lib/viewerzone";
import { worklistKey } from "../lib/workkeys";
import { useWriteTo, type WriteTo, type WriteToTarget } from "../lib/writeto";
import { useMeetingOutcome } from "./taskactions";
import { writeMeetingOutcome } from "./taskactions.rowwrites";

type Activity = components["schemas"]["Activity"];

async function mailTarget(
  activity: Activity,
  t: ReturnType<typeof useT>,
): Promise<WriteToTarget> {
  const current = activity.email_target
    ? activity
    : unwrap(
        await api.GET("/activities/{id}", {
          params: { path: { id: activity.id } },
        }),
        t,
      );
  const target = current.email_target;
  if (!target || target.refusal) throw new Error(t("meeting.noGuestToWriteTo"));
  return { entityType: target.entity_type, entityId: target.entity_id };
}

async function sendBookingLink(
  activity: Activity,
  writeTo: WriteTo | null,
  t: ReturnType<typeof useT>,
) {
  if (!writeTo) throw new Error("No composer is available.");
  const profile = unwrap(await api.GET("/scheduling/profile"), t);
  if (!profile.public_url || bookingPagePaused(profile)) {
    throw new Error("Enable your booking page before sharing it.");
  }
  const target = await mailTarget(activity, t);
  writeTo({
    ...target,
    initialMessage: {
      subject: t("meeting.newTimeSubject"),
      body: t("meeting.newTimeBody", { link: profile.public_url }),
    },
  });
}

export async function openRescheduledMeeting(
  activity: Activity,
  writeTo: WriteTo | null,
  t: ReturnType<typeof useT>,
) {
  if (activity.calendar_managed) {
    navigate(
      { screen: "book", id: `meeting-${activity.id}` },
      new Map([["reschedule", "1"]]),
    );
    return;
  }
  await sendBookingLink(activity, writeTo, t);
}

// What follows a no-show or a meeting called off. One set of writes, asked on
// the record's row or in the toast once a Worklist row has left.
function useAftermathSteps(
  activity: Activity,
  writeTo: WriteTo | null,
  invalidateKeys: readonly QueryKey[],
  onChosen: () => void,
) {
  const t = useT();
  const toast = useToast();
  const zone = useViewerZone();
  const client = useQueryClient();
  const record = useMeetingOutcome(invalidateKeys);
  const next = useMutation({
    mutationFn: async ({
      action,
      meeting,
      composer,
    }: Readonly<{
      action: "link" | "reminder";
      meeting: Activity;
      composer: WriteTo | null;
    }>) => {
      if (action === "link") return sendBookingLink(meeting, composer, t);
      const tomorrow = shiftCalendarDay(calendarDay(new Date(), zone), 1);
      unwrap(
        await api.POST("/tasks", {
          body: {
            subject: t("meeting.reminderSubject", {
              subject:
                meeting.subject ?? t("worklist.untitled.meeting_outcome"),
            }),
            source: "manual",
            source_activity_id: meeting.id,
            due_at: dueInstant(tomorrow, zone),
            due_has_time: false,
            due_intent: { wall_clock: `${tomorrow}T23:59:59`, timezone: zone },
          },
        }),
        t,
      );
      await client.invalidateQueries({ queryKey: worklistKey });
    },
    onSuccess: () => {
      onChosen();
      toast.show(t("meeting.nextStepSaved"));
    },
    onError: () => toast.show(t("meeting.nextStepFailed"), { tone: "danger" }),
  });
  const canceledBy = (by: "them" | "us" | "other") =>
    record.mutate(
      {
        id: activity.id,
        version: activity.version,
        status: "canceled",
        canceledBy: by,
      },
      {
        onSuccess: () => {
          onChosen();
          toast.show(t("worklist.verb.meetingOutcomeRecorded"));
        },
        onError: () =>
          toast.show(t("worklist.verb.meetingOutcomeFailed"), {
            tone: "danger",
          }),
      },
    );
  return {
    nextStep: (action: "link" | "reminder") =>
      next.mutate({ action, meeting: activity, composer: writeTo }),
    nextPending: next.isPending,
    canceledBy,
    canceledPending: record.isPending,
  };
}

function AftermathVerbs({
  status,
  steps,
}: Readonly<{
  status: "no_show" | "canceled";
  steps: ReturnType<typeof useAftermathSteps>;
}>) {
  const t = useT();
  if (status === "canceled")
    return (
      <>
        <span className="t-caption">{t("meeting.calledOffBy")}</span>
        {CALLED_OFF_BY.map((by) => (
          <Button
            key={by}
            disabled={steps.canceledPending}
            onClick={() => steps.canceledBy(by)}
          >
            {t(`meeting.calledOffBy.${by}`)}
          </Button>
        ))}
      </>
    );
  return (
    <>
      <Button
        disabled={steps.nextPending}
        onClick={() => steps.nextStep("link")}
      >
        {t("meeting.sendBookingLink")}
      </Button>
      <Button
        disabled={steps.nextPending}
        onClick={() => steps.nextStep("reminder")}
      >
        {t("meeting.remindTomorrow")}
      </Button>
    </>
  );
}

const CALLED_OFF_BY = ["them", "us", "other"] as const;

/** The next step after a no-show or a cancellation, on the meeting's own row.
 *  `onDone` takes the line away once a step is chosen. */
export function MeetingFollowUp({
  activity,
  status,
  invalidateKeys,
  onDone,
}: Readonly<{
  activity: Activity;
  status: "no_show" | "canceled";
  invalidateKeys: readonly QueryKey[];
  onDone: () => void;
}>) {
  const writeTo = useWriteTo();
  const steps = useAftermathSteps(activity, writeTo, invalidateKeys, onDone);
  return (
    <div className="meetingrows-followup">
      <AftermathVerbs status={status} steps={steps} />
    </div>
  );
}

/**
 * Takes a recorded outcome back: the meeting asks how it went again. Read at
 * the moment of the undo, since a step chosen after the answer moved its version.
 */
export function useUndoMeetingOutcome(invalidateKeys: readonly QueryKey[]) {
  const t = useT();
  const toast = useToast();
  const client = useQueryClient();
  return useMutation({
    mutationFn: async ({
      id,
      status,
    }: Readonly<{ id: string; status: "booked" | null }>) => {
      const current = unwrap(
        await api.GET("/activities/{id}", { params: { path: { id } } }),
        t,
      );
      return writeMeetingOutcome({ id, version: current.version, status }, t);
    },
    onSuccess: (_saved, { id }) => {
      for (const queryKey of [...invalidateKeys, ["activity", id]])
        void client.invalidateQueries({ queryKey });
    },
    onError: () =>
      toast.show(t("worklist.verb.meetingOutcomeFailed"), { tone: "danger" }),
  });
}

// The confirmation lives in the toast host after the answered worklist row leaves.
export function MeetingAftermath({
  activity,
  status,
  writeTo,
}: Readonly<{
  activity: Activity;
  status: "no_show" | "canceled";
  writeTo: WriteTo | null;
}>) {
  const t = useT();
  const [chosen, setChosen] = useState(false);
  const steps = useAftermathSteps(activity, writeTo, [worklistKey], () =>
    setChosen(true),
  );
  return (
    <>
      <span>{t("worklist.verb.meetingOutcomeRecorded")}</span>{" "}
      {!chosen && <AftermathVerbs status={status} steps={steps} />}
    </>
  );
}
