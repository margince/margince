// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { Receipt } from "../../lib/handled";
import type { HomeDone } from "../../lib/homedone";
import { StoryProviders } from "../../testing/story-utils";
import { automaticStageReceipt } from "../../testing/worklist.receiptreview.fixtures";
import { DoneLines } from "./daily.done";
import "./daily.css";

const meta: Meta<typeof DoneLines> = {
  title: "Shell/Home/Done lines",
  component: DoneLines,
};
export default meta;
type Story = StoryObj<typeof DoneLines>;

const moved = (n: number, name: string, minutes: number): Receipt => ({
  ...automaticStageReceipt,
  id: `01a00000-0000-7000-8000-00000000050${n}`,
  occurred_at: new Date(Date.UTC(2026, 8, 13, 7, minutes)).toISOString(),
  subject: {
    type: "deal",
    id: `01a00000-0000-7000-8000-00000000060${n}`,
    label: name,
  },
});

const DONE: HomeDone = {
  as_of: "2026-09-13T08:00:00Z",
  since: "2026-09-12T08:00:00Z",
  base_currency: "EUR",
  deals_total: 0,
  truncated: false,
  deals: [],
  other_deal_changes: [
    moved(1, "Fulfilment-Integration Phase 2", 10),
    moved(1, "Fulfilment-Integration Phase 2", 5),
    moved(
      2,
      "Vertriebsinfrastrukturmodernisierungsprojekt Süddeutschland und Österreich",
      0,
    ),
  ],
  maintenance: { count: 0, is_floor: false },
  sources_unavailable: [],
};

export const Lines: Story = {
  render: () => (
    <StoryProviders>
      <div
        className="daily"
        data-testid="column"
        style={{ inlineSize: "22rem" }}
      >
        <DoneLines data={DONE} />
      </div>
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a long deal name ends in an ellipsis inside the bubble
    const column = await within(canvasElement).findByTestId("column");
    const [line] = await within(column).findAllByRole("link");
    const voice = line?.querySelector("[data-voice]");
    if (!(line instanceof HTMLElement) || !(voice instanceof HTMLElement))
      throw new Error("the done line drew no voice");
    await expect(column.scrollWidth).toBeLessThanOrEqual(column.clientWidth);
    await expect(voice.getBoundingClientRect().right).toBeLessThanOrEqual(
      line.getBoundingClientRect().right + 0.5,
    );
  },
};
