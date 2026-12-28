// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { DealSay } from "./dealsay";

const meta: Meta<typeof DealSay> = {
  title: "Patterns/Deal sentence",
  component: DealSay,
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof DealSay>;

const said = "The buyer asked to wait until the January budget round.";
const quote = "“We will reply after the procurement meeting next week.”";

export const Said: Story = { args: { words: { said } } };

/** The buyer's own words are no reading of Margince's, so they take no bubble. */
export const Quoted: Story = { args: { words: { quote } } };

export const SaidAndQuoted: Story = { args: { words: { said, quote } } };

export const InARow: Story = { args: { words: { said, quote }, inline: true } };

/** The passage a sentence rests on, small and muted under it. */
export const InARowWithAQuietQuote: Story = {
  args: { words: { said, quote }, inline: true, quietQuote: true },
};

export const InARowWithItsSource: Story = {
  args: {
    words: { said: "Send the revised scope", step: true },
    inline: true,
    meta: "Task created 21 Dec",
  },
};

export const Step: Story = {
  args: { words: { said: "Send the revised scope", step: true } },
};

/** Nothing is recorded, so nobody speaks. */
export const NothingRecorded: Story = {
  args: { words: { plain: "No next step recorded." }, inline: true },
};
