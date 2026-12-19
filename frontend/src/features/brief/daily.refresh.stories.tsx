// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { dailyDay } from "../../testing/daily.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DailyHead } from "./daily";
import { DailyRefresh } from "./daily.refresh";

// The dateline's refresh: a glyph beside the preparation time on a desktop,
// the worded button on a phone.
const meta: Meta<typeof DailyRefresh> = {
  title: "Shell/Home/Daily edition/Refresh",
  component: DailyRefresh,
  parameters: { layout: "padded" },
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "POST /home/review/refresh": () => new Response(null, { status: 202 }),
    });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  render: () => (
    <DailyHead page="front" firstName="Sam" dials={null} data={dailyDay} />
  ),
};
export default meta;

type Story = StoryObj<typeof DailyRefresh>;

export const Ready: Story = {};

export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
};

export const Dark: Story = { globals: { theme: "dark" } };
