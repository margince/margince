// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { browserZone } from "../../format/timezone";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { ScheduledSendsScreen } from "./scheduledsends";
import { QueueBulkBar } from "./scheduledsends.bulk";

// Ticking rows on the queue and moving them all to one moment.
const meta: Meta = {
  title: "Records/Scheduled messages bulk move",
  component: QueueBulkBar,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const readerZone = browserZone();
const otherZone = readerZone === "Asia/Tokyo" ? "Europe/Berlin" : "Asia/Tokyo";

function inDays(days: number, hour: number): string {
  const at = new Date();
  at.setDate(at.getDate() + days);
  at.setHours(hour, 0, 0, 0);
  return at.toISOString();
}

const LONG_SUBJECT =
  "Revised master services agreement with the updated liability cap, the new data processing annex and the renewal terms";

// Ten waiting messages over three days; one in another zone, one with a long subject.
const ROWS = Array.from({ length: 10 }, (_, n) => ({
  id: `019f7e65-fbf7-7114-b114-${String(300 + n).padStart(12, "0")}`,
  status: "scheduled",
  scheduled_at: inDays(1 + Math.floor(n / 4), 8 + (n % 4) * 2),
  scheduled_tz: n === 5 ? otherZone : readerZone,
  subject: n === 2 ? LONG_SUBJECT : `Renewal follow-up ${n + 1}`,
  body: "Hi, a short note on the renewal.\nBest regards",
  to: ["ceo@acme.example"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
}));

const REFUSED = new Set([ROWS[3]?.id, ROWS[7]?.id]);

/** `lost` is a message whose move gets no answer, and which another screen moves too. */
function stubQueue(lost?: string): void {
  let movedElsewhere = false;
  const rowNow = (row: (typeof ROWS)[number]) =>
    movedElsewhere && row.id === lost
      ? { ...row, scheduled_at: inDays(4, 12), version: row.version + 2 }
      : row;
  const writes = Object.fromEntries(
    ROWS.map((row) => [
      `PATCH /scheduled-sends/${row.id}`,
      (body: unknown) => {
        if (row.id === lost) {
          movedElsewhere = true;
          return new Response(null, { status: 504 });
        }
        return REFUSED.has(row.id)
          ? jsonResponse(
              {
                type: "about:blank",
                title: "Conflict",
                status: 409,
                code: "version_skew",
              },
              409,
            )
          : jsonResponse({
              ...row,
              ...(typeof body === "object" ? body : {}),
              version: row.version + 1,
            });
      },
    ]),
  );
  installFetchStub({
    "GET /scheduled-sends": () => jsonResponse(ROWS.map(rowNow)),
    "GET /connectors": () =>
      jsonResponse({
        data: [{ id: "m1", provider: "gmail", status: "connected" }],
      }),
    ...writes,
  });
}

function Screen() {
  return (
    <StoryProviders>
      <ToastProvider>
        <ScheduledSendsScreen />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
}

async function tick(canvasElement: HTMLElement, count: number) {
  const canvas = within(canvasElement);
  await canvas.findByText(ROWS[0]?.subject ?? "");
  for (const row of ROWS.slice(0, count)) {
    await userEvent.click(
      canvas.getByRole("checkbox", {
        name: en["bulk.selectRow"].replace("{name}", row.subject),
      }),
    );
  }
}

export const RowsTicked: Story = {
  render: () => {
    stubQueue();
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: ticks are local state that no prop reaches
    await tick(canvasElement, 3);
  },
};

export const RowsTickedPhone: Story = {
  ...RowsTicked,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// Two zones among the ticks, so the picker reads the choice in the reader's own.
export const PickerOpen: Story = {
  render: () => {
    stubQueue();
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the picker opens from the bar's Reschedule, which no arg presses
    await tick(canvasElement, 6);
    await userEvent.click(
      within(canvasElement).getByRole("button", {
        name: "Reschedule 6 messages",
      }),
    );
    await within(document.body).findByText(en["sched.bulkZoneMixed"]);
  },
};

async function moveAllTen(canvasElement: HTMLElement) {
  await tick(canvasElement, 1);
  const canvas = within(canvasElement);
  await userEvent.click(
    canvas.getByRole("button", { name: en["bulk.selectAll"] }),
  );
  await userEvent.click(
    canvas.getByRole("button", { name: "Reschedule 10 messages" }),
  );
  await userEvent.click(
    within(document.body).getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
}

export const PartlyRefused: Story = {
  render: () => {
    stubQueue();
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the toast follows a move the server partly refuses, which no arg makes
    await moveAllTen(canvasElement);
    await within(document.body).findByText(/· 2 messages not moved$/);
  },
};

// All three parts of the toast: moved, refused, and one whose answer was lost.
export const PartlyUnconfirmed: Story = {
  render: () => {
    stubQueue(ROWS[5]?.id);
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // state: the toast follows a move whose answer is lost, which no arg makes
    await moveAllTen(canvasElement);
    await within(document.body).findByText(
      /· 2 messages not moved · 1 message not confirmed$/,
    );
  },
};

export const PartlyUnconfirmedPhone: Story = {
  ...PartlyUnconfirmed,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const KeyWalk: Story = {
  render: () => {
    stubQueue();
    return <Screen />;
  },
  play: async ({ canvasElement }) => {
    // browser: keys, the walk crosses days, X ticks, Enter opens the picker and Escape returns to the row
    const canvas = within(canvasElement);
    const rowOf = (index: number) =>
      canvas
        .getByText(ROWS[index]?.subject ?? "")
        .closest<HTMLElement>("li[data-send]");
    await canvas.findByText(ROWS[0]?.subject ?? "");
    rowOf(0)?.focus();
    await userEvent.keyboard("{ArrowDown}{ArrowDown}{ArrowDown}j");
    await expect(rowOf(4)).toHaveFocus();
    await userEvent.keyboard("kx");
    await expect(
      canvas.getByRole("checkbox", {
        name: en["bulk.selectRow"].replace("{name}", ROWS[3]?.subject ?? ""),
      }),
    ).toBeChecked();
    await userEvent.keyboard("{Enter}");
    const panel = await within(document.body).findByRole("dialog", {
      name: `${en["sched.move"]}: ${ROWS[3]?.subject}`,
    });
    await expect(panel.contains(document.activeElement)).toBe(true);
    await userEvent.keyboard("{Escape}");
    await expect(rowOf(3)).toHaveFocus();
  },
};
