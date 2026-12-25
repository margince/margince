// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { WorkGroup } from "../../design-system/workrow";
import { taskRow } from "../../testing/brief.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WorklistRow } from "./worklist.row";

// The step a queue row offers for its task's type, read from the task and its
// contact as Home's card reads them.

const meta: Meta = {
  title: "Records/Worklist/Row step",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const contactID = "01a00000-0000-7000-8000-000000000017";

export const ReachOut: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }, { roles: ["rep"] }),
      "GET /activities/task-1": () =>
        jsonResponse({
          id: "task-1",
          kind: "task",
          subject: "Send Ines the updated schedule",
          occurred_at: "2026-09-08T09:00:00Z",
          is_done: false,
          task_type: "reach_out",
          links: [{ entity_type: "contact", entity_id: contactID }],
          email_target: { entity_type: "contact", entity_id: contactID },
        }),
      [`GET /contacts/${contactID}`]: () =>
        jsonResponse({
          id: contactID,
          full_name: "Ines Nordwind",
          primary_email: "ines@nordwind.example",
        }),
    });
    return (
      <StoryProviders>
        <WorkGroup heading="Now">
          <WorklistRow
            key="task-1"
            owner=""
            item={{
              ...taskRow("task-1", "Send Ines the updated schedule"),
              task_type: "reach_out",
            }}
          />
        </WorkGroup>
      </StoryProviders>
    );
  },
};
