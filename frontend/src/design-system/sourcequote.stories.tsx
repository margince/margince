// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { SourceQuote } from "./sourcequote";

const meta: Meta<typeof SourceQuote> = {
  title: "Components/AI and provenance/Source quote",
  component: SourceQuote,
  parameters: { layout: "padded" },
  args: {
    value: "HydraCore 400 valve block",
    snippet: "HydraCore 400 valve block, tested to 400 bar",
  },
};
export default meta;
type Story = StoryObj<typeof SourceQuote>;

export const InAReceipt: Story = {};
export const BesideAValueToJudge: Story = { args: { quiet: true } };
export const LongWord: Story = {
  args: {
    snippet: `Address ${"longsegment".repeat(12)}`,
  },
};
/** The words add nothing to the value, so nothing is drawn. */
export const RepeatsTheValue: Story = {
  args: { snippet: "HydraCore 400 valve block" },
};
