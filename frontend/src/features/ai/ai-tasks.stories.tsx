// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import { feature, status } from "../../testing/ai-admin.testkit";
import { meFixture } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { AiTasksCard } from "./ai-tasks";

const decisionFirst = {
  ...feature,
  task: "capture_classify",
  display_name: "Classify correspondence",
  decision_first: true,
  decision_candidate: {
    tier: "decide",
    provider: "jev_compatible",
    model: "typesafe/jev-1.13",
    processing: "cloud_provider" as const,
  },
};

const premium = {
  ...feature,
  task: "draft_reply",
  display_name: "Draft a reply to an inbound thread with the account history",
  leading_tier: "premium",
};

const embeddings = {
  ...feature,
  task: "embeddings",
  display_name: "Search and retrieval",
  leading_tier: "embeddings",
  defaults: undefined,
};

function story() {
  return () => {
    installFetchStub({
      "GET /me": () =>
        jsonResponse(
          meFixture({
            allow: {
              ai_diagnostics: ["read"],
              ai_budget: ["read"],
              ai_routing: ["read"],
            },
          }),
        ),
      "GET /ai/status": () =>
        jsonResponse({
          ...status,
          features: [embeddings, premium, decisionFirst, feature],
        }),
      "GET /ai/task-overrides": () => jsonResponse({}),
      "GET /ai/call-stats": () =>
        jsonResponse({ window: "7d", group: "tier", rows: [] }),
      "GET /ai/call-stats/flow": () =>
        jsonResponse({
          task: decisionFirst.task,
          window: "7d",
          total: 0,
          unanswered: 0,
          steps: [],
        }),
      "GET /ai/routing": () =>
        jsonResponse({
          profile: "eu_hosted",
          tiers: { premium: { provider: "gemini", model: "gemini-3.5-flash" } },
          embeddings: { provider: "gemini", model: "gemini-embedding-001" },
        }),
      "GET /ai/health": () =>
        jsonResponse({
          window_hours: 1,
          rungs: [
            {
              tier: "decide",
              healthy: false,
              calls: 6,
              failures: 6,
              median_latency_ms: 430,
              last_sentinel: "decision_error",
            },
          ],
        }),
    });
    return (
      <StoryProviders>
        <AiTasksCard />
      </StoryProviders>
    );
  };
}

const meta = {
  title: "Settings/AI/AI models/AI tasks",
  component: AiTasksCard,
} satisfies Meta<typeof AiTasksCard>;
export default meta;
type Story = StoryObj<typeof meta>;

// One table per tier, in ladder order, each headed by the tier's name.
export const Default: Story = {
  render: story(),
};
export const Dark: Story = { render: story(), globals: { theme: "dark" } };

// A reader who may only look: the task's settings, one sentence, and no Save.
export const ReadOnlySheet: Story = {
  render: story(),
  play: async ({ canvasElement }) => {
    // state: the sheet opens only from a task's row.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: en["aiRouting.openNamed"].replace(
          "{name}",
          en["aiTask.name.capture_classify"],
        ),
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story(),
};
