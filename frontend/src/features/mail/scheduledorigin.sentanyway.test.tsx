/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { ScheduledOrigin } from "./scheduledorigin";
import { partitionQueue, type ScheduledSend } from "./scheduledqueue";

const COPY = "019f7e65-fbf7-7114-b114-40af4af63c00";

// A message the consent check refused and the sender sent anyway: nobody
// picked a time for it, and the provider took it.
const SENT_ANYWAY = {
  id: "019f7e65-fbf7-7114-b114-40af4af63c01",
  activity_id: COPY,
  status: "sent",
  timed: false,
  scheduled_at: "2026-09-01T07:00:00Z",
  scheduled_tz: browserZone(),
  subject: "The renewal quote",
  to: ["ceo@acme.test"],
  version: 3,
  created_at: "2026-09-01T07:00:00Z",
  updated_at: "2026-09-01T07:00:00Z",
  delivery_status: "sent",
  sent_at: "2026-09-01T07:00:05Z",
} as const;

const TIMED = {
  ...SENT_ANYWAY,
  id: "019f7e65-fbf7-7114-b114-40af4af63c02",
  timed: true,
};
const PARKED = {
  ...SENT_ANYWAY,
  status: "released",
  delivery_status: "parked",
  delivery_outcome: "the provider refused the message",
  sent_at: null,
};

function mountOrigin(rows: readonly unknown[]) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify(rows), {
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ScheduledOrigin activityId={COPY} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const fromEntry = new RegExp(`^${en["sched.fromEntry"].split("{when}")[0]}`);

it("draws no scheduled-entry line on a mail that was sent anyway", async () => {
  const { container } = mountOrigin([SENT_ANYWAY]);
  await vi.waitFor(() => expect(vi.mocked(fetch)).toHaveBeenCalled());
  expect(screen.queryByText(fromEntry)).toBeNull();
  expect(container.textContent).toBe("");
});

it("still says a mail sent anyway did not leave once its delivery gave up", async () => {
  mountOrigin([PARKED]);
  expect(
    await screen.findByText(
      new RegExp(`^${en["sched.notSentFromEntry"].split("{when}")[0]}`),
    ),
  ).toBeTruthy();
});

it("keeps the scheduled-entry line, in the reader's zone with no zone named, on a timed mail", async () => {
  mountOrigin([TIMED]);
  const line = await screen.findByText(fromEntry);
  expect(line.textContent).not.toMatch(/Time · UTC/);
});

it("lists a mail sent anyway under no tab until its delivery gives up", () => {
  const rows = [SENT_ANYWAY, TIMED, PARKED] as unknown as ScheduledSend[];
  const cut = partitionQueue(rows);
  expect(cut.history.map((row) => row.id)).toEqual([TIMED.id]);
  expect(cut.upcoming).toEqual([]);
  expect(cut.attention.map((row) => row.delivery_status)).toEqual(["parked"]);
});

it("keeps a refusal that is still held under Needs attention", () => {
  const held = {
    ...SENT_ANYWAY,
    status: "held",
    delivery_status: null,
    sent_at: null,
  };
  expect(
    partitionQueue([held] as unknown as ScheduledSend[]).attention,
  ).toHaveLength(1);
});
