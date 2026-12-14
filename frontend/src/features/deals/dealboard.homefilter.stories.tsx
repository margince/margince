// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import type { HomeDealRow } from "../../lib/homedeals";
import { dealRow } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import {
  type HomeNarrow,
  HomeNarrowBar,
  HomeNarrowHead,
} from "./dealboard.homefilter";

// The pills above the pipeline board that cut it by Home's row of each deal:
// its state and the kind of its main action. A column with more cards to load
// makes every count a floor, and a cut that holds no card says so.

const meta: Meta = {
  title: "Records/Deals/Pipeline board cuts",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

const call = { kind: "call", label: { verb: "call", object: "Mira" } } as const;
const task = {
  kind: "open_task",
  label: { verb: "open_task" },
  task_id: "t1",
} as const;

const rows: ReadonlyMap<string, HomeDealRow> = new Map(
  [
    dealRow("d1", "act_now", { action: call }),
    dealRow("d2", "act_now", { action: task }),
    dealRow("d3", "suggested", { action: call }),
    dealRow("d4", "review"),
    dealRow("d5", "waiting"),
    dealRow("d6", "waiting"),
  ].map((row) => [row.id, row]),
);

function Bar({
  start,
  floor = false,
}: Readonly<{ start: HomeNarrow; floor?: boolean }>) {
  const [narrow, setNarrow] = useState(start);
  return (
    <HomeNarrowBar
      rows={rows}
      narrow={narrow}
      floor={floor}
      onState={(state) => setNarrow({ ...narrow, state })}
      onNext={(next) => setNarrow({ ...narrow, next })}
    />
  );
}

export const NoCut: Story = {
  render: () => <Bar start={{ state: "", next: "" }} />,
};

export const CutToActNow: Story = {
  render: () => <Bar start={{ state: "act_now", next: "" }} />,
};

export const MoreCardsToLoad: Story = {
  render: () => <Bar start={{ state: "", next: "" }} floor />,
};

// Review deals whose main action is a call: no card on this board is one.
const emptyCut: HomeNarrow = { state: "review", next: "call" };

export const CutHoldsNoCard: Story = {
  render: () => (
    <HomeNarrowHead
      rows={rows}
      board={{
        narrow: emptyCut,
        setState: () => undefined,
        setNext: () => undefined,
        narrowed: true,
        shown: [],
        floor: false,
      }}
    />
  ),
};
