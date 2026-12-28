// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { StoryProviders } from "../../testing/story-utils";
import { briefGerman, briefPrepared } from "./fixtures";
import { PlainFacts } from "./plainfacts";
import { sectionOf } from "./sections";

const meta: Meta<typeof PlainFacts> = {
  title: "Records/Record 360/Meeting brief/Plain facts",
  component: PlainFacts,
  parameters: { layout: "padded" },
  args: { onOpenRecord: () => {}, onOpenEmail: () => {} },
  render: (args) => (
    <StoryProviders>
      <div data-testid="holder">
        <PlainFacts {...args} />
      </div>
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof PlainFacts>;

const facts = (
  brief: typeof briefPrepared,
  kind: "deal_state" | "commitments" | "header",
) => sectionOf(brief, kind)?.sentences ?? [];

/** A recorded fact as body text, and the record it rests on under it. */
export const WithSource: Story = {
  args: { sentences: facts(briefPrepared, "deal_state") },
  play: async ({ canvasElement }) => {
    // browser: layout, the source line sits 4 under the sentence
    const holder = await within(canvasElement).findByTestId("holder");
    const fact = holder.querySelector("p")?.getBoundingClientRect();
    const source = holder
      .querySelector(".co-brief-cites")
      ?.getBoundingClientRect();
    await expect((source?.top ?? 0) - (fact?.bottom ?? 0)).toBeCloseTo(4, 1);
  },
};

/** The meeting's own lines, which name no source. */
export const WithoutSources: Story = {
  args: { sentences: facts(briefPrepared, "header"), citations: "none" },
};

/** One description of a record: its lines, then every source once under them. */
export const SourcesCollected: Story = {
  args: {
    sentences: facts(briefPrepared, "deal_state"),
    citations: "collected",
  },
};

/** Long German words stay inside a narrow column. */
export const LongWords: Story = {
  args: { sentences: facts(briefGerman, "commitments") },
  decorators: [
    (Story) => (
      <div style={{ inlineSize: "14rem" }}>
        <Story />
      </div>
    ),
  ],
};
