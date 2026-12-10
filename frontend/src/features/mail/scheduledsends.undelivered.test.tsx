/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { ScheduledOrigin } from "./scheduledorigin";
import { ScheduledSendsScreen } from "./scheduledsends";

const COPY = "019f7e65-fbf7-7114-b114-40af4af63b00";
const ZONE = browserZone();

// A message that fired and whose delivery is still in progress.
const FIRED = {
  id: "019f7e65-fbf7-7114-b114-40af4af63b01",
  activity_id: COPY,
  status: "released",
  scheduled_at: "2026-09-01T07:00:00Z",
  scheduled_tz: ZONE,
  subject: "The renewal quote",
  to: ["ceo@acme.test"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
  delivery_status: "in_progress",
  delivery_attempts: 3,
  delivery_max_attempts: 10,
  delivery_handover_started: false,
};

const HANDED_OVER = { ...FIRED, delivery_handover_started: true };

type Call = { method: string; path: string };

function stubQueue(
  rows: unknown[],
  routes: Readonly<Record<string, () => Response>> = {},
) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test",
      );
      const method = init?.method ?? request?.method ?? "GET";
      const path = url.pathname.replace(/^\/v1/, "");
      calls.push({ method, path });
      const route = routes[`${method} ${path}`];
      if (route) return route();
      return new Response(JSON.stringify(rows), {
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  return calls;
}

function mountWith(children: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          {children}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const attemptLine = "Not sent yet. Margince is trying again (attempt 3 of 10).";

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"], now: new Date("2026-08-31T10:00:00Z") });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

it("says on the queue row that a message has not reached the provider, with both actions", async () => {
  stubQueue([FIRED]);
  mountWith(<ScheduledSendsScreen />);
  expect(await screen.findByText(attemptLine)).toBeTruthy();
  expect(screen.queryByText(en["sched.sending"])).toBeNull();
  expect(
    screen.getByRole("button", {
      name: `${en["sched.retryNow"]}: The renewal quote`,
    }),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", {
      name: `${en["sched.cancelSending"]}: The renewal quote`,
    }),
  ).toBeTruthy();
});

it("names no attempt before the first one has started", async () => {
  stubQueue([{ ...FIRED, delivery_attempts: 0 }]);
  mountWith(<ScheduledSendsScreen />);
  expect(await screen.findByText(en["sched.notSentYetFirst"])).toBeTruthy();
});

it("keeps the handed-over line, and offers only Try again, once the handover started", async () => {
  stubQueue([HANDED_OVER]);
  mountWith(<ScheduledSendsScreen />);
  expect(await screen.findByText(en["sched.sending"])).toBeTruthy();
  expect(screen.queryByText(attemptLine)).toBeNull();
  expect(
    screen.getByRole("button", {
      name: `${en["sched.retryNow"]}: The renewal quote`,
    }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", {
      name: new RegExp(en["sched.cancelSending"]),
    }),
  ).toBeNull();
});

it("offers no action on a channel reply once the handover started", async () => {
  stubQueue([{ ...HANDED_OVER, channel_provider: "telegram" }]);
  mountWith(<ScheduledSendsScreen />);
  expect(await screen.findByText(en["sched.sending"])).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: new RegExp(en["sched.retryNow"]) }),
  ).toBeNull();
});

it("tries the delivery again now from the queue row", async () => {
  const user = userEvent.setup();
  const calls = stubQueue([FIRED], {
    [`POST /scheduled-sends/${FIRED.id}/retry-delivery`]: () =>
      new Response(JSON.stringify(FIRED), {
        headers: { "Content-Type": "application/json" },
      }),
  });
  mountWith(<ScheduledSendsScreen />);
  await user.click(
    await screen.findByRole("button", {
      name: new RegExp(en["sched.retryNow"]),
    }),
  );
  expect(await screen.findByText(en["sched.retryingNow"])).toBeTruthy();
  expect(calls.some((call) => call.path.endsWith("/retry-delivery"))).toBe(
    true,
  );
});

it("stops the delivery from the queue row and says the message is back in drafts", async () => {
  const user = userEvent.setup();
  const calls = stubQueue([FIRED], {
    [`POST /scheduled-sends/${FIRED.id}/cancel-delivery`]: () =>
      new Response(JSON.stringify({ ...FIRED, status: "cancelled" }), {
        headers: { "Content-Type": "application/json" },
      }),
  });
  mountWith(<ScheduledSendsScreen />);
  await user.click(
    await screen.findByRole("button", {
      name: new RegExp(en["sched.cancelSending"]),
    }),
  );
  expect(await screen.findByText(en["sched.sendingCancelled"])).toBeTruthy();
  expect(calls.some((call) => call.path.endsWith("/cancel-delivery"))).toBe(
    true,
  );
});

it("shows the server's sentence when the message is already on its way", async () => {
  const user = userEvent.setup();
  const sentence = "This message is on its way and can no longer be stopped.";
  stubQueue([FIRED], {
    [`POST /scheduled-sends/${FIRED.id}/cancel-delivery`]: () =>
      new Response(
        JSON.stringify({
          type: "about:blank",
          title: "Conflict",
          status: 409,
          code: "send_on_its_way",
          detail: sentence,
        }),
        {
          status: 409,
          headers: { "Content-Type": "application/problem+json" },
        },
      ),
  });
  mountWith(<ScheduledSendsScreen />);
  await user.click(
    await screen.findByRole("button", {
      name: new RegExp(en["sched.cancelSending"]),
    }),
  );
  expect(await screen.findByText(sentence)).toBeTruthy();
});

it("says on the thread's origin line that the message has not left, with both actions", async () => {
  stubQueue([FIRED]);
  mountWith(<ScheduledOrigin activityId={COPY} />);
  expect(await screen.findByText(attemptLine)).toBeTruthy();
  expect(
    screen.getByRole("button", {
      name: `${en["sched.retryNow"]}: The renewal quote`,
    }),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", {
      name: `${en["sched.cancelSending"]}: The renewal quote`,
    }),
  ).toBeTruthy();
});

it("keeps the sent-from line on the thread, with only Try again, once the handover started", async () => {
  stubQueue([HANDED_OVER]);
  mountWith(<ScheduledOrigin activityId={COPY} />);
  expect(
    await screen.findByText(/^Sent from the scheduled email for/),
  ).toBeTruthy();
  expect(screen.queryByText(attemptLine)).toBeNull();
  expect(
    screen.getByRole("button", {
      name: `${en["sched.retryNow"]}: The renewal quote`,
    }),
  ).toBeTruthy();
  expect(
    screen.queryByRole("button", {
      name: new RegExp(en["sched.cancelSending"]),
    }),
  ).toBeNull();
});

it("stops the delivery from the thread's origin line", async () => {
  const user = userEvent.setup();
  const calls = stubQueue([FIRED], {
    [`POST /scheduled-sends/${FIRED.id}/cancel-delivery`]: () =>
      new Response(JSON.stringify({ ...FIRED, status: "cancelled" }), {
        headers: { "Content-Type": "application/json" },
      }),
  });
  mountWith(<ScheduledOrigin activityId={COPY} />);
  await user.click(
    await screen.findByRole("button", {
      name: new RegExp(en["sched.cancelSending"]),
    }),
  );
  expect(await screen.findByText(en["sched.sendingCancelled"])).toBeTruthy();
  expect(calls.some((call) => call.path.endsWith("/cancel-delivery"))).toBe(
    true,
  );
});
