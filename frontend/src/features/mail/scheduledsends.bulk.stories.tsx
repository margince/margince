// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { takesPress } from "../../design-system/pressable";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { browserZone } from "../../format/timezone";
import { translate, translatePlural } from "../../i18n";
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

const noWait = () => Promise.resolve();

/**
 * The next read holds what each write left, as the server's own list does.
 * `lost` is a message whose move gets no answer, and which another screen moves.
 */
function stubQueue(
  answered: () => Promise<void> = noWait,
  lost?: string,
): void {
  let rows = ROWS;
  const keep = (kept: (typeof ROWS)[number]) => {
    rows = rows.map((each) => (each.id === kept.id ? kept : each));
  };
  const writes = Object.fromEntries(
    ROWS.map((row) => [
      `PATCH /scheduled-sends/${row.id}`,
      async (body: unknown) => {
        await answered();
        if (REFUSED.has(row.id)) {
          return jsonResponse(
            {
              type: "about:blank",
              title: "Conflict",
              status: 409,
              code: "version_skew",
            },
            409,
          );
        }
        if (row.id === lost) {
          keep({
            ...row,
            scheduled_at: inDays(4, 12),
            version: row.version + 2,
          });
          return new Response(null, { status: 504 });
        }
        const moved = {
          ...row,
          ...(typeof body === "object" ? body : {}),
          version: row.version + 1,
        };
        keep(moved);
        return jsonResponse(moved);
      },
    ]),
  );
  installFetchStub({
    "GET /scheduled-sends": () => jsonResponse(rows),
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

const bulkName = (count: number) =>
  translatePlural("en", "sched.bulkMoveFor", count, {
    count: formatNumber(count, "en"),
  });

const rowName = (index: number) =>
  translate("en", "sched.moveFor", { subject: ROWS[index]?.subject ?? "" });

const boxName = (row?: { subject: string }) =>
  translate("en", "bulk.selectRow", { name: row?.subject ?? "" });

async function tick(canvasElement: HTMLElement, count: number) {
  const canvas = within(canvasElement);
  await canvas.findByText(ROWS[0]?.subject ?? "");
  for (const row of ROWS.slice(0, count)) {
    await userEvent.click(canvas.getByRole("checkbox", { name: boxName(row) }));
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
      within(canvasElement).getByRole("button", { name: bulkName(6) }),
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
  await userEvent.click(canvas.getByRole("button", { name: bulkName(10) }));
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
    stubQueue(noWait, ROWS[5]?.id);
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
      canvas.getByRole("checkbox", { name: boxName(ROWS[3]) }),
    ).toBeChecked();
    await userEvent.keyboard("{Enter}");
    const panel = await within(document.body).findByRole("dialog", {
      name: rowName(3),
    });
    await expect(panel.contains(document.activeElement)).toBe(true);
    await userEvent.keyboard("{Escape}");
    await expect(rowOf(3)).toHaveFocus();
  },
};

/** Writes that stay out until the play lets them go, once `free` have answered. */
function heldWrites(free = 0) {
  let release = () => {};
  let answer = noWait();
  return {
    render: () => {
      answer = new Promise((resolve) => {
        release = resolve;
      });
      let answered = 0;
      stubQueue(() => {
        answered += 1;
        return answered > free ? answer : noWait();
      });
      return <Screen />;
    },
    release: () => release(),
  };
}

const tomorrow = () =>
  within(document.body).findByRole("button", {
    name: new RegExp(`^${en["compose.scheduleTomorrow"]}`),
  });

/** Enter opens the picker on its first preset, and Enter again saves that one. */
async function pressSave(canvasElement: HTMLElement, name: string) {
  const trigger = await within(canvasElement).findByRole("button", { name });
  trigger.focus();
  await userEvent.keyboard("{Enter}");
  const preset = await tomorrow();
  await waitFor(() => expect(preset).toHaveFocus());
  await userEvent.keyboard("{Enter}");
  return trigger;
}

async function saveByKey(canvasElement: HTMLElement, name: string) {
  const trigger = await pressSave(canvasElement, name);
  await waitFor(() => expect(trigger).toHaveAttribute("aria-busy", "true"));
  await expect(takesPress(trigger)).toBe(true);
  await expect(trigger).toHaveFocus();
  return trigger;
}

// The message stands two days out, so tomorrow's preset draws it under another day.
const OTHER_DAY = 4;

export const RowSaving: Story = {
  render: heldWrites().render,
  play: async ({ canvasElement }) => {
    // state: the write runs only after a save in the picker, which no arg makes
    await pressSave(canvasElement, rowName(OTHER_DAY));
  },
};

export const BulkSaving: Story = {
  render: heldWrites().render,
  play: async ({ canvasElement }) => {
    // state: the write runs only after a save in the picker, which no arg makes
    await tick(canvasElement, 3);
    await pressSave(canvasElement, bulkName(3));
  },
};

/** Three messages move together, and the toast offers their Undo. */
async function moveThree(canvasElement: HTMLElement) {
  await tick(canvasElement, 3);
  await pressSave(canvasElement, bulkName(3));
  return within(document.body).findByRole("button", {
    name: en["sched.undo"],
  });
}

export const BulkUndoing: Story = {
  render: heldWrites(3).render,
  play: async ({ canvasElement }) => {
    // state: the Undo runs only after a bulk move, which no arg makes
    const undo = await moveThree(canvasElement);
    await userEvent.click(
      within(canvasElement).getByRole("checkbox", { name: boxName(ROWS[6]) }),
    );
    await userEvent.click(undo);
  },
};

const undoWrites = heldWrites(3);

export const PresetHeldDuringUndo: Story = {
  render: undoWrites.render,
  play: async ({ canvasElement }) => {
    // browser: portal-focus, an open picker's preset has focus through an Undo pressed by key
    const undo = await moveThree(canvasElement);
    const trigger = within(canvasElement).getByRole("button", {
      name: rowName(6),
    });
    await waitFor(() => expect(trigger).not.toHaveAttribute("aria-disabled"));
    await userEvent.click(trigger);
    const preset = await tomorrow();
    await waitFor(() => expect(preset).toHaveFocus());
    undo.focus();
    await userEvent.keyboard("{Enter}");
    await waitFor(() =>
      expect(preset).toHaveAttribute("aria-disabled", "true"),
    );
    await waitFor(() => expect(preset).toHaveFocus());
    undoWrites.release();
    await waitFor(() => expect(preset).not.toHaveAttribute("aria-disabled"));
    await expect(preset).toHaveFocus();
  },
};

const rowWrites = heldWrites();

export const RowSavedToAnotherDay: Story = {
  render: rowWrites.render,
  play: async ({ canvasElement }) => {
    // browser: portal-focus, focus stays on the trigger while saving and follows the row to its new day
    const canvas = within(canvasElement);
    const before = await saveByKey(canvasElement, rowName(OTHER_DAY));
    rowWrites.release();
    await waitFor(() => expect(before.isConnected).toBe(false));
    const after = canvas.getByRole("button", { name: rowName(OTHER_DAY) });
    await waitFor(() => expect(after).not.toHaveAttribute("aria-busy"));
    await expect(after).toHaveFocus();
  },
};

const partWrites = heldWrites();

export const BulkSavedPartlyRefused: Story = {
  render: partWrites.render,
  play: async ({ canvasElement }) => {
    // browser: portal-focus, the bar stays for the refused row and its trigger keeps focus
    await tick(canvasElement, 4);
    const trigger = await saveByKey(canvasElement, bulkName(4));
    partWrites.release();
    await waitFor(() => expect(trigger).toHaveAccessibleName(bulkName(1)));
    await waitFor(() => expect(trigger).not.toHaveAttribute("aria-busy"));
    await expect(trigger).toHaveFocus();
  },
};

const allWrites = heldWrites();

export const BulkSavedAllMoved: Story = {
  render: allWrites.render,
  play: async ({ canvasElement }) => {
    // browser: portal-focus, the bar leaves with the last tick and focus goes to a row
    await tick(canvasElement, 3);
    const trigger = await saveByKey(canvasElement, bulkName(3));
    allWrites.release();
    await waitFor(() => expect(trigger.isConnected).toBe(false));
    await waitFor(() =>
      expect(
        canvasElement.querySelector('li[data-send][tabindex="0"]'),
      ).toHaveFocus(),
    );
  },
};

// The first of the last day's two messages. It leaves for a day out of view.
const LAST_DAY = 8;

/** Room below the list, so any window can scroll the last day to its top. */
function scrollable(writes: ReturnType<typeof heldWrites>) {
  return () => (
    <div style={{ paddingBlockEnd: "100vh" }}>{writes.render()}</div>
  );
}

async function lastDayAtTheTop(canvasElement: HTMLElement) {
  const trigger = await within(canvasElement).findByRole("button", {
    name: rowName(LAST_DAY),
  });
  trigger.scrollIntoView({ block: "start" });
  return trigger;
}

async function landed(canvasElement: HTMLElement, before: HTMLElement) {
  await waitFor(() => expect(before.isConnected).toBe(false));
  const after = within(canvasElement).getByRole("button", {
    name: rowName(LAST_DAY),
  });
  await waitFor(() => expect(after).toHaveFocus());
  return after.getBoundingClientRect();
}

const pointerWrites = heldWrites();

export const PointerSaveKeepsScroll: Story = {
  render: scrollable(pointerWrites),
  play: async ({ canvasElement }) => {
    // browser: layout, the page does not go to the moved row that takes focus
    const trigger = await lastDayAtTheTop(canvasElement);
    await userEvent.click(trigger);
    await userEvent.click(await tomorrow());
    await waitFor(() => expect(trigger).toHaveAttribute("aria-busy", "true"));
    pointerWrites.release();
    const box = await landed(canvasElement, trigger);
    await expect(box.bottom).toBeLessThan(0);
  },
};

const bulkPointerWrites = heldWrites();

export const BulkPointerSaveKeepsScroll: Story = {
  render: scrollable(bulkPointerWrites),
  play: async ({ canvasElement }) => {
    // browser: layout, the bar leaves and the page does not go to the moved row that takes focus
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("checkbox", { name: boxName(ROWS[LAST_DAY]) }),
    );
    const bulk = canvas.getByRole("button", { name: bulkName(1) });
    await userEvent.click(bulk);
    await userEvent.click(await tomorrow());
    await waitFor(() => expect(bulk).toHaveAttribute("aria-busy", "true"));
    await lastDayAtTheTop(canvasElement);
    bulkPointerWrites.release();
    await waitFor(() => expect(bulk.isConnected).toBe(false));
    const row = canvas
      .getByRole("button", { name: rowName(LAST_DAY) })
      .closest("li[data-send]");
    await waitFor(() => expect(row).toHaveFocus());
    await expect(row?.getBoundingClientRect().bottom).toBeLessThan(0);
  },
};

export const EscapeScrollsToTheRow: Story = {
  render: scrollable(heldWrites()),
  play: async ({ canvasElement }) => {
    // browser: layout, Escape after a pointer press brings the row that takes focus into view
    await tick(canvasElement, 1);
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: en["bulk.selectAll"] }),
    );
    await lastDayAtTheTop(canvasElement);
    await userEvent.keyboard("{Escape}");
    const row = canvasElement.querySelector('li[data-send][tabindex="0"]');
    await waitFor(() => expect(row).toHaveFocus());
    await expect(row?.getBoundingClientRect().top).toBeGreaterThanOrEqual(0);
  },
};

const keyWrites = heldWrites();

export const KeySaveScrollsToTheRow: Story = {
  render: scrollable(keyWrites),
  play: async ({ canvasElement }) => {
    // browser: layout, a keyboard save brings the moved row into view
    await lastDayAtTheTop(canvasElement);
    const trigger = await saveByKey(canvasElement, rowName(LAST_DAY));
    keyWrites.release();
    const box = await landed(canvasElement, trigger);
    await expect(box.top).toBeGreaterThanOrEqual(0);
  },
};
