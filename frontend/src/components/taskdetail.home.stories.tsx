// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useRef } from "react";
import type { components } from "../api/schema";
import { recordNamesRoutes } from "../testing/recordnames.testkit";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import {
  TaskHomeHead,
  type TaskHomeLook,
  TaskHomeVerbs,
} from "./taskdetail.home";
import { TaskDetailFootnote } from "./taskdetailfoot";
import { useTaskUpdate } from "./taskwrite";
import "./taskactions.css";

// A queue task as Home's drawer reads it. The kind and deadline lead, then
// the step as the queue names it, its records, one filled verb and the footnote.

const meta: Meta = {
  title: "Patterns/Task detail from the queue",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const READER = "00000000-0000-4000-8000-000000000001";

const TASK: components["schemas"]["Activity"] = {
  occurred_precision: "instant",
  offers_email: false,
  id: "task-1",
  kind: "task",
  version: 2,
  subject: "Send Alice the renewal terms",
  occurred_at: "2026-09-08T09:00:00Z",
  due_at: "2027-09-01T13:00:00Z",
  due_has_time: true,
  is_done: false,
  task_type: "reach_out",
  assignee_id: READER,
  links: [
    { entity_type: "contact", entity_id: "c-1" },
    { entity_type: "company", entity_id: "o-1" },
    { entity_type: "deal", entity_id: "d-1" },
  ],
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-09-08T09:00:00Z",
  updated_at: "2026-09-08T09:00:00Z",
};

const LOOK: TaskHomeLook = {
  title: { text: "Send Alice the renewal terms", voice: true },
  when: { text: "Due today", urgent: true },
};

function HomeTask() {
  const update = useTaskUpdate([["tasks"]]);
  const own = useRef<HTMLSpanElement>(null);
  return (
    <div style={{ maxInlineSize: 520, display: "grid", gap: "var(--space-3)" }}>
      <TaskHomeHead task={TASK} look={LOOK} />
      <TaskHomeVerbs
        task={TASK}
        canAct
        update={update}
        own={own}
        onLog={() => {}}
      />
      <TaskDetailFootnote task={TASK} />
    </div>
  );
}

export const QueueTask: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        activity: ["read", "update"],
        contact: ["read"],
        company: ["read"],
        deal: ["read"],
      }),
      ...recordNamesRoutes({
        contact: { "c-1": "Alice Brandt" },
        company: { "o-1": "Brandt Automotive" },
        deal: { "d-1": "Fleet renewal" },
      }),
    });
    return (
      <StoryProviders>
        <HomeTask />
      </StoryProviders>
    );
  },
};

export const QueueTaskDark: Story = {
  ...QueueTask,
  globals: { theme: "dark" },
};
