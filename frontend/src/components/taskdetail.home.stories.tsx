// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useRef } from "react";
import type { components } from "../api/schema";
import { Voice, VoicePaper } from "../design-system/voice";
import { recordNamesRoutes } from "../testing/recordnames.testkit";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import {
  TaskHomeActions,
  TaskHomeFacts,
  TaskHomeHead,
  type TaskHomeLook,
} from "./taskdetail.home";
import { TaskHomeFold } from "./taskdetail.homefold";
import { useTaskUpdate } from "./taskwrite";
import "./taskactions.css";

// A queue task as Home's drawer reads it: its record, why now over the task's
// words, one filled verb, the facts, then one fold.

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
  title: "Send Alice the renewal terms",
  when: { text: "Due today", urgent: true },
};

function HomeTask({
  task,
  look,
}: Readonly<{ task: typeof TASK; look: TaskHomeLook }>) {
  const update = useTaskUpdate([["tasks"]]);
  const own = useRef<HTMLSpanElement>(null);
  return (
    <div className="work-detail" style={{ maxInlineSize: 520 }}>
      <TaskHomeHead task={task} look={look} />
      <TaskHomeActions
        look={look}
        elsewhere={false}
        task={task}
        canAct
        update={update}
        own={own}
        onLog={() => {}}
      />
      <TaskHomeFacts task={task} look={look} />
      <TaskHomeFold task={task} look={look} openerFor={() => undefined} />
    </div>
  );
}

function frame(task: typeof TASK, look: TaskHomeLook): Story["render"] {
  return () => {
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
        <HomeTask task={task} look={look} />
      </StoryProviders>
    );
  };
}

/** The record heads the pane and the task's words are the bubble. */
export const QueueTask: Story = { render: frame(TASK, LOOK) };

/** Without a record the task heads itself, and what Margince says of it is the bubble. */
export const QueueTaskWithoutARecord: Story = {
  render: frame(
    { ...TASK, links: [] },
    {
      ...LOOK,
      story: <Voice kind="insight">Alice has the draft since Monday.</Voice>,
    },
  ),
};

/** In Home's drawer the task's words are the title, in print, over the story. */
export const PrintedTask: Story = {
  render: (args, context) => (
    <VoicePaper>
      {frame(TASK, {
        ...LOOK,
        print: true,
        story: <Voice kind="insight">Alice has the draft since Monday.</Voice>,
      })?.(args, context)}
    </VoicePaper>
  ),
};

export const QueueTaskDark: Story = {
  ...QueueTask,
  globals: { theme: "dark" },
};
