// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { NotificationBell } from "./notificationbell";
import {
  AGENT_ORIGIN,
  bellStage,
  hoursAgo,
  notice,
  noticesRoute,
  openCentre,
} from "./notifications.storykit";

const meta: Meta<typeof NotificationBell> = {
  title: "Shell/Notification bell",
  component: NotificationBell,
  // The panel is placed against the viewport, as the chrome is: an inset
  // canvas would draw it over the bell it hangs from.
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj<typeof NotificationBell>;

// Nothing waiting, so the bell carries no mark: a "0" is what this is not.
export const Quiet: Story = {
  render: bellStage(
    noticesRoute([
      notice("n1", "An automation could not run", {
        read_at: hoursAgo(1),
      }),
    ]),
  ),
};

export const Waiting: Story = {
  render: bellStage(
    noticesRoute([
      notice("n1", "A lead is past its deadline"),
      notice("n2", "Is boris@customer.example a contact worth keeping?", {
        kind: "approval_pending",
      }),
      notice("n3", "Your mailbox needs signing in to again", {
        kind: "capture_backlog_stalled",
      }),
    ]),
  ),
};

export const WaitingDark: Story = {
  ...Waiting,
  globals: { theme: "dark" },
};

const backlog = Array.from({ length: 134 }, (_, index) =>
  notice(`n${index}`, `Lead ${index + 1} is past its deadline`, {
    created_at: hoursAgo(index),
  }),
);

export const Overflowing: Story = {
  render: bellStage(noticesRoute(backlog)),
  play: async ({ canvasElement }) => {
    // browser: layout, the 99+ disc sits on the glyph's corner inside the strip
    const bell = await within(canvasElement).findByRole("button", {
      name: /134 waiting/,
    });
    const disc = await within(bell).findByText("99+");
    const glyph = bell.querySelector("svg") as SVGElement;
    const strip = canvasElement.querySelector(".topbar") as HTMLElement;
    await expect(disc.getBoundingClientRect().top).toBeGreaterThanOrEqual(
      strip.getBoundingClientRect().top,
    );
    await expect(disc.getBoundingClientRect().left).toBeGreaterThan(
      glyph.getBoundingClientRect().left,
    );
  },
};

export const OverflowingPhone: Story = {
  ...Overflowing,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const mixed = [
  notice("n1", "A draft is ready for you", {
    kind: "buyer_activity",
    target: { type: "deal", id: "22222222-2222-4222-8222-222222222222" },
    body: "Written against the last three replies on this deal.",
    origin: AGENT_ORIGIN,
  }),
  notice("n2", "Background correction stopped: Folding address domains", {
    kind: "data_task_failed",
    created_at: hoursAgo(3),
    body: "It stopped at step fold after 5 failed attempts in a row and will not run again on its own. Open System health to retry it once the cause is fixed.",
    target: { type: "data_task", id: "66666666-6666-4666-8666-666666666666" },
  }),
  notice("n3", "Is boris@customer.example a contact worth keeping?", {
    kind: "approval_pending",
    created_at: hoursAgo(26),
    target: { type: "approval", id: "55555555-5555-4555-8555-555555555555" },
  }),
  notice("n4", "An automation could not run", {
    kind: "automation",
    created_at: hoursAgo(80),
    read_at: hoursAgo(79),
    target: { type: "company", id: "33333333-3333-4333-8333-333333333333" },
  }),
];

// The panel open on a reader with things waiting: Unread first.
export const CentreOpen: Story = {
  render: bellStage(noticesRoute(mixed)),
  play: openCentre,
};

export const CentreOpenDark: Story = {
  ...CentreOpen,
  globals: { theme: "dark" },
};
