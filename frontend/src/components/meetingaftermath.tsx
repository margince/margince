// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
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
import type { WriteTo, WriteToTarget } from "../lib/writeto";
import { useMeetingOutcome } from "./taskactions";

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
  const toast = useToast();
  const zone = useViewerZone();
  const client = useQueryClient();
  const record = useMeetingOutcome([worklistKey]);
  const [chosen, setChosen] = useState(false);
  const next = useMutation({
    mutationFn: async (action: "link" | "reminder") => {
      if (action === "link") return sendBookingLink(activity, writeTo, t);
      const tomorrow = shiftCalendarDay(calendarDay(new Date(), zone), 1);
      unwrap(
        await api.POST("/tasks", {
          body: {
            subject: t("meeting.reminderSubject", {
              subject:
                activity.subject ?? t("worklist.untitled.meeting_outcome"),
            }),
            source: "manual",
            source_activity_id: activity.id,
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
      setChosen(true);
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
          setChosen(true);
          toast.show(t("worklist.verb.meetingOutcomeRecorded"));
        },
        onError: () =>
          toast.show(t("worklist.verb.meetingOutcomeFailed"), {
            tone: "danger",
          }),
      },
    );
  return (
    <>
      <span>{t("worklist.verb.meetingOutcomeRecorded")}</span>{" "}
      {!chosen &&
        (status === "canceled" ? (
          <>
            <span>{t("meeting.calledOffBy")}</span>{" "}
            {(["them", "us", "other"] as const).map((by) => (
              <Button
                key={by}
                disabled={record.isPending}
                onClick={() => canceledBy(by)}
              >
                {t(`meeting.calledOffBy.${by}`)}
              </Button>
            ))}
          </>
        ) : (
          <>
            <Button
              disabled={next.isPending}
              onClick={() => next.mutate("link")}
            >
              {t("meeting.sendBookingLink")}
            </Button>
            <Button
              disabled={next.isPending}
              onClick={() => next.mutate("reminder")}
            >
              {t("meeting.remindTomorrow")}
            </Button>
          </>
        ))}
    </>
  );
}
