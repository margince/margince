// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, fn, waitFor, within } from "storybook/test";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import {
  type DayLineProps,
  type DayMark,
  StandingTimeline,
} from "./standingtimeline";

const meta = {
  title: "Components/Text and data display/Standing timeline day",
  component: StandingTimeline,
  args: {
    scale: "day",
    label: "Your day",
    day: "2026-12-15",
    now: Date.parse("2026-12-15T10:40:00Z"),
    record: UTC_ZONE,
    items: [],
  },
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <div style={{ maxWidth: "52rem" }}>
          <Story />
        </div>
      </LocaleProvider>
    ),
  ],
} satisfies Meta<DayLineProps>;
export default meta;

type Story = StoryObj<typeof meta>;

const at = (time: string) => `2026-12-15T${time}:00Z`;

const task = (
  key: string,
  title: string,
  over: Partial<DayMark> = {},
): DayMark => ({
  key,
  at: at("12:00"),
  precision: "instant",
  kind: "task",
  side: "ours",
  what: "Task",
  title,
  when: "Today",
  action: "Open task",
  onOpen: fn(),
  ...over,
});

const meeting = (key: string, title: string, time: string): DayMark => ({
  key,
  at: at(time),
  precision: "instant",
  kind: "meeting",
  side: "theirs",
  what: "Meeting",
  title,
  detail: "Video call",
  when: time,
  needsPrep: true,
  action: "Open brief",
  onOpen: fn(),
});

const busy: DayMark[] = [
  meeting("m1", "Airwallex renewal review", "13:00"),
  meeting("m2", "Brandt Automotive scope call", "16:15"),
  task("t1", "Call Fleetwise back", {
    at: at("09:30"),
    kind: "call",
    what: "Call",
    when: "09:30",
    action: "Call",
  }),
  task("t2", "Send the revised offer to Nordlicht", {
    at: at("11:30"),
    kind: "email",
    what: "Email",
    when: "11:30",
    action: "Write email",
  }),
  task("t3", "Follow up with Kestrel Labs", { at: at("14:30"), when: "14:30" }),
  task("t4", "Price the Orbis add-on", { at: at("17:30"), when: "17:30" }),
  task("l1", "Reply to Halden Group", {
    late: true,
    at: "2026-12-12",
    precision: "day",
    when: "Due 12 Dec",
  }),
  task("l2", "Call Veritas back", {
    late: true,
    at: "2026-12-14T15:00:00Z",
    kind: "call",
    what: "Call",
    when: "Yesterday, 15:00",
    action: "Call",
  }),
  task("l3", "Juniper lead: reply deadline", {
    late: true,
    side: "theirs",
    at: at("09:00"),
    kind: "email",
    what: "Reply due",
    when: "09:00",
    action: "Open lead",
  }),
  task("a1", "Log notes from the Quanta visit", {
    at: "2026-12-15",
    precision: "day",
  }),
  task("a2", "Check the signed NDA from Pellucid", {
    at: "2026-12-15",
    precision: "day",
  }),
  task("a3", "Arcadia asked for a decision today", {
    at: "2026-12-15",
    precision: "day",
    side: "theirs",
    kind: "signal",
    what: "Asked for",
    action: "Open deal",
  }),
  task("a4", "Send the onboarding plan to Lumen", {
    at: "2026-12-15",
    precision: "day",
    kind: "email",
    what: "Email",
    action: "Write email",
  }),
];

export const Busy: Story = {
  args: { items: busy },
  play: async ({ canvasElement }) => {
    // browser: layout, the 13:00 and 16:15 meetings keep chips of their own
    const canvas = within(canvasElement);
    const one = canvas.getByRole("button", { name: /Meeting, 13:00/ });
    const four = canvas.getByRole("button", { name: /Meeting, 16:15/ });
    await expect(one).not.toBe(four);
    await expect(one).toHaveAttribute("data-prep");
    await waitFor(() =>
      expect(canvas.getByRole("button", { name: "Late · 3" })).toBeVisible(),
    );
    await waitFor(() =>
      expect(
        canvas.getByRole("button", { name: "Any time · 4" }),
      ).toBeVisible(),
    );
  },
};

export const Quiet: Story = {
  args: {
    items: [
      { ...meeting("m", "Pellucid check-in", "15:00"), needsPrep: false },
      task("t", "Send the Nordlicht contract", {
        at: at("11:00"),
        when: "11:00",
      }),
    ],
  },
};

export const Empty: Story = {
  args: { items: [], empty: "Nothing planned for today." },
};

export const Pending: Story = {
  args: { items: [], pending: true },
  play: async ({ canvasElement }) => {
    // browser: resolved-value, the placeholder's stage is the plan's 132px
    const line = within(canvasElement).getByRole("group", { name: "Your day" });
    await expect(line).toHaveAttribute("aria-busy", "true");
    const stage = line.querySelector(".standing-timeline-stage");
    await expect(stage?.getBoundingClientRect().height).toBe(132);
  },
};

export const Crowded: Story = {
  args: {
    items: [
      ...["10:00", "10:05", "10:10", "10:20", "10:35"].map((time, index) =>
        task(`c${index}`, `Follow-up ${index + 1}`, {
          at: at(time),
          when: time,
        }),
      ),
      ...["10:15", "10:20", "11:50", "12:00"].map((time, index) =>
        meeting(`d${index}`, `Buyer call ${index + 1}`, time),
      ),
      task("e", "Price the Orbis add-on", { at: at("15:00"), when: "15:00" }),
    ],
  },
  play: async ({ canvasElement }) => {
    // browser: layout, items closer than a press target share one chip
    const canvas = within(canvasElement);
    await waitFor(() =>
      expect(
        canvas.getAllByRole("button", { name: /^\d entries, 10:00 to / })[0],
      ).toBeVisible(),
    );
  },
};

export const Phone: Story = {
  args: { items: busy },
  decorators: [
    (Story) => (
      <div style={{ padding: "var(--padCard)" }}>
        <Story />
      </div>
    ),
  ],
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, the edge groups stay on and nothing scrolls sideways
    const canvas = within(canvasElement);
    await waitFor(() =>
      expect(canvas.getByRole("button", { name: "Late · 3" })).toBeVisible(),
    );
    await waitFor(() =>
      expect(canvas.getByRole("button", { name: "Later · 1" })).toBeVisible(),
    );
    await waitFor(() =>
      expect(
        canvas.getByRole("button", { name: "Any time · 4" }),
      ).toBeVisible(),
    );
    await expect(canvasElement.scrollWidth <= canvasElement.clientWidth).toBe(
      true,
    );
  },
};

export const DarkMode: Story = {
  args: { items: busy },
  globals: { theme: "dark" },
};

export const ReducedMotion: Story = {
  args: { items: busy },
  beforeEach: () => {
    const real = window.matchMedia;
    window.matchMedia = (query: string) =>
      real.call(
        window,
        query.includes("prefers-reduced-motion") ? "not all" : query,
      );
    return () => {
      window.matchMedia = real;
    };
  },
  play: async ({ canvasElement }) => {
    // browser: resolved-value, with motion turned down the build starts no animation
    const line = within(canvasElement).getByRole("group", { name: "Your day" });
    await expect(line.getAnimations({ subtree: true })).toHaveLength(0);
  },
};
