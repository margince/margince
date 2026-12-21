// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { browserZone } from "../../format/timezone";
import { weekStart } from "../../format/weekstart";
import { useLocale } from "../../i18n";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import type { QueueTab, ScheduledSend } from "./scheduledqueue";
import { useQueueSelection } from "./scheduledsends.bulk";
import { QueueView } from "./scheduledsends.view";
import { useQueueWrites } from "./scheduledsends.writes";
import { readQueue, timelineGroups } from "./scheduledtimeline";
import "./scheduledsends.css";

// One tab of the queue: its rows by day, each with its box, under the bulk bar.
const meta: Meta = {
  title: "Records/Scheduled messages tab",
  component: QueueView,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const zone = browserZone();
const now = new Date();

function inDays(days: number, hour: number): string {
  const at = new Date(now);
  at.setDate(at.getDate() + days);
  at.setHours(hour, 0, 0, 0);
  return at.toISOString();
}

const send = (n: number, days: number, hour: number): ScheduledSend => ({
  id: `019f7e65-fbf7-7114-b114-${String(400 + n).padStart(12, "0")}`,
  status: "scheduled",
  scheduled_at: inDays(days, hour),
  scheduled_tz: zone,
  subject: `Follow-up ${n}`,
  to: ["ceo@acme.example"],
  version: 1,
  created_at: inDays(-3, 9),
  updated_at: inDays(-3, 9),
});

const WAITING = [send(1, 1, 9), send(2, 1, 14), send(3, 2, 10)];
const HELD: ScheduledSend[] = [
  { ...send(4, -1, 17), status: "held", held_reason: "consent_withdrawn" },
];

function Tab({
  sends,
  view,
}: Readonly<{ sends: readonly ScheduledSend[]; view: QueueTab }>) {
  const { locale } = useLocale();
  const queue = readQueue(sends);
  const shown = queue[view];
  const picks = useQueueSelection(shown, view, zone);
  const writes = useQueueWrites(zone, () => {});
  return (
    <QueueView
      view={view}
      days={timelineGroups(shown, zone, view, weekStart(locale))}
      next={queue.next}
      now={now}
      readerZone={zone}
      picks={picks}
      writes={writes}
      onEdit={() => {}}
      onDelete={() => {}}
    />
  );
}

function Mounted({
  sends,
  view,
}: Readonly<{ sends: readonly ScheduledSend[]; view: QueueTab }>) {
  installFetchStub({ "GET /scheduled-sends": () => jsonResponse(sends) });
  return (
    <StoryProviders>
      <ToastProvider>
        <Tab sends={sends} view={view} />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
}

const box = (subject: string) =>
  en["bulk.selectRow"].replace("{name}", subject);

export const UpcomingOneTicked: Story = {
  render: () => <Mounted sends={WAITING} view="upcoming" />,
  play: async ({ canvasElement }) => {
    // state: ticks are local state that no prop reaches
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("checkbox", { name: box("Follow-up 2") }),
    );
    await expect(
      canvas.getByRole("checkbox", { name: box("Follow-up 2") }),
    ).toBeChecked();
    await expect(canvas.getByText("1 selected")).toBeVisible();
    await expect(canvasElement.querySelectorAll("li[data-send]")).toHaveLength(
      3,
    );
  },
};

export const NeedsYou: Story = {
  render: () => <Mounted sends={HELD} view="attention" />,
  play: async ({ canvasElement }) => {
    // browser: layout, a held row's box stands in its own 24px column
    const canvas = within(canvasElement);
    await canvas.findByRole("checkbox", { name: box("Follow-up 4") });
    const cell = canvasElement.querySelector(".scheduledsends-pickcell");
    await expect(cell?.getBoundingClientRect().width).toBe(24);
  },
};

export const Empty: Story = {
  render: () => <Mounted sends={[]} view="upcoming" />,
};
