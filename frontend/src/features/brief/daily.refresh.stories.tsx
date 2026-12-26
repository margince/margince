// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { dailyDay } from "../../testing/daily.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DailyHead } from "./daily.head";
import { DailyRefresh } from "./daily.refresh";

// The ear's refresh: a glyph beside the preparation time, on a phone too.
const meta: Meta<typeof DailyRefresh> = {
  title: "Shell/Home/Daily refresh",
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
    <div className="daily">
      <DailyHead tab="front" firstName="Sam" data={dailyDay} />
    </div>
  ),
};
export default meta;

type Story = StoryObj<typeof DailyRefresh>;

export const Ready: Story = {};

export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
};

export const Dark: Story = { globals: { theme: "dark" } };
