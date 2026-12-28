// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../api/schema";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TaskHomeFold } from "./taskdetail.homefold";

const TASK: components["schemas"]["Activity"] = {
  occurred_precision: "instant",
  offers_email: false,
  id: "task-1",
  kind: "task",
  version: 2,
  subject: "Send Alice the renewal terms",
  occurred_at: "2026-09-08T09:00:00Z",
  is_done: false,
  task_type: "reach_out",
  links: [],
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-09-08T09:00:00Z",
  updated_at: "2026-09-08T09:00:00Z",
};

const meta: Meta<typeof TaskHomeFold> = {
  title: "Patterns/Task detail fold",
  component: TaskHomeFold,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ activity: ["read"] }) });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
  args: { task: TASK, look: {}, openerFor: () => undefined },
};
export default meta;
type Story = StoryObj<typeof TaskHomeFold>;

/** A colleague typed the task: the fold holds when it was logged. */
export const TypedByAColleague: Story = {};

/** An agent wrote the task, and its note is the source to read. */
export const WrittenByAnAgent: Story = {
  args: {
    task: {
      ...TASK,
      captured_by: "agent:mail-reader",
      body: "Alice asked for the terms before the board meets.",
    },
    look: { reasons: <p className="t-caption">Alice wrote on 7 September.</p> },
  },
};
