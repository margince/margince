// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import type { WorklistItem } from "./worklist.queries";
import { BatchMembers, RowReasons, TaskWhyFolded } from "./worklist.why";

// What the server wrote about the task, each part citing the task itself.
const EXPLANATION = {
  task_id: "task-1",
  generated_at: "2026-11-10T08:00:00Z",
  generated_by: "model",
  sentences: [
    {
      text: "Last contact from Alice Müller was on 8 November, and the task is due today.",
      nature: "fact",
      evidence: [{ entity_type: "activity", entity_id: "task-1" }],
    },
    {
      text: "The task with Alice Müller stays undone.",
      nature: "assessment",
      evidence: [{ entity_type: "activity", entity_id: "task-1" }],
    },
    {
      text: "Finish the task with Alice Müller and mark it done.",
      nature: "recommendation",
      evidence: [{ entity_type: "activity", entity_id: "task-1" }],
    },
  ],
};

// The reasons in a row's details: what happened, why now, what the row asks.
const meta: Meta<typeof RowReasons> = {
  title: "Records/Worklist/Why",
  component: RowReasons,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      stubWithSession(
        {
          "GET /activities/task-1/task-explanation": () =>
            jsonResponse(EXPLANATION),
        },
        { activity: ["read", "update"] },
      );
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof RowReasons>;

const ALICE = {
  id: "0198c4f1-2b6a-7c3d-9e0f-00000000a11c",
  label: "Alice Müller",
  touch: {
    last_inbound_at: "2026-11-08T09:52:00Z",
    last_inbound_precision: "instant" as const,
    last_outbound_at: "2026-10-29T09:52:00Z",
    last_outbound_precision: "instant" as const,
  },
};

// Two facts, and two reasons that only rank the row against the queue.
const TASK: WorklistItem = row({
  id: "task-1",
  level: 2,
  due_at: "2026-11-10T16:00:00Z",
  because: [
    { kind: "due_today" },
    { kind: "material" },
    { kind: "unassigned" },
    { kind: "routine" },
  ],
  contact: ALICE,
});

/** The due day is told once; the rank comparisons are left out. */
export const Task: Story = {
  args: { item: TASK },
  render: ({ item }) => <TaskWhyFolded item={item} factsOnly={false} />,
};

export const TaskDark: Story = {
  ...Task,
  globals: { theme: "dark" },
};

/** A customer who wrote, by name and day, and who keeps waiting. */
export const CustomerWaiting: Story = {
  args: {
    item: row({
      id: "wait-1",
      source: "customer_waiting",
      category: "customer_waiting",
      level: 1,
      consequence: "buyer_waits",
      occurred_at: "2026-11-07T08:15:00Z",
      because: [
        { kind: "buyer_wrote_last" },
        { kind: "waiting_days", value: { kind: "days", days: 3 } },
      ],
      contact: ALICE,
    }),
  },
};

/** A deal drifting: its figures, and the deal named in what waiting costs. */
export const DealAtRisk: Story = {
  args: {
    item: row({
      id: "deal-1",
      source: "deal_at_risk",
      category: "deals_at_risk",
      level: 3,
      consequence: "deal_drifts",
      subject: {
        type: "deal",
        id: "0198c4f1-2b6a-7c3d-9e0f-0000000dea11",
        label: "Depot rollout",
      },
      deal: {
        amount_minor: 5_800_000,
        currency: "EUR",
        expected_close_date: "2026-12-15",
      },
      because: [
        { kind: "quiet_days", value: { kind: "days", days: 18 } },
        { kind: "no_next_step" },
      ],
    }),
  },
};

/** A stopped automation, named, with the engine's reason as its detail. */
export const AutomationStopped: Story = {
  args: {
    item: row({
      id: "run-1",
      source: "automation_run",
      category: "system",
      level: 2,
      consequence: "you_believe_it_happened",
      occurred_at: "2026-11-09T06:00:00Z",
      cause_label: "Welcome sequence",
      detail: "The mailbox it sends from is disconnected.",
      because: [{ kind: "repeated_failure" }],
    }),
  },
};

/** Only rank comparisons and no facts: no list, and the ask still stands. */
export const OnlyRanked: Story = {
  args: {
    item: row({
      source: "dedupe_candidate",
      category: "decisions",
      consequence: "data_drifts",
      because: [{ kind: "material" }, { kind: "routine" }],
    }),
  },
};

/** A request reminder Margince cannot check says why, and names our reply. */
export const RequestNotChecked: Story = {
  ...Task,
  args: {
    item: {
      ...TASK,
      request_check: {
        state: "text_not_checked",
        our_last_reply: {
          activity_id: "reply-1",
          occurred_at: "2026-09-05T10:00:00Z",
          occurred_precision: "day",
        },
      },
    },
  },
};

/** A folded group names a few members, how many more it holds, and one Review button. */
export const FoldedGroup: Story = {
  render: ({ item }) => <BatchMembers item={item} />,
  args: {
    item: row({
      id: "domain_questions",
      source: "batch",
      category: "decisions",
      level: 6,
      consequence: "data_drifts",
      because: [{ kind: "routine" }],
      actions: [],
      batch: {
        key: "domain_questions",
        count: 24,
        sample: ["a.example", "b.example", "c.example"],
      },
    }),
  },
};

export const HiddenMembers: Story = {
  render: ({ item }) => <BatchMembers item={item} />,
  args: {
    item: row({
      id: "duplicates",
      source: "batch",
      category: "decisions",
      level: 6,
      consequence: "data_drifts",
      because: [{ kind: "routine" }],
      actions: [],
      batch: {
        key: "duplicates",
        count: 24,
        sample: [],
      },
    }),
  },
};
