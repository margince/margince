// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Heading } from "../../design-system/heading";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { TaskExplanationSections } from "./taskexplanation";

const said = (text: string, nature: string) => ({
  text,
  nature,
  evidence: [{ entity_type: "activity", entity_id: "task-1" }],
});

// One task's reason in the three sections its details draw.
const meta: Meta<typeof TaskExplanationSections> = {
  title: "Records/Worklist/Task explanation",
  component: TaskExplanationSections,
  parameters: { layout: "padded" },
  args: {
    taskId: "task-1",
    section: (heading, children) => (
      <section>
        <Heading size="small" as="h3">
          {heading}
        </Heading>
        {children}
      </section>
    ),
  },
  decorators: [
    (Story, { parameters }) => {
      stubWithSession(
        {
          "GET /activities/task-1/task-explanation": () =>
            jsonResponse({
              task_id: "task-1",
              generated_at: "2026-11-10T08:00:00Z",
              generated_by: parameters.writer ?? "model",
              sentences: [
                said(
                  "Alice Müller asked for the signed order on 8 November.",
                  "fact",
                ),
                said("Her budget closes on Friday.", "assessment"),
                said("Send her the order today.", "recommendation"),
              ],
            }),
        },
        { activity: ["read"] },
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

export const Written: StoryObj<typeof TaskExplanationSections> = {};

/** A rule put the sentences together: plain lines, and no violet. */
export const ByRule: StoryObj<typeof TaskExplanationSections> = {
  parameters: { writer: "deterministic" },
};
