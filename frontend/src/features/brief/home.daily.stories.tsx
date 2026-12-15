// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { HomeDeals } from "../../lib/homedeals";
import {
  dealRow,
  homeDeals,
  leadRow,
  taskRow,
  withLeads,
} from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HomeDaily } from "./home.daily";
import "./brief.css";
import "./home.css";

// The columns of The Margince Daily. The head of the queue stands as stories in
// the centre, the rest is briefed at the sides, and an empty section is left off.
const meta: Meta = {
  title: "Shell/Home/Daily",
  parameters: { layout: "fullscreen" },
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({}) });
  },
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

const answered = { pending: false, refreshFailed: false, onRetry: () => {} };

function Daily({ data }: Readonly<{ data: HomeDeals | undefined }>) {
  return (
    <HomeDaily
      data={data}
      read={data ? answered : { ...answered, pending: true }}
      idle={false}
      onOpenActivity={() => {}}
    />
  );
}

const busy = withLeads(
  homeDeals(
    [
      dealRow("a", "act_now", { name: "Pilot rollout" }),
      dealRow("b", "review", { name: "Quarterly audit", rank: 2 }),
      dealRow("c", "act_now", { name: "Fleet renewal", rank: 3 }),
      dealRow("d", "review", { name: "Warehouse scanners", rank: 4 }),
      dealRow("e", "act_now", { name: "Support contract", rank: 5 }),
      dealRow("w", "waiting", { name: "Framework agreement", rank: 6 }),
      dealRow("s", "scheduled", { name: "Site visit", rank: 7 }),
    ],
    [taskRow("t1", "Send the signed order form")],
  ),
  [leadRow("l1", { name: "Jonas Keller", company: "Keller Logistik" })],
);

export const Busy: Story = {
  render: () => <Daily data={busy} />,
  play: async ({ canvasElement }) => {
    // state: a busy day leads the front page with its first deal's story
    const stories = within(canvasElement).getByRole("region", {
      name: "Front page",
    });
    await expect(
      within(stories).getByRole("heading", { level: 3, name: "Pilot rollout" }),
    ).toBeVisible();
  },
};

export const Loading: Story = {
  render: () => <Daily data={undefined} />,
};

export const NothingPlanned: Story = {
  render: () => <Daily data={homeDeals()} />,
};
