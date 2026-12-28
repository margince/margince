// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A move the server refused this reader is drawn, refused, with the server's
// reason, and pressing it writes nothing.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient } from "@tanstack/react-query";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { takesPress } from "../design-system/pressable";
import { en as englishCopy } from "../i18n/en";
import { sessionOptions } from "../lib/session";
import { meFixture } from "../testing/mefixture";
import { DEAL, mountMove } from "./movebutton.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const [MEETING, CONTACT] = [
  "01a05500-0000-7000-8000-0000000000e1",
  "01a05500-0000-7000-8000-0000000000d1",
];

it("draws a refused task move with the server's reason and writes no task", async () => {
  const reason =
    "Your role can only read. Ask an administrator for another role.";
  const writes = mountMove({
    action: "create_task",
    arguments: { subject: "Send the revised quote" },
    blocked_reason: reason,
  });
  const button = await screen.findByRole("button", {
    name: englishCopy["deal360.createTask"],
  });
  expect(button).toHaveAttribute("aria-disabled", "true");
  expect(button).toHaveAccessibleDescription(reason);
  await userEvent.click(button);
  expect(writes).toEqual([]);
});

it("draws a refused follow-up with the server's reason", async () => {
  const reason =
    "Your role can only read. Ask an administrator for another role.";
  mountMove({
    action: "draft_email",
    arguments: {
      activity_id: MEETING,
      links: [{ entity_type: "contact", entity_id: CONTACT }],
    },
    blocked_reason: reason,
  });
  const button = await screen.findByRole("button", {
    name: /draft follow-up/i,
  });
  expect(button).toHaveAttribute("aria-disabled", "true");
  expect(button).toHaveAccessibleDescription(reason);
});

// The server marks every move it serves, so a move it did not refuse is
// offered. The client keeps no second answer that could hide it.
it("offers a task move the server did not refuse", async () => {
  // The session is answered before the first render, so a client-side grant
  // check would already refuse here.
  const client = new QueryClient();
  client.setQueryData(
    sessionOptions.queryKey,
    meFixture({ allow: { activity: ["read"] } }),
  );
  mountMove(
    {
      action: "create_task",
      arguments: { subject: "Send the revised quote" },
    },
    { client },
  );
  const button = await screen.findByRole("button", {
    name: englishCopy["deal360.createTask"],
  });
  expect(takesPress(button)).toBe(true);
  expect(button).not.toHaveAccessibleDescription();
});

it("draws a refused bring-in-the-manager move with the server's reason and writes no request", async () => {
  const reason = "You do not have permission to change deals";
  const writes = mountMove({
    action: "bring_in_manager",
    arguments: { deal_id: DEAL, reasons: ["stuck"] },
    blocked_reason: reason,
  });
  const button = await screen.findByRole("button", {
    name: /bring in manager/i,
  });
  expect(button).toHaveAttribute("aria-disabled", "true");
  expect(button).toHaveAccessibleDescription(reason);
  await userEvent.click(button);
  expect(writes).toEqual([]);
});
