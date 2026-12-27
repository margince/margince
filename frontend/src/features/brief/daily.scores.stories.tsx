// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { dealRow, leadRow } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { HomeForecast } from "./home.forecast";
import { useHomeLeadScore } from "./homeleadscore";
import "./daily.css";

const meta: Meta<typeof HomeForecast> = {
  title: "Shell/Home/Daily scores",
  component: HomeForecast,
  decorators: [
    (Story) => (
      <StoryProviders>
        <div className="daily">
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
  args: {
    row: dealRow("pilot", "act_now", {
      name: "Pilot rollout",
      win_probability: 65,
      win_probability_source: "human",
    }),
  },
};
export default meta;
type Story = StoryObj<typeof HomeForecast>;

/** The deal's win chance with its reason beside it, as the drawer shows it. */
export const Deal: Story = {};

/** On a row of the Daily the reason waits behind the ring's tip. */
export const DealOnItsRow: Story = { args: { compact: true } };

function LeadMark() {
  const { mark } = useHomeLeadScore(
    leadRow("l-1", {
      score: 90,
      score_reason: "Asked for prices twice this week.",
    }),
    false,
  );
  return mark;
}
/** A lead's potential, as its card shows it. */
export const Lead: Story = { render: () => <LeadMark /> };
