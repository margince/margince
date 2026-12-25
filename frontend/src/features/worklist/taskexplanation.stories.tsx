// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { TaskStory } from "./taskexplanation";
import "./worklist.why.css";

const said = (text: string, nature: string) => ({
  text,
  nature,
  evidence: [{ entity_type: "activity", entity_id: "task-1" }],
});

// What the explanation says first: the source's fact and the next step.
const meta: Meta<typeof TaskStory> = {
  title: "Records/Worklist/Task explanation",
  component: TaskStory,
  parameters: { layout: "padded" },
  args: {
    taskId: "task-1",
    factsOnly: false,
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
          <div className="worklist-why">
            <Story />
          </div>
        </StoryProviders>
      );
    },
  ],
};
export default meta;

export const Written: StoryObj<typeof TaskStory> = {};
