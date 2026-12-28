// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { browserZone } from "../../format/timezone";
import { weekStart } from "../../format/weekstart";
import { useLocale, useT } from "../../i18n";
import { en, type MessageKey } from "../../i18n/en";
import { scheduledRoutes } from "../../testing/scheduledsends.answers";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import {
  type QueueTab,
  type ScheduledSend,
  useScheduledHistory,
} from "./scheduledqueue";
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

type TabProps = Readonly<{
  sends: readonly ScheduledSend[];
  view: QueueTab;
  /** What the first row says of a move that did not end in a new time. */
  failed?: Extract<MessageKey, "sched.moveNotMoved" | "sched.moveNotConfirmed">;
}>;

function Tab({ sends, view, failed }: TabProps) {
  const t = useT();
  const { locale } = useLocale();
  const queue = readQueue(sends);
  const history = useScheduledHistory(view === "history");
  const shown = view === "history" ? history.sends : queue[view];
  const picks = useQueueSelection(shown, view, zone);
  const writes = useQueueWrites(sends, zone, () => {});
  const failedMove = failed
    ? {
        id: sends[0]?.id ?? "",
        line: t(failed),
        banner: t(failed),
        unconfirmed: failed === "sched.moveNotConfirmed",
      }
    : undefined;
  return (
    <QueueView
      view={view}
      days={timelineGroups(shown, zone, view, weekStart(locale))}
      next={queue.next}
      now={now}
      readerZone={zone}
      picks={picks}
      writes={{ ...writes, failedMove }}
      checkOf={() => undefined}
      history={history.query}
      onEdit={() => {}}
      onDelete={() => {}}
    />
  );
}

function Mounted({ sends, view, failed }: TabProps) {
  installFetchStub(scheduledRoutes(() => sends));
  return (
    <StoryProviders>
      <ToastProvider>
        <Tab sends={sends} view={view} failed={failed} />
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

/** The move never reached the message, so a second try is safe. */
export const MoveNotMoved: Story = {
  render: () => (
    <Mounted sends={WAITING} view="upcoming" failed="sched.moveNotMoved" />
  ),
};

/** Nobody can say whether the move landed, so the row's own time decides. */
export const MoveNotConfirmed: Story = {
  render: () => (
    <Mounted sends={WAITING} view="upcoming" failed="sched.moveNotConfirmed" />
  ),
};

export const MoveNotConfirmedPhone: Story = {
  ...MoveNotConfirmed,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** Closed messages, read page by page and grouped by week. */
export const History: Story = {
  render: () => (
    <Mounted
      sends={[
        { ...send(5, -1, 9), status: "sent", sent_at: inDays(-1, 9) },
        { ...send(6, -9, 9), status: "cancelled", updated_at: inDays(-9, 9) },
      ]}
      view="history"
    />
  ),
};

export const Empty: Story = {
  render: () => <Mounted sends={[]} view="upcoming" />,
};
