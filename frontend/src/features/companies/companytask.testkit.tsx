// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ComponentProps } from "react";
import { useTaskUpdate } from "../../components/taskwrite";
import { taskWriteKeys } from "../../lib/activitykeys";
import type { Company360 } from "../../lib/company360";
import {
  company,
  company360,
  emptySection,
  scanRoutes,
} from "../../testing/company.fixtures";
import { recordNamesRoutes } from "../../testing/recordnames.testkit";
import { jsonResponse, meRoute } from "../../testing/story-utils";
import type { OpenStep } from "./companytask.groups";
import { CompanyTaskList } from "./companytasklist";

/** The reader every `/me` fixture signs in. */
export const READER = "00000000-0000-4000-8000-000000000001";
export const COLLEAGUE = { id: "u-2", name: "Rep One" };

/** 10:00 in Berlin on the last day of the year. */
export const AS_OF = "2026-12-31T09:00:00Z";

const onDay = (day: string) => ({
  due_at: `${day}T22:59:59Z`,
  due_has_time: false,
  due_intent: { wall_clock: `${day}T23:59:59`, timezone: "Europe/Berlin" },
});

export function openStep(overrides: Partial<OpenStep>): OpenStep {
  return {
    activity_id: "t-late",
    subject: "Send Dana the signed renewal",
    overdue: false,
    assignee_id: READER,
    assignee_name: "Demo Admin",
    version: 3,
    ...overrides,
  };
}

export const LATE = openStep({
  ...onDay("2026-12-15"),
  overdue: true,
  task_type: "reach_out",
  body: "Dana asked for it before their board meets.\n\nBring the binder.",
  linked_contact_id: "p-1",
});
export const TODAY = openStep({
  activity_id: "t-today",
  subject: "Call Dana about the depot slot",
  due_at: "2026-12-31T13:00:00Z",
  due_has_time: true,
  task_type: "meet",
});
export const WEEK = openStep({
  activity_id: "t-week",
  subject: "Prepare the walkthrough brief",
  ...onDay("2027-01-03"),
  task_type: "review",
  linked_deal_id: "d-1",
});
export const LATER = openStep({
  activity_id: "t-later",
  subject: "Check the renewal terms with legal",
  ...onDay("2027-01-24"),
  task_type: "decide",
  assignee_id: COLLEAGUE.id,
  assignee_name: COLLEAGUE.name,
});
export const UNDATED = openStep({
  activity_id: "t-none",
  subject: "Find a second contact",
});

export const EVERY_GROUP = [LATE, TODAY, WEEK, LATER, UNDATED] as const;

export function viewOf(
  steps: readonly OpenStep[],
  page: Partial<NonNullable<Company360["next_steps"]>["page"]> = {},
): Company360 {
  return {
    ...company360,
    as_of: AS_OF,
    next_steps: {
      data: [...steps],
      page: { ...emptySection.page, total: steps.length, ...page },
    },
  };
}

/** What the tab reads besides the view it is handed. */
export function tabRoutes(
  view: Company360 = company360,
  seat: "full" | "read" = "full",
) {
  return {
    "GET /me": meRoute(
      {
        company: ["read", "update"],
        activity: ["read", "create", "update"],
        contact: ["read"],
        deal: ["read"],
      },
      { seat },
    ),
    "GET /signals": () => jsonResponse(emptySection),
    "GET /deal-suggestions": () => jsonResponse(emptySection),
    ...scanRoutes(view),
    ...recordNamesRoutes({
      contact: { "p-1": "Dana Ronkin" },
      deal: { "d-1": "Fleet retrofit 2026" },
    }),
  };
}

/** The list as the tab mounts it, with its write. */
export function TaskTab(
  props: Partial<ComponentProps<typeof CompanyTaskList>>,
) {
  const update = useTaskUpdate(taskWriteKeys("company", company.id));
  const nothing = () => undefined;
  return (
    <CompanyTaskList
      company={company}
      failed={false}
      update={update}
      onOpenTask={nothing}
      onPrepareMeeting={nothing}
      onOpenRecord={nothing}
      onOpenReceipt={nothing}
      onOpenEmail={nothing}
      onPerform={nothing}
      {...props}
    />
  );
}
