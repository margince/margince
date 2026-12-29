/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen } from "@testing-library/react";
import { type ReactNode, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { formatDateTime } from "../../format/format";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { ScheduledOrigin } from "./scheduledorigin";
import { partitionQueue, type ScheduledSend } from "./scheduledqueue";

const COPY = "019f7e65-fbf7-7114-b114-40af4af63c00";
// The member's stored zone, chosen to differ from any test runner's.
const STORED_ZONE = "Pacific/Chatham";

// A message the consent check refused and the sender sent anyway: nobody
// picked a time for it, and the provider took it.
const SENT_ANYWAY: ScheduledSend = {
  id: "019f7e65-fbf7-7114-b114-40af4af63c01",
  activity_id: COPY,
  status: "sent",
  timed: false,
  scheduled_at: "2026-09-01T07:00:00Z",
  scheduled_tz: STORED_ZONE,
  subject: "The renewal quote",
  to: ["ceo@acme.test"],
  version: 3,
  created_at: "2026-09-01T07:00:00Z",
  updated_at: "2026-09-01T07:00:00Z",
  delivery_status: "sent",
  sent_at: "2026-09-01T07:00:05Z",
};

const TIMED: ScheduledSend = {
  ...SENT_ANYWAY,
  id: "019f7e65-fbf7-7114-b114-40af4af63c02",
  timed: true,
};
const PARKED: ScheduledSend = {
  ...SENT_ANYWAY,
  status: "released",
  delivery_status: "parked",
  delivery_outcome: "the provider refused the message",
  sent_at: null,
};

const DRAWN = "019f7e65-fbf7-7114-b114-40af4af63d00";

/** Asserts the mail draws nothing, once a mail beside it, read after it, has drawn its line. */
async function expectNoLine(answer: unknown) {
  const drawn = [{ ...TIMED, activity_id: DRAWN }];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) =>
      Response.json(request.url.includes(DRAWN) ? drawn : answer),
    ),
  );
  render(
    <Providers>
      <div data-testid="quiet">
        <ScheduledOrigin activityId={COPY} />
      </div>
      <ScheduledOrigin activityId={DRAWN} />
    </Providers>,
  );
  await screen.findByText(fromEntry);
  expect(screen.getByTestId("quiet")).toBeEmptyDOMElement();
}

function Providers({ children }: Readonly<{ children: ReactNode }>) {
  const [client] = useState(
    () => new QueryClient({ defaultOptions: { queries: { retry: false } } }),
  );
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone={STORED_ZONE}>{children}</ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>
  );
}

function mountOrigin(rows: unknown, activityId: string | null = COPY) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify(rows), {
          headers: { "Content-Type": "application/json" },
        }),
    ),
  );
  return render(
    <Providers>
      <ScheduledOrigin activityId={activityId ?? undefined} />
    </Providers>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const fromEntry = new RegExp(`^${en["sched.fromEntry"].split("{when}")[0]}`);

it("draws no scheduled-entry line on a mail that was sent anyway", async () => {
  await expectNoLine([SENT_ANYWAY]);
});

it("reads only the entry of the open message", async () => {
  mountOrigin([TIMED]);
  await screen.findByText(fromEntry);
  const asked = vi
    .mocked(fetch)
    .mock.calls.map(([input]) =>
      input instanceof Request ? new URL(input.url) : null,
    );
  expect(asked.map((url) => url?.search)).toEqual([`?activity_id=${COPY}`]);
});

it("reads nothing while no message is open", async () => {
  mountOrigin([TIMED], null);
  await act(async () => {});
  expect(vi.mocked(fetch)).not.toHaveBeenCalled();
});

it.each([
  ["an answer that is not a list", { data: [] }],
  ["an entry of another message", [{ ...TIMED, activity_id: "other" }]],
])("draws no line on %s", async (_, answer) => {
  await expectNoLine(answer);
});

it("still says a mail sent anyway did not leave once its delivery gave up", async () => {
  mountOrigin([PARKED]);
  expect(
    await screen.findByText(
      new RegExp(`^${en["sched.notSentFromEntry"].split("{when}")[0]}`),
    ),
  ).toBeTruthy();
});

const stoppedEntry = new RegExp(
  `^${en["sched.stoppedFromEntry"].split("{when}")[0]}`,
);

it.each([
  ["released", "sent_by_hand"],
  ["cancelled", "stopped_by_sender"],
  ["released", "privacy_stopped"],
] as const)(
  "says a %s message whose delivery reads %s was stopped, not sent",
  async (status, delivery_status) => {
    mountOrigin([{ ...TIMED, status, delivery_status, sent_at: null }]);
    const line = await screen.findByText(stoppedEntry);
    expect(line.textContent).toContain(
      formatDateTime(TIMED.scheduled_at, "en", STORED_ZONE),
    );
    expect(screen.queryByText(fromEntry)).toBeNull();
  },
);

it("draws no line on a stopped mail nobody picked a time for", async () => {
  await expectNoLine([
    { ...SENT_ANYWAY, status: "released", delivery_status: "sent_by_hand" },
  ]);
});

it("keeps the scheduled-entry line, in the member's stored zone with no zone named, on a timed mail", async () => {
  mountOrigin([TIMED]);
  const line = await screen.findByText(fromEntry);
  expect(line.textContent).toContain(
    formatDateTime(TIMED.scheduled_at, "en", STORED_ZONE),
  );
  expect(line.textContent).not.toMatch(/Time · UTC/);
});

it("names the zone a timed mail was set in when it is not the member's", async () => {
  mountOrigin([{ ...TIMED, scheduled_tz: "Europe/Berlin" }]);
  const line = await screen.findByText(fromEntry);
  expect(line.textContent).toContain(
    formatDateTime(TIMED.scheduled_at, "en", STORED_ZONE),
  );
  expect(line.textContent).toContain(
    formatDateTime(TIMED.scheduled_at, "en", "Europe/Berlin"),
  );
});

it("lists a mail sent anyway under no tab until its delivery gives up", () => {
  const rows = [SENT_ANYWAY, TIMED, PARKED];
  const cut = partitionQueue(rows);
  expect(cut.history.map((row) => row.id)).toEqual([TIMED.id]);
  expect(cut.upcoming).toEqual([]);
  expect(cut.attention.map((row) => row.delivery_status)).toEqual(["parked"]);
});

it("keeps a refusal that is still held under Needs attention", () => {
  const held: ScheduledSend = {
    ...SENT_ANYWAY,
    status: "held",
    delivery_status: null,
    sent_at: null,
  };
  expect(partitionQueue([held]).attention).toHaveLength(1);
});
