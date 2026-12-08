// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import { project360 } from "../../testing/projects.fixtures";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ProjectHistory } from "./project360.chronology";

// The project's History as it opens, seeded from the activities the 360 holds.

const VIEW = project360({
  activities: {
    data: [
      {
        id: "a-1",
        kind: "call",
        subject: "Rollout check-in",
        direction: "outbound",
        occurred_at: "2026-08-11T12:00:00Z",
        is_done: true,
        occurred_precision: "instant",
        offers_email: false,
        source: "manual",
        captured_by: "human:u-1",
        created_at: "2026-08-11T12:00:00Z",
        updated_at: "2026-08-11T12:00:00Z",
      },
    ],
    page: { next_cursor: null, has_more: false },
  },
});

const meta: Meta<typeof ProjectHistory> = {
  title: "Records/Project 360/History",
  component: ProjectHistory,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof ProjectHistory>;

export const OneCall: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ project: ["read"], activity: ["read"] }),
      "GET /field-history": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <ProjectHistory view={VIEW} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the row is drawn after the session read answers.
    await within(canvasElement).findByText("Rollout check-in");
  },
};
