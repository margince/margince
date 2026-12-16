// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { browserZone } from "../format/timezone";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../testing/story-utils";
import { NotificationBell } from "./notificationbell";
import { noticesRoute, overflowingNotices } from "./notifications.storykit";
import { OutboxButton } from "./outboxbutton";

// The clock beside the bell: what a rep has scheduled and not yet sent.
// Each story is one answer of the queue endpoint, mounted next to the bell.
// The two are read together, and each count ends at its own button's edge.

type Status = "scheduled" | "held" | "sent";

function row(id: string, status: Status) {
  return {
    id,
    status,
    scheduled_at: "2026-09-01T07:00:00Z",
    scheduled_tz: browserZone(),
    subject: `Message ${id}`,
    to: ["ceo@acme.example"],
    version: 1,
    created_at: "2026-08-20T09:00:00Z",
    updated_at: "2026-08-20T09:00:00Z",
  };
}

function story(statuses: Status[], notices: RouteMap = noticesRoute([])) {
  return () => {
    installFetchStub({
      "GET /scheduled-sends": () =>
        jsonResponse(statuses.map((status, i) => row(String(i), status))),
      ...notices,
    });
    return (
      <StoryProviders>
        <div className="topbar">
          <div className="topbar-lead" />
          <div />
          <div className="topbar-trail">
            <OutboxButton />
            <NotificationBell />
          </div>
        </div>
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof OutboxButton> = {
  title: "Shell/Outbox button",
  component: OutboxButton,
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj<typeof OutboxButton>;

// Nothing queued: the clock stays, without a figure, so the way in is still
// there for a rep who wants to look.
export const Empty: Story = { render: story(["sent"]) };

export const Waiting: Story = {
  render: story(["scheduled", "scheduled", "scheduled", "sent"]),
};

// A held message is the one that will not send itself, so the count turns amber.
export const Held: Story = {
  render: story(["scheduled", "scheduled", "held"]),
};

// More than the disc prints, beside a bell that shows "99+" too.
const overflowing = story(
  Array.from({ length: 120 }, (_, i) => (i === 0 ? "held" : "scheduled")),
  noticesRoute(overflowingNotices),
);

async function expectClearOfTheBell(canvasElement: HTMLElement) {
  const strip = within(canvasElement);
  const clock = await strip.findByRole("button", { name: /119 waiting/ });
  const bell = await strip.findByRole("button", { name: /134 waiting/ });
  const disc = (await within(clock).findByText("99+")).getBoundingClientRect();
  const bellDisc = (
    await within(bell).findByText("99+")
  ).getBoundingClientRect();
  const glyph = bell.querySelector("svg")?.getBoundingClientRect();
  if (!glyph) {
    throw new Error("the bell has no glyph");
  }
  await expect(disc.right).toBeLessThanOrEqual(
    clock.getBoundingClientRect().right,
  );
  await expect(disc.right).toBeLessThan(bellDisc.left);
  await expect(disc.right).toBeLessThan(glyph.left);
}

/** A "99+" on the clock ends at its button and stays clear of the bell and its count. */
export const Overflowing: Story = {
  render: overflowing,
  play: async ({ canvasElement }) => {
    // browser: layout, the wide disc grows over the clock and never toward the bell
    await expectClearOfTheBell(canvasElement);
  },
};

/** The same at phone width, where the glyphs stand a --space-1 apart. */
export const OverflowingPhone: Story = {
  name: "Overflowing, phone",
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: overflowing,
  play: async ({ canvasElement }) => {
    // browser: layout, at the phone's narrow gap the wide disc still clears the bell
    await expectClearOfTheBell(canvasElement);
  },
};
