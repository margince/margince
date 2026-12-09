// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { LocaleProvider } from "../i18n";
import { ColumnTotals } from "./boardtotals";
import type { BoardMoneyColumn } from "./pipelineboard";

// The money that heads one stage of the deals board, drawn at a column's width.
const meta: Meta<typeof ColumnTotals> = {
  title: "Components/Text and data display/Board column totals",
  component: ColumnTotals,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <div className="board-col-sub" style={{ width: 300 }}>
          <Story />
        </div>
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof ColumnTotals>;

function stage(extra: Partial<BoardMoneyColumn>): BoardMoneyColumn {
  return {
    stage: "proposal",
    label: "Proposal",
    deals: [],
    probabilityPct: 10,
    rawMinor: 106_254_800,
    weightedMinor: 10_625_480,
    currency: "EUR",
    ...extra,
  };
}

// An open stage: what is in it, and the share the reader can expect to win.
export const OpenStage: Story = {
  args: { money: stage({}), label: "Open value" },
};

// Deals left out and converted money, named under the figures.
export const WithNotes: Story = {
  args: {
    label: "Open value",
    money: stage({
      rawMinor: 26_500_000,
      weightedMinor: 7_969_110,
      probabilityPct: 30,
      coverage: {
        partial: true,
        noValue: 0,
        noRate: 6,
        rateCurrencies: ["JPY"],
      },
      asOf: "2026-11-03T08:00:00Z",
    }),
  },
};

// A won stage states what it holds; its bar is full.
export const WonStage: Story = {
  args: {
    label: "Open value",
    money: stage({ closed: "won", count: 3, rawMinor: 13_200_000 }),
  },
};

// A stage with no measured total shows the absent mark and an empty bar.
export const NoTotal: Story = {
  args: {
    label: "Open value",
    money: stage({ rawMinor: null, weightedMinor: null }),
  },
};
