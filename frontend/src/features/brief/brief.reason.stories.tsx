// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { taskRow } from "../../testing/brief.fixtures";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { useLeadReason } from "./brief.reason";

function LeadReason({ taskId }: Readonly<{ taskId: string }>) {
  return <>{useLeadReason(taskRow(taskId, "Send the comparison"), true, [])}</>;
}

const said = (text: string, nature: string) => ({
  text,
  nature,
  evidence: [{ entity_type: "activity", entity_id: "task-1" }],
});

// The line under Home's headline: what happened, then what waiting costs.
const meta: Meta<typeof LeadReason> = {
  title: "Shell/Home/Lead reason",
  component: LeadReason,
  parameters: { layout: "padded" },
  args: { taskId: "task-1" },
  decorators: [
    (Story) => {
      stubWithSession(
        {
          "GET /activities/task-1/task-explanation": () =>
            jsonResponse({
              task_id: "task-1",
              generated_at: "2026-11-10T08:00:00Z",
              generated_by: "model",
              sentences: [
                said(
                  "Ines asked for both demos side by side before Thursday.",
                  "fact",
                ),
                said(
                  "Without it, the rollout waits another month.",
                  "assessment",
                ),
                said("Send her the comparison today.", "recommendation"),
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

export const Written: StoryObj<typeof LeadReason> = {};
