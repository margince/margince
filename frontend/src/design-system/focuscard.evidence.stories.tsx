// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { EvidenceLine } from "./focuscard.evidence";

const meta = {
  title: "Components/Layout and structure/Focus card evidence",
  component: EvidenceLine,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <div style={{ maxWidth: "36rem" }}>
          <Story />
        </div>
      </LocaleProvider>
    ),
  ],
} satisfies Meta<typeof EvidenceLine>;
export default meta;

type Story = StoryObj<typeof meta>;

const noop = () => undefined;

/** A quoted message: its byline opens it, its words follow under the rule. */
export const Quoted: Story = {
  args: {
    evidence: {
      head: "Email · From Dana Reyes · 2 Dec",
      quote: "We need a quote for 40 vehicles before the board meets.",
      onOpen: noop,
    },
  },
};

/** A byline with no words stands alone, with no rule beside it. */
export const BylineOnly: Story = {
  args: { evidence: { head: "Meeting · Demo Admin · 18 Nov" } },
};

/** Margince's own note, in a rule's words: the badge names it and is neutral. */
export const ByMargince: Story = {
  args: {
    evidence: {
      head: "Note · 25 Nov",
      quote: "Budget is frozen until the new fiscal year.",
      byMargince: true,
      writtenBy: "deterministic",
    },
  },
};

/** The same note where a model wrote the words: the badge is violet. */
export const ByModel: Story = {
  args: { evidence: { ...ByMargince.args.evidence, writtenBy: "model" } },
};

/** Long words hold at two lines until Show more opens them. */
export const LongQuoteClamps: Story = {
  args: {
    evidence: {
      head: "Email · From Dana Reyes · 2 Dec",
      quote:
        "Thanks for the walkthrough on Tuesday. Before we go further we need the rollout plan for all three warehouses, the price for the second year, and a reference customer in food logistics we could call this month. Legal also asks for the data processing terms.",
      onOpen: noop,
    },
  },
  play: async ({ canvasElement }) => {
    // state: the quote opened, which only Show more opens
    const canvas = within(canvasElement);
    const more = await canvas.findByRole("button", { name: "Show more" });
    await userEvent.click(more);
    await expect(more).toHaveAttribute("aria-expanded", "true");
  },
};

/** Show less folds the words back; the clamp and its ellipsis return only once
 *  the fold has landed. */
export const LongQuoteFoldsBack: Story = {
  args: LongQuoteClamps.args,
  play: async ({ canvasElement }) => {
    // browser: layout, the clamp returns once the fold has landed
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "Show more" }),
    );
    await userEvent.click(canvas.getByRole("button", { name: "Show less" }));
    await waitFor(() =>
      expect(canvasElement.querySelector(".clamped-text")).toHaveAttribute(
        "data-clamped",
      ),
    );
    await expect(
      canvas.getByRole("button", { name: "Show more" }),
    ).toHaveAttribute("aria-expanded", "false");
  },
};
