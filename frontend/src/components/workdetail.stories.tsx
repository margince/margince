// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Button } from "../design-system/atoms";
import { StoryProviders } from "../testing/story-utils";
import { DealSay } from "./dealsay";
import {
  DealAmountMark,
  WorkDetailDue,
  WorkDetailFacts,
  WorkDetailFold,
  WorkDetailHead,
  WorkDetailNow,
  WorkDetailVerbs,
} from "./workdetail";

// The parts of a piece of work beside its list, in the one order every pane keeps.

const meta: Meta = {
  title: "Patterns/Work detail",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div className="work-detail" style={{ maxInlineSize: 520 }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

const AMOUNT = { amount_minor: 5_080_000, currency: "EUR" };

const whole =
  (late: boolean): Story["render"] =>
  () => (
    <>
      <WorkDetailHead
        above="Kessler Maschinenbau"
        title="Pilot rollout"
        mark={<DealAmountMark amount={AMOUNT} />}
      />
      <DealSay
        words={{ said: "Send the revised scope", step: true }}
        label={
          <WorkDetailDue
            due={
              late
                ? { text: "Your follow-up: 21 Dec · 4 days late", late }
                : { text: "Your follow-up: 28 Dec", late }
            }
          />
        }
      />
      <WorkDetailVerbs>
        <Button variant="primary">Open task</Button>
        <Button>Snooze</Button>
      </WorkDetailVerbs>
      <WorkDetailFacts>The facts of the record</WorkDetailFacts>
      <WorkDetailFold>What the work rests on</WorkDetailFold>
    </>
  );

export const Whole: Story = { render: whole(false) };

export const Late: Story = { render: whole(true) };

export const LateDark: Story = { ...Late, globals: { theme: "dark" } };

/** A record with no company over it and no figure beside it. */
export const HeadAlone: Story = {
  render: () => <WorkDetailHead title="Ana Kessler" />,
};

/** An amount with no currency is no amount. */
export const HeadWithoutAmount: Story = {
  render: () => (
    <WorkDetailHead
      title="Pilot rollout"
      mark={<DealAmountMark amount={{ amount_minor: 5_080_000 }} />}
    />
  ),
};

/** The facts of a row that has no sentence of its own. */
export const WhyNow: Story = {
  render: () => (
    <WorkDetailNow
      late
      facts={["waiting for 3 days", "a colleague is on the thread"]}
    />
  ),
};
