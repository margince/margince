// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { Heading } from "./heading";
import { Voice } from "./voice";
import { VoiceBlock } from "./voiceblock";

const meta: Meta<typeof VoiceBlock> = {
  title: "Components/AI and provenance/Voice block",
  component: VoiceBlock,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof VoiceBlock>;

const box = (holder: Element, selector: string) => {
  const found = holder.querySelector(selector);
  if (!found) throw new Error(`no ${selector} drawn`);
  return found.getBoundingClientRect();
};

/** A heading over one bubble, with its source under it. */
export const LabelAndMeta: Story = {
  render: () => (
    <div data-testid="holder" style={{ inlineSize: "24rem" }}>
      <VoiceBlock
        label={
          <Heading size="xxsmall" as="h3">
            Why this is on your list
          </Heading>
        }
        meta="Email · 2 Dec"
      >
        <Voice kind="insight">
          Mareike has not answered the proposal you sent last week.
        </Voice>
      </VoiceBlock>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, 8 from the label to the bubble and 4 to its meta line
    const holder = await within(canvasElement).findByTestId("holder");
    const bubble = box(holder, ".voice-bubble");
    const label = box(holder, ".voice-block > :first-child");
    const meta = box(holder, ".voice-block-meta");
    await expect(bubble.top - label.bottom).toBeCloseTo(8, 1);
    await expect(meta.top - bubble.bottom).toBeCloseTo(4, 1);
  },
};

/** The bubble, then the buyer's own words it rests on. */
export const WithAQuote: Story = {
  render: () => (
    <VoiceBlock meta="Email · 2 Dec">
      <Voice kind="insight">Anna asked for the depot plan twice.</Voice>
      <p>“Could you send me the plan for the second depot?”</p>
    </VoiceBlock>
  ),
};

/** A list, one inline bubble and its meta line in each item. */
export const List: Story = {
  render: () => (
    <div data-testid="holder">
      <VoiceBlock as="ul">
        <VoiceBlock as="li" meta="Due 4 Dec">
          <Voice inline>Ask Northwind for the signed scope</Voice>
        </VoiceBlock>
        <VoiceBlock as="li" meta="Due 9 Dec">
          <Voice inline>Bring the CFO to the next call</Voice>
        </VoiceBlock>
      </VoiceBlock>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, 8 from one item to the next, each bubble as wide as its words
    const holder = await within(canvasElement).findByTestId("holder");
    const [first, second] = [...holder.querySelectorAll("li")].map((item) =>
      item.getBoundingClientRect(),
    );
    await expect((second?.top ?? 0) - (first?.bottom ?? 0)).toBeCloseTo(8, 1);
    await expect(box(holder, ".voice-bubble").width).toBeCloseTo(
      box(holder, ".voice-words").right -
        box(holder, ".voice-bubble").left +
        10,
      0,
    );
  },
};

/** The label before the bubble, on one line of type, in a link. */
export const Beside: Story = {
  render: () => (
    <a href="#deal" data-testid="holder">
      <VoiceBlock as="span" beside label="Northwind">
        <Voice inline>Ask for the signed scope</Voice>
      </VoiceBlock>
    </a>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, 8 from the label to the bubble beside it
    const holder = await within(canvasElement).findByTestId("holder");
    const bubble = box(holder, ".voice-bubble");
    const label = box(holder, ".voice-block > :first-child");
    await expect(bubble.left - label.right).toBeCloseTo(8, 1);
    await expect(label.top).toBeGreaterThan(bubble.top);
    await expect(label.bottom).toBeLessThan(bubble.bottom);
  },
};

/** On a phone the label keeps its line and the long bubble starts under it. */
export const BesideNarrow: Story = {
  render: () => (
    <div style={{ inlineSize: "16rem" }}>
      <VoiceBlock beside label="Northwind" meta="Due 4 Dec">
        <Voice inline>
          Ask Tomas whether Ines has answered the proposal you sent
        </Voice>
      </VoiceBlock>
    </div>
  ),
};

export const LabelAndMetaDark: Story = {
  ...LabelAndMeta,
  globals: { theme: "dark" },
};
