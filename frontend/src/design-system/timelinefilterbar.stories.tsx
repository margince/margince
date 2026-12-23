// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import type { TimelineFilters } from "./recordtimeline";
import { TimelineFilterBar } from "./timelinefilterbar";

const meta: Meta<typeof TimelineFilterBar> = {
  title: "Components/Forms and input/Timeline filter bar",
  component: TimelineFilterBar,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof TimelineFilterBar>;

/**
 * Live, because the bar's own state is half its behaviour. The search box holds
 * a DRAFT that commits after a short pause, or at once on Enter or blur.
 * A filter reset from outside has to clear that draft. A box still showing the
 * previous record's word would claim a search that is not running.
 *
 * The dates are fixed rather than relative to today, so this frame reads the
 * same whenever it is opened.
 */
function Live(props: Readonly<{ initial: TimelineFilters }>) {
  const [filters, setFilters] = useState<TimelineFilters>(props.initial);
  return <TimelineFilterBar value={filters} onChange={setFilters} />;
}

/** Nothing narrowed: every kind, no words, no bounds. */
export const Unfiltered: Story = { render: () => <Live initial={{}} /> };

/** One kind. The dials are independent, so a kind and a range compose. */
export const ByKind: Story = {
  render: () => <Live initial={{ kind: "email" }} />,
};

/**
 * A search is running, and the bar SAYS what that costs: a text match answers
 * from a content-gated read, so a limited conversation the reader may not open
 * is simply absent from the matches. Silence would present what came back as
 * all there is.
 */
export const SearchingSaysWhatItOmits: Story = {
  render: () => <Live initial={{ q: "renewal" }} />,
};

/** A bounded window, with both ends set. Each input caps the other, so a range
 * cannot be inverted from inside the control. */
export const BoundedRange: Story = {
  render: () => (
    <Live initial={{ after: "2026-01-01", before: "2026-03-31" }} />
  ),
};

/** The switch that also lists the hidden mail the reader may restore. */
export const ShowingHiddenMail: Story = {
  render: () => <Live initial={{ include_hidden: true }} />,
};

/** Everything at once, which is the widest the row gets before it wraps. */
export const FullyNarrowed: Story = {
  render: () => (
    <Live
      initial={{
        kind: "meeting",
        q: "pricing",
        after: "2026-01-01",
        before: "2026-03-31",
      }}
    />
  ),
};

/**
 * The record feed column is about 250px wide on a phone, so From and To cannot
 * share the line and To drops under From. The play fails if a date box clips
 * its own day or the frame scrolls sideways.
 */
export const BoundedRangeInFeedColumn: Story = {
  name: "bounded range, in the feed column",
  render: () => (
    <div style={{ inlineSize: 250 }} data-testid="feed-column">
      <Live initial={{ after: "2026-10-24", before: "2026-10-25" }} />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, both date boxes fit the 250px feed column
    const canvas = within(canvasElement);
    const from = await canvas.findByRole("textbox", { name: "From" });
    const to = await canvas.findByRole("textbox", { name: "To" });
    for (const box of [from, to]) {
      await expect(box.scrollWidth).toBeLessThanOrEqual(box.clientWidth);
    }
    const frame = await canvas.findByTestId("feed-column");
    await expect(frame.scrollWidth).toBeLessThanOrEqual(frame.clientWidth);
  },
};
