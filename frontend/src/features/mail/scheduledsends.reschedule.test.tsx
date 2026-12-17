/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import {
  mountQueue,
  mountRefusing,
  picker,
  readerZone,
  WAITING,
} from "../../testing/scheduledsends.testkit";

// Only the clock's date is faked: the fixtures sit on 1 September, and "today",
// "tomorrow" and the presets are read against now. Timers stay real so the
// queries settle on their own.
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-08-31T10:00:00Z") });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("pins a move to the version the row was drawn from", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  const day = picker().getByRole("textbox", {
    name: en["compose.scheduleDate"],
  });
  const time = picker().getByRole("textbox", {
    name: en["compose.scheduleTime"],
  });
  // Seeded from the send's own moment, so a rep who opens the control and saves
  // without touching it does not move the message.
  expect(day).toHaveProperty(
    "value",
    expect.stringMatching(/^\d{2}\/\d{2}\/\d{4}$/),
  );
  expect(time).toHaveProperty("value", expect.stringMatching(/^\d{2}:\d{2}$/));
  await user.clear(day);
  await user.type(day, "02/09/2026");
  await user.clear(time);
  await user.type(time, "08:30");
  await user.tab();
  await user.click(screen.getByRole("button", { name: en["sched.moveSave"] }));
  const patch = calls.find((call) => call.method === "PATCH");
  expect(patch?.ifMatch).toBe("3");
  expect(patch?.body).toEqual({
    scheduled_at: new Date("2026-09-02T08:30").toISOString(),
    scheduled_tz: readerZone,
    scheduled_intent: { wall_clock: "2026-09-02T08:30", timezone: readerZone },
  });
});

// Undo is a second write. It carries the version the move returned, so it
// cannot overwrite a move another surface made in between.
it("undoes a move against the version the move returned", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  await user.click(await screen.findByRole("button", { name: "Undo" }));
  const patches = calls.filter((call) => call.method === "PATCH");
  expect(patches).toHaveLength(2);
  expect(patches[1]?.ifMatch).toBe("4");
  expect(patches[1]?.body).toEqual({
    scheduled_at: WAITING.scheduled_at,
    scheduled_tz: WAITING.scheduled_tz,
  });
});

it("refuses to move a message to nowhere", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.clear(picker().getByLabelText(en["compose.scheduleTime"]));
  await user.tab();
  expect(
    screen
      .getByRole("button", { name: en["sched.moveSave"] })
      .hasAttribute("disabled"),
  ).toBe(true);
  expect(calls.some((call) => call.method === "PATCH")).toBe(false);
});

it("refuses to move a message to a moment already past", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  const day = picker().getByRole("textbox", {
    name: en["compose.scheduleDate"],
  });
  await user.clear(day);
  await user.type(day, "02/09/2020");
  await user.tab();
  const save = screen.getByRole("button", { name: en["sched.moveSave"] });
  expect(
    save.hasAttribute("disabled") ||
      save.getAttribute("aria-disabled") === "true",
  ).toBe(true);
  await user.click(save);
  expect(calls.some((call) => call.method === "PATCH")).toBe(false);
  expect(screen.getByText(en["compose.schedulePast"])).toBeTruthy();
});

it("tells the reader to read the list again when the row is not the row on the server", async () => {
  const user = userEvent.setup();
  mountRefusing([WAITING], "PATCH");
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(screen.getByRole("button", { name: en["sched.moveSave"] }));
  expect(await screen.findByText(en["sched.skewTitle"])).toBeTruthy();
  expect(screen.getByRole("button", { name: "Reload" })).toBeTruthy();
  // The raw server detail names a row version, which says nothing about what
  // to do next, so it never reaches the reader.
  expect(screen.queryByText(/is not the current version/)).toBeNull();
});

// The three moments a rep most often wants are one press, and each is written
// as the instant it names in the reader's own zone.
it("moves a message to tomorrow morning in one press", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  const patch = calls.find((call) => call.method === "PATCH");
  const expected = new Date("2026-08-31T10:00:00Z");
  expected.setDate(expected.getDate() + 1);
  expected.setHours(8, 0, 0, 0);
  expect(patch?.ifMatch).toBe("3");
  expect(patch?.body).toEqual({
    scheduled_at: expected.toISOString(),
    scheduled_tz: readerZone,
    scheduled_intent: { wall_clock: "2026-09-01T08:00", timezone: readerZone },
  });
});

it("starts an overdue message's picker empty, ready for a new choice", async () => {
  const user = userEvent.setup();
  mountQueue([{ ...WAITING, scheduled_at: "2026-08-30T07:00:00Z" }]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  expect(
    picker().getByRole("textbox", { name: en["compose.scheduleDate"] }),
  ).toHaveProperty("value", "");
  expect(
    picker().getByRole("textbox", { name: en["compose.scheduleTime"] }),
  ).toHaveProperty("value", "");
});
