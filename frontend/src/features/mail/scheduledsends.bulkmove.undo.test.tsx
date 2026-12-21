/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { readerZone } from "../../testing/scheduledsends.testkit";
import type { ScheduledSend } from "./scheduledqueue";
import { useBulkMove } from "./scheduledsends.bulkmove";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-08-31T10:00:00Z") });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

function row(
  index: number,
  status: ScheduledSend["status"],
  scheduledAt: string,
): ScheduledSend {
  return {
    id: `019f7e65-fbf7-7114-b114-40af4af65${String(index).padStart(3, "0")}`,
    status,
    scheduled_at: scheduledAt,
    scheduled_tz: readerZone,
    subject: `Quote ${index}`,
    to: ["ceo@acme.example"],
    version: 3,
    created_at: "2026-08-20T09:00:00Z",
    updated_at: "2026-08-20T09:00:00Z",
  };
}

function Mover({ sends }: Readonly<{ sends: readonly ScheduledSend[] }>) {
  const bulk = useBulkMove(readerZone, () => {});
  return (
    <button
      type="button"
      onClick={() =>
        bulk.move(sends, {
          scheduled_at: "2026-09-02T07:00:00Z",
          scheduled_tz: readerZone,
        })
      }
    >
      Move
    </button>
  );
}

// Every write succeeds and hands the row back one version on.
async function moveAll(sends: readonly ScheduledSend[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = input instanceof Request ? input.url : String(input);
      const moved = sends.find((send) => url.endsWith(send.id));
      return Response.json({ ...moved, version: (moved?.version ?? 0) + 1 });
    }),
  );
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <Mover sends={sends} />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  await userEvent.setup().click(screen.getByRole("button", { name: "Move" }));
  await screen.findByText(/^2 messages moved to /);
}

it("offers no Undo when every moved message's old time has passed", async () => {
  await moveAll([
    row(1, "scheduled", "2026-08-31T08:00:00Z"),
    row(2, "scheduled", "2026-08-31T09:00:00Z"),
  ]);
  expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
});

it("offers Undo when a held message moved beside one that can go back", async () => {
  await moveAll([
    row(1, "held", "2026-09-01T07:00:00Z"),
    row(2, "scheduled", "2026-09-01T09:00:00Z"),
  ]);
  expect(screen.getByRole("button", { name: "Undo" })).toBeTruthy();
});
