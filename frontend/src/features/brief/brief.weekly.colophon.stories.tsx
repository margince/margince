// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { en } from "../../i18n/en";
import { WEEK_START, wholeWeek } from "../../testing/brief.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WeeklyColophon } from "./brief.weekly.colophon";
import "./brief.css";

// The Weekly's foot: where the edition ends and the Daily goes on. Then when
// the week was frozen, by what rule, and whether Margince wrote into it.
const meta = {
  title: "Shell/Home/Weekly colophon",
  component: WeeklyColophon,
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
    at: wholeWeek.generated_at,
    weekStart: WEEK_START,
    rule: en["brief.weekly.colophon.rule"],
    narrated: true,
  },
} satisfies Meta<typeof WeeklyColophon>;
export default meta;

type Story = StoryObj<typeof meta>;

export const Narrated: Story = {
  play: async ({ canvasElement }) => {
    // state: the imprint names the rule and the summary, and the Daily goes on
    const foot = within(canvasElement);
    await expect(
      foot.getByRole("button", {
        name: new RegExp(`^${en["home.daily.name"]}`),
      }),
    ).toBeVisible();
    await expect(
      foot.getByText(en["brief.weekly.colophon.narrated"]),
    ).toBeVisible();
  },
};
