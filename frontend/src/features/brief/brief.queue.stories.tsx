// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useEffect } from "react";
import type { components } from "../../api/schema";
import type { HomeDeals } from "../../lib/homedeals";
import { announceAddressChanged } from "../../lib/router";
import { removeStored, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { BriefQueue } from "./brief.queue";

const ONE_TASK = homeDeals(
  [],
  [taskRow("t1", "Send the promised rollout comparison")],
);

// A selected task opens in the drawer, which reads the task itself.
function openTask(row: HomeDeals["other_work"][number]) {
  const task: components["schemas"]["Activity"] = {
    id: row.id,
    kind: "task",
    is_done: false,
    writable: true,
    subject: row.title,
    occurred_at: "2026-08-31T07:00:00Z",
    occurred_precision: "instant",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-08-31T07:00:00Z",
    updated_at: "2026-08-31T07:00:00Z",
    offers_email: false,
    version: 1,
  };
  return [`GET /activities/${row.id}`, () => jsonResponse(task)] as const;
}

function QueueFrame({ day }: Readonly<{ day?: HomeDeals }>) {
  // In render, not in an effect: a child's effects run before this frame's, and
  // the drawer asks for GET /me on its first mount.
  installFetchStub({
    "GET /me": meRoute({}),
    "GET /home/deals": () => jsonResponse(day ?? ONE_TASK),
    ...Object.fromEntries((day ?? ONE_TASK).other_work.map(openTask)),
  });
  useEffect(() => {
    const before = window.location.hash;
    window.location.hash = "#/home?queue=1";
    announceAddressChanged();
    return () => {
      window.location.hash = before;
      announceAddressChanged();
    };
  }, []);
  return (
    <StoryProviders>
      <BriefQueue />
    </StoryProviders>
  );
}

const meta: Meta<typeof BriefQueue> = {
  title: "Shell/Home/Work queue",
  component: BriefQueue,
  render: () => <QueueFrame />,
  // The drawer's size is remembered by the browser, so every frame starts from
  // the default unless it says otherwise.
  beforeEach: () => removeStored(STORAGE_KEYS.worklistDrawerWide),
};
export default meta;
type Story = StoryObj<typeof BriefQueue>;
export const Desktop: Story = {};
export const Phone: Story = { tags: ["uat-phone"] };

/**
 * A full day: deals in three states and two tasks. The queue is a list with
 * a selected row and a focus panel beside it. What to check: the tabs carry
 * their counts, the first row is selected, and the panel names its verbs.
 */
export const AFullDay: Story = {
  render: () => <QueueFrame day={aFullDay()} />,
};

/** The same day in dark, where the queue and the panel re-derive. */
export const AFullDayInDark: Story = {
  ...AFullDay,
  globals: { theme: "dark" },
};

/** The same day with the drawer expanded to the window, as remembered. */
export const AFullDayExpanded: Story = {
  beforeEach: () => writeStored(STORAGE_KEYS.worklistDrawerWide, "1"),
  render: () => <QueueFrame day={aFullDay()} />,
};

export const AFullDayOnPhone: Story = { ...AFullDay, tags: ["uat-phone"] };

function aFullDay(): HomeDeals {
  return homeDeals(
    [
      dealRow("a", "act_now", { name: "Pilot rollout" }),
      dealRow("b", "review", { name: "Quarterly audit", rank: 2 }),
      dealRow("c", "suggested", { name: "Framework agreement", rank: 3 }),
    ],
    [
      taskRow("t1", "Send the promised rollout comparison"),
      taskRow("t2", "Prepare the revised comparison sheet"),
    ],
  );
}
