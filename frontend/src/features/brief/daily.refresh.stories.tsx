// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ComponentProps } from "react";
import { dailyDay } from "../../testing/daily.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { BriefDials } from "./brief.dials";
import { DailyHead } from "./daily";
import { DailyRefresh } from "./daily.refresh";

// The masthead with the dateline's refresh. A desktop draws a glyph beside the
// preparation time; a phone makes the time itself the press.
const masthead = (
  head: Pick<ComponentProps<typeof DailyHead>, "page" | "data" | "weekly">,
) => (
  <div className="daily">
    <DailyHead
      firstName="Sam"
      dials={
        <BriefDials
          address={{ view: head.weekly ? "weekly" : "morning" }}
          onChange={() => {}}
        />
      }
      {...head}
    />
  </div>
);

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
  render: () => masthead({ page: "front", data: dailyDay }),
};
export default meta;

type Story = StoryObj<typeof DailyRefresh>;

export const Ready: Story = {};

export const Phone: Story = {
  globals: { viewport: { value: "phone" } },
};

export const PhoneDark: Story = {
  globals: { viewport: { value: "phone" }, theme: "dark" },
};

/** A section page: the date folds away, and the rows above it stay put. */
export const PhoneSection: Story = {
  ...Phone,
  render: () => masthead({ page: "deals", data: dailyDay }),
};

export const PhoneWeekly: Story = {
  ...Phone,
  render: () => masthead({ page: "front", weekly: true }),
};

/** The first review waits for its slot: too long for the date's line. */
export const PhoneOnHold: Story = {
  ...Phone,
  render: () =>
    masthead({
      page: "front",
      data: {
        ...dailyDay,
        review: {
          coverage: "pending",
          next_review: "2099-12-17T14:30:00Z",
          decisions: [],
        },
      },
    }),
};

export const Dark: Story = { globals: { theme: "dark" } };
