// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useEffect } from "react";
import { expect, userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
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

function QueueFrame({ day }: Readonly<{ day?: HomeDeals }>) {
  useEffect(() => {
    const before = window.location.hash;
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /home/deals": () => jsonResponse(day ?? ONE_TASK),
    });
    window.location.hash = "#/home?queue=1";
    announceAddressChanged();
    return () => {
      window.location.hash = before;
      announceAddressChanged();
    };
    // The stub is installed inside the effect, so a frame that swapped its
    // fixture would otherwise keep serving the first one.
  }, [day]);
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
 * A full day: deals in three states and two tasks, so the queue is a list with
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

/**
 * The same day with the drawer expanded to the window, as remembered. The
 * queue lists every entry and pressing one moves the panel to it.
 */
export const AFullDayExpanded: Story = {
  beforeEach: () => writeStored(STORAGE_KEYS.worklistDrawerWide, "1"),
  render: () => <QueueFrame day={aFullDay()} />,
  play: async () => {
    // browser: the drawer is a portalled dialog, so its queue is read from the document
    const drawer = await within(document.body).findByRole("dialog", {
      name: en["brief.queue.title"],
    });
    const rows = await within(drawer).findAllByRole("button", {
      name: /Quarterly audit/,
    });
    const [row] = rows;
    if (!row) throw new Error("the queue shows no Quarterly audit row");
    await userEvent.click(row);
    await expect(row).toHaveAttribute("aria-current", "true");
  },
};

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
