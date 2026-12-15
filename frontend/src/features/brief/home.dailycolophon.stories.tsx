// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HomeColophon } from "./home.dailycolophon";
import "./brief.css";

// The Daily's foot: where the edition ends and the Worklist goes on. Then when
// it was printed and read, who wrote it, and a correction for what failed.
const meta = {
  title: "Shell/Home/Daily colophon",
  component: HomeColophon,
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({}) });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: {
    data: homeDeals([dealRow("a", "act_now"), dealRow("b", "review")]),
    read: {
      refreshFailed: false,
      answeredAt: Date.parse("2026-08-31T06:42:00Z"),
    },
  },
} satisfies Meta<typeof HomeColophon>;
export default meta;

type Story = StoryObj<typeof meta>;

export const Printed: Story = {
  play: async ({ canvasElement }) => {
    // state: the edition ends on the way into the work it printed
    await expect(
      within(canvasElement).getByRole("button", { name: /^Work through 2/ }),
    ).toBeVisible();
  },
};

export const RefreshFailed: Story = {
  args: {
    read: {
      refreshFailed: true,
      answeredAt: Date.parse("2026-08-31T06:42:00Z"),
    },
  },
  play: async ({ canvasElement }) => {
    // state: a failed refresh prints a correction under the imprint
    await expect(within(canvasElement).getByText(/Correction/i)).toBeVisible();
  },
};
