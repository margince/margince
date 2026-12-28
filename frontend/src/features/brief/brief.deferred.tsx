// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, Suspense } from "react";
import { PendingBody } from "../../design-system/atoms";
import { useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";

// What Home opens on demand stays out of the code and catalog its first paint
// waits for. A drawer suspends inside a quiet boundary, so opening one never
// swaps the whole screen for the route's pending body.
export function Quiet({ children }: Readonly<{ children: ReactNode }>) {
  return <Suspense fallback={null}>{children}</Suspense>;
}

// A piece drawn in the page holds its place while its code arrives.
export function Pending({ children }: Readonly<{ children: ReactNode }>) {
  const t = useT();
  return (
    <Suspense fallback={<PendingBody label={t("common.loading")} />}>
      {children}
    </Suspense>
  );
}

const loadMeetingBrief = () => import("../../components/meetingbrief/drawer");
const loadWeeklyPage = () => import("./brief.weeklypage");
const loadWeekly = () => import("./brief.weekly");

export const MeetingBriefDrawer = lazy(
  async () => ({ default: (await loadMeetingBrief()).MeetingBriefDrawer }),
  "complete",
  Quiet,
);

export const WeeklyPage = lazy(
  async () => ({ default: (await loadWeeklyPage()).WeeklyPage }),
  "complete",
  Pending,
);

export const WeekStepper = lazy(
  async () => ({ default: (await loadWeekly()).WeekStepper }),
  "complete",
  Quiet,
);
