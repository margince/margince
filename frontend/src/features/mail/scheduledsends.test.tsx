/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { localDateTimeValue } from "../../format/calendarday";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  allowedPreview,
  isPreviewDoor,
  previewedAddresses,
  refusedPreview,
} from "../../testing/sendpermission.testkit";
import { ScheduledSendsScreen } from "./scheduledsends";

type Send = {
  id: string;
  status: "scheduled" | "released" | "sent" | "cancelled" | "held";
  scheduled_at: string;
  scheduled_tz: string;
  scheduled_intent?: { wall_clock: string; timezone: string };
  subject: string;
  to: string[];
  version: number;
  created_at: string;
  updated_at: string;
  held_reason?: string;
  anchor_activity_id?: string;
  review_id?: string;
  review_actions?: string[];
  delivery_status?: string;
  delivery_outcome?: string;
  delivery_reason_code?: string;
  can_send_again?: boolean;
  sent_at?: string;
  activity_id?: string;
  recipient_countries?: { address: string; country: string | null }[];
  channel_provider?: string;
};

// The reader's own zone, whatever machine this runs on. Every zone assertion
// below is written against it rather than a fixed name, so the suite proves the
// invariant ("the zone is named when it is not yours") instead of passing only
// on a laptop set to Berlin.
const readerZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
const OTHER_ZONE = readerZone === "Asia/Tokyo" ? "Europe/Berlin" : "Asia/Tokyo";

const WAITING: Send = {
  id: "019f7e65-fbf7-7114-b114-40af4af63ae8",
  status: "scheduled",
  scheduled_at: "2026-09-01T07:00:00Z",
  scheduled_tz: readerZone,
  subject: "The renewal quote",
  to: ["ceo@acme.test"],
  version: 3,
  created_at: "2026-08-20T09:00:00Z",
  updated_at: "2026-08-20T09:00:00Z",
};

const HELD: Send = {
  ...WAITING,
  id: "019f7e65-fbf7-7114-b114-40af4af63ae9",
  status: "held",
  held_reason: "consent_withdrawn",
  subject: "The follow-up",
  to: ["ops@acme.test", "cfo@acme.test", "legal@acme.test"],
};

const SENT: Send = {
  ...WAITING,
  id: "019f7e65-fbf7-7114-b114-40af4af63aea",
  status: "sent",
  subject: "Last week's summary",
};

/** How the engine answers a row's preview, given the addressees it named. */
type PreviewFor = (
  addresses: readonly string[],
) => ReturnType<typeof allowedPreview>;

/** Every request the screen made, so a test can assert on the write itself. */
type Call = {
  method: string;
  path: string;
  body: unknown;
  ifMatch: string | null;
};

function mount(
  rows: Send[],
  preview: PreviewFor = allowedPreview,
  mailboxes: readonly unknown[] = [],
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
      const headers = new Headers(init?.headers ?? request?.headers);
      // The client hands `fetch` a Request for a write, so the body is on the
      // Request rather than on `init`. Read both, or a write's payload reads as
      // absent and a test asserting on it passes for the wrong reason.
      const raw = init?.body
        ? String(init.body)
        : request
          ? await request.clone().text()
          : "";
      const body: unknown = raw === "" ? null : JSON.parse(raw);
      calls.push({
        method,
        path: url.pathname,
        body,
        ifMatch: headers.get("If-Match"),
      });
      const route = routes[`${method} ${url.pathname.replace(/^\/v1/, "")}`];
      if (route) return route();
      if (url.pathname.endsWith("/cancel")) {
        return new Response(null, { status: 204 });
      }
      if (method === "PATCH") {
        const moved = rows.find((row) => url.pathname.endsWith(row.id));
        return new Response(
          JSON.stringify({ ...moved, version: (moved?.version ?? 0) + 1 }),
          { headers: { "Content-Type": "application/json" } },
        );
      }
      if (url.pathname.endsWith("/connectors")) {
        return new Response(JSON.stringify({ data: mailboxes }), {
          headers: { "Content-Type": "application/json" },
        });
      }
      if (isPreviewDoor(url.pathname)) {
        return new Response(JSON.stringify(preview(previewedAddresses(body))), {
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response(JSON.stringify(rows), {
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <ScheduledSendsScreen />
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { calls };
}

/** A 409 whose problem body carries the skew code, on the write named. */
function mountRefusing(rows: Send[], refuse: "PATCH" | "POST") {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "https://test",
      );
      const method = init?.method ?? request?.method ?? "GET";
      if (method === refuse) {
        return new Response(
          JSON.stringify({
            type: "about:blank",
            title: "Conflict",
            status: 409,
            code: "version_skew",
            detail: "row version 3 is not the current version",
          }),
          {
            status: 409,
            headers: { "Content-Type": "application/problem+json" },
          },
        );
      }
      if (url.pathname.endsWith("/scheduled-sends")) {
        return new Response(JSON.stringify(rows), {
          headers: { "Content-Type": "application/json" },
        });
      }
      if (isPreviewDoor(url.pathname)) {
        return new Response(JSON.stringify(allowedPreview([])), {
          headers: { "Content-Type": "application/json" },
        });
      }
      return new Response(null, { status: 204 });
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ScheduledSendsScreen />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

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

/** Opens a tab by its name, which carries its count. */
async function openTab(user: ReturnType<typeof userEvent.setup>, name: RegExp) {
  await user.click(await screen.findByRole("button", { name }));
}

it("cuts the queue into three tabs and says why a held message stopped", async () => {
  const user = userEvent.setup();
  mount([SENT, WAITING, HELD]);
  expect(await screen.findByText("The renewal quote")).toBeTruthy();
  expect(screen.queryByText("The follow-up")).toBeNull();
  expect(screen.queryByText("Last week's summary")).toBeNull();
  await openTab(user, /^Needs attention/);
  expect(screen.getByText("The follow-up")).toBeTruthy();
  // The held reason is words on the row, not a wire token: a rep cannot act on
  // "consent_withdrawn".
  expect(screen.getByText(/withdrew their consent/i)).toBeTruthy();
  expect(screen.queryByText("consent_withdrawn")).toBeNull();
  await openTab(user, /^History/);
  expect(screen.getByText("Last week's summary")).toBeTruthy();
});

// A figure on a tab is the number of rows under it, and nothing else.
it("counts on each tab exactly the rows it lists", async () => {
  const user = userEvent.setup();
  const sending = {
    ...SENT,
    id: "sending",
    status: "released" as const,
    subject: "On its way",
    delivery_status: "in_progress",
  };
  const failed = {
    ...SENT,
    id: "failed",
    status: "released" as const,
    subject: "Never left",
    delivery_status: "parked",
    delivery_outcome: "The mailbox refused the message.",
  };
  mount([WAITING, sending, HELD, failed, SENT]);
  await screen.findByText("The renewal quote");
  for (const [name, rows] of [
    [/^Upcoming.*2/, ["The renewal quote", "On its way"]],
    [/^Needs attention.*2/, ["The follow-up", "Never left"]],
    [/^History.*1/, ["Last week's summary"]],
  ] as const) {
    await openTab(user, name);
    for (const subject of rows) {
      expect(screen.getByText(subject)).toBeTruthy();
    }
    expect(document.querySelectorAll(".scheduledsends-send")).toHaveLength(
      rows.length,
    );
  }
});

it("keeps a delivery in progress out of history and says it is on its way", async () => {
  const user = userEvent.setup();
  mount([
    {
      ...SENT,
      status: "released",
      subject: "On its way",
      delivery_status: "in_progress",
    },
  ]);
  expect(await screen.findByText("On its way")).toBeTruthy();
  expect(screen.getByText(en["sched.sending"])).toBeTruthy();
  await openTab(user, /^History/);
  expect(screen.queryByText("On its way")).toBeNull();
});

const PARKED: Send = {
  ...SENT,
  id: "parked",
  status: "released",
  subject: "Never left",
  delivery_status: "parked",
  delivery_outcome:
    "1 of 1 recipients are not authorized for this message (footer_incomplete)",
  delivery_reason_code: "footer_incomplete",
  can_send_again: true,
};

it("says why a parked delivery stopped in a sentence, never the stored text", async () => {
  const user = userEvent.setup();
  mount([PARKED]);
  await openTab(user, /^Needs attention/);
  expect(
    screen.getByText(`Not sent. ${en["deliveryReason.footer"]}`),
  ).toBeTruthy();
  expect(screen.queryByText(/not authorized/)).toBeNull();
});

it("sends a parked message again from its row", async () => {
  const user = userEvent.setup();
  const { calls } = mount([PARKED], allowedPreview, [], {
    "POST /scheduled-sends/parked/send-again": () =>
      new Response(
        JSON.stringify({
          ...PARKED,
          delivery_status: "in_progress",
          can_send_again: false,
        }),
        { headers: { "Content-Type": "application/json" } },
      ),
  });
  await openTab(user, /^Needs attention/);
  await user.click(
    screen.getByRole("button", { name: "Send again: Never left" }),
  );
  expect(await screen.findByText(en["sched.sentAgain"])).toBeTruthy();
  expect(
    calls.some(
      (call) =>
        call.method === "POST" &&
        call.path.endsWith("/scheduled-sends/parked/send-again"),
    ),
  ).toBe(true);
});

it("discards a parked message only after the sender confirms", async () => {
  const user = userEvent.setup();
  const { calls } = mount([PARKED]);
  await openTab(user, /^Needs attention/);
  await user.click(screen.getByRole("button", { name: "Discard: Never left" }));
  expect(screen.getByText(en["sched.discardBody"])).toBeTruthy();
  expect(calls.some((call) => call.path.endsWith("/cancel"))).toBe(false);
  await user.click(
    screen.getByRole("button", { name: en["sched.discardConfirm"] }),
  );
  await vi.waitFor(() =>
    expect(
      calls.some(
        (call) =>
          call.method === "POST" &&
          call.path.endsWith("/scheduled-sends/parked/cancel"),
      ),
    ).toBe(true),
  );
});

it("offers no Send again and claims no repeat when the message may not be sent again", async () => {
  const user = userEvent.setup();
  mount([{ ...PARKED, can_send_again: false }]);
  await openTab(user, /^Needs attention/);
  expect(screen.getByText(en["sched.noSendAgain"])).toBeTruthy();
  expect(screen.queryByText(/already sent again/)).toBeNull();
  expect(screen.queryByRole("button", { name: /^Send again/ })).toBeNull();
  expect(
    screen.getByRole("button", { name: "Discard: Never left" }),
  ).toBeTruthy();
});

it("files a discarded message in History as not sent", async () => {
  const user = userEvent.setup();
  mount([{ ...PARKED, status: "cancelled", can_send_again: false }]);
  await openTab(user, /^History.*1/);
  expect(screen.getByText(en["sched.status.notSent"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: /^Discard/ })).toBeNull();
});

it("words a delivery the provider never confirmed as unconfirmed, never as not sent", async () => {
  const user = userEvent.setup();
  mount([
    {
      ...PARKED,
      delivery_outcome: "the provider never confirmed",
      delivery_reason_code: "outcome_unknown",
    },
  ]);
  await openTab(user, /^Needs attention/);
  expect(
    screen.getByText(`Not confirmed. ${en["deliveryReason.outcomeUnknown"]}`),
  ).toBeTruthy();
  expect(screen.getByText(en["sched.status.unconfirmed"])).toBeTruthy();
  expect(screen.queryByText(/^Not sent/)).toBeNull();
  expect(screen.queryByText(en["sched.status.parked"])).toBeNull();
});

it("tells the sender a discarded unconfirmed message is filed as not confirmed", async () => {
  const user = userEvent.setup();
  mount([{ ...PARKED, delivery_reason_code: "outcome_unknown" }]);
  await openTab(user, /^Needs attention/);
  await user.click(screen.getByRole("button", { name: "Discard: Never left" }));
  expect(screen.getByText(en["sched.discardBodyUnconfirmed"])).toBeTruthy();
  expect(screen.queryByText(en["sched.discardBody"])).toBeNull();
});

it("names Replace token for a Telegram reply whose bot token was refused", async () => {
  const user = userEvent.setup();
  mount([
    {
      ...PARKED,
      channel_provider: "telegram",
      delivery_reason_code: "connection_rejected",
    },
  ]);
  await openTab(user, /^Needs attention/);
  expect(
    screen.getByText(`Not sent. ${en["deliveryReason.connectionRejectedBot"]}`),
  ).toBeTruthy();
  expect(screen.queryByText(/mailbox/)).toBeNull();
});

it("files a discarded unconfirmed message in History as not confirmed", async () => {
  const user = userEvent.setup();
  mount([
    {
      ...PARKED,
      status: "cancelled",
      can_send_again: false,
      delivery_reason_code: "outcome_unknown",
    },
  ]);
  await openTab(user, /^History.*1/);
  expect(screen.getByText(en["sched.status.unconfirmed"])).toBeTruthy();
  expect(screen.queryByText(en["sched.status.notSent"])).toBeNull();
});

it("labels the scheduled time and shows when a message was actually sent", async () => {
  const user = userEvent.setup();
  mount([{ ...SENT, sent_at: "2026-09-01T07:00:41Z" }]);
  await openTab(user, /^History/);
  expect(screen.getByText(/^Scheduled for /)).toBeTruthy();
  expect(screen.getByText(/^Sent /)).toBeTruthy();
});

// A reason this build has no words for prints nothing: the row's own sentence
// stands alone rather than beside a reason nobody can act on.
it("prints no held reason for a reason this build does not know", async () => {
  const user = userEvent.setup();
  mount([{ ...HELD, held_reason: "a_reason_from_a_later_release" }]);
  await openTab(user, /^Needs attention/);
  await screen.findByText(/ops@acme\.test and 2 more/);
  expect(document.querySelector(".scheduledsends-held")).toBeNull();
  expect(screen.queryByText(en["common.unknownValue"])).toBeNull();
});

// A held message whose refusal opened a review offers the confirm the server
// says this reader may make, and says that confirming sends it now.
it("offers the review a held message's refusal opened", async () => {
  const user = userEvent.setup();
  mount([
    {
      ...HELD,
      review_id: "019f7e65-fbf7-7114-b114-40af4af63af0",
      review_actions: ["direct_send"],
    },
  ]);
  await openTab(user, /^Needs attention/);
  expect(
    await screen.findByRole("button", { name: en["directSend.open"] }),
  ).toBeTruthy();
  expect(screen.getByText(en["sched.held.confirmChoosesWhen"])).toBeTruthy();
});

// The row says what the Send anyway came to: the message went, or another
// tab had already sent it.
it.each([
  ["sent", 201, { id: "act-1" }, en["directSend.queued"]],
  [
    "already sent",
    409,
    { code: "already_sent", title: "Conflict", status: 409 },
    en["directSend.alreadySent"],
  ],
])(
  "tells the sender a held Send anyway was %s",
  async (_case, status, body, said) => {
    const reviewId = "019f7e65-fbf7-7114-b114-40af4af63af0";
    const user = userEvent.setup();
    mount(
      [{ ...HELD, review_id: reviewId, review_actions: ["direct_send"] }],
      allowedPreview,
      [],
      {
        [`GET /communication-reviews/${reviewId}`]: () =>
          Response.json({
            id: reviewId,
            state: "needs_context",
            reason_code: "consent_withdrawn",
            refusals: [],
            warning: { version: "override-v2", text: "The refusal stands." },
          }),
        [`POST /communication-reviews/${reviewId}/direct-send`]: () =>
          Response.json(body, { status }),
      },
    );
    await openTab(user, /^Needs attention/);
    await user.click(
      await screen.findByRole("button", { name: en["directSend.open"] }),
    );
    await user.click(await screen.findByRole("checkbox"));
    await user.type(screen.getByLabelText(/^explanation$/i), "They asked.");
    await user.click(screen.getByRole("button", { name: /send email/i }));
    expect(await screen.findByText(said)).toBeTruthy();
  },
);

// The id alone is a pointer, never permission: without the server's action
// the row offers nothing to press.
it("offers no confirm on a review the reader may only read", async () => {
  const user = userEvent.setup();
  mount([{ ...HELD, review_id: "019f7e65-fbf7-7114-b114-40af4af63af0" }]);
  await openTab(user, /^Needs attention/);
  await screen.findByText(/ops@acme\.test and 2 more/);
  expect(
    screen.queryByRole("button", { name: en["directSend.open"] }),
  ).toBeNull();
  expect(screen.queryByText(en["sched.held.confirmChoosesWhen"])).toBeNull();
});

it("counts the recipients it is not listing", async () => {
  const user = userEvent.setup();
  mount([HELD]);
  await openTab(user, /^Needs attention/);
  expect(await screen.findByText(/ops@acme\.test and 2 more/)).toBeTruthy();
});

it("offers no verb on a message that has already gone", async () => {
  const user = userEvent.setup();
  mount([SENT]);
  await openTab(user, /^History/);
  expect(await screen.findByText("Sent")).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Reschedule/ })).toBeNull();
  expect(screen.queryByRole("button", { name: /Delete/ })).toBeNull();
});

// A refused channel reply is held for Send anyway on its review. The mail
// composer cannot carry it, so it offers neither Edit nor Reschedule.
it("names a held channel reply and offers only its review and Delete", async () => {
  const user = userEvent.setup();
  mount([
    {
      ...HELD,
      held_reason: "send_refused",
      subject: "",
      to: [],
      channel_provider: "telegram",
    },
  ]);
  await openTab(user, /^Needs attention/);
  expect(await screen.findByText(en["sched.channelReply"])).toBeTruthy();
  expect(screen.getByText(en["sched.channelReplyTo"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Reschedule/ })).toBeNull();
  expect(screen.queryByRole("button", { name: /^Edit/ })).toBeNull();
  expect(screen.getByRole("button", { name: /Delete/ })).toBeTruthy();
});

it("names the zone a moment was picked in when it is not the reader's", async () => {
  mount([{ ...WAITING, scheduled_tz: OTHER_ZONE }]);
  const named = await screen.findByText(/^\(.+ in .+ Time · UTC[+-]\d.*\)$/);
  expect(named.textContent).not.toContain(OTHER_ZONE);
});

// A row under a day heading is read on the reader's calendar. In another zone
// the same instant can sit on a different date, so the row keeps its date.
it("keeps the date on a row picked in another zone", async () => {
  mount([{ ...WAITING, scheduled_tz: OTHER_ZONE }]);
  const moment = await screen.findByText(/^\(.+ in .+ Time · UTC[+-]\d.*\)$/);
  expect(moment.parentElement?.textContent).toMatch(/\d{2}\/\d{2}\/\d{4}/);
});

it("stays silent about the zone when it is the reader's own", async () => {
  mount([WAITING]);
  await screen.findByText("The renewal quote");
  expect(screen.queryByText(new RegExp(`in ${readerZone}`))).toBeNull();
});

it.each(["Etc/GMT-1", "Etc/GMT+5", "GMT", "+01:00"])(
  "keeps the list up when the wire names %s, which Intl resolves but the formatter refuses",
  async (offsetZone) => {
    // The row's fallback used to ask Intl whether the name RESOLVED, and every
    // one of these does — so the fallback accepted them and the formatter one
    // line later threw on the same value, unmounting the whole list over one
    // row. That is the exact failure the fallback exists to prevent, and it was
    // reachable from wire data: `scheduled_tz` is a string the server chooses.
    mount([
      { ...WAITING, scheduled_tz: offsetZone },
      { ...WAITING, id: "other", subject: "The follow-up" },
    ]);
    // Both rows drawn, not a blank screen.
    expect(await screen.findByText("The renewal quote")).toBeTruthy();
    expect(await screen.findByText("The follow-up")).toBeTruthy();
    // And the moment falls back to the reader's own zone rather than claiming
    // the offset: a zone this product will not render is not one it may name.
    //
    // Matched as literal TEXT, not through a RegExp built from the zone. Two of
    // these four names carry a `+`, which a regular expression reads as an
    // operator — `/in +01:00/` means "in" then one-or-more spaces, so it cannot
    // match the string it was built from and the assertion passes over anything
    // at all. A negative assertion that cannot fail is indistinguishable from
    // one that holds.
    expect(
      screen.queryByText(
        (_, element) =>
          element?.children.length === 0 &&
          (element.textContent ?? "").includes(offsetZone),
      ),
    ).toBeNull();
  },
);

it("pins a move to the version the row was drawn from", async () => {
  const user = userEvent.setup();
  const { calls } = mount([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  const day = screen.getByRole("textbox", { name: /^New day for/ });
  const time = screen.getByRole("textbox", { name: /^New time for/ });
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
  const { calls } = mount([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(screen.getByRole("button", { name: /Tomorrow morning/ }));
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
  const { calls } = mount([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.clear(screen.getByLabelText(/New time for/));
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
  const { calls } = mount([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  const day = screen.getByRole("textbox", { name: /^New day for/ });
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

it("asks before deleting a message, and sends nothing if the reader declines", async () => {
  const user = userEvent.setup();
  const { calls } = mount([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Delete: / }));
  expect(screen.getByText(en["sched.deleteTitle"])).toBeTruthy();
  expect(screen.getByText(en["sched.deleteBody"])).toBeTruthy();
  await user.keyboard("{Escape}");
  expect(calls.some((call) => call.method === "POST")).toBe(false);
});

it("deletes the message on confirm", async () => {
  const user = userEvent.setup();
  const { calls } = mount([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Delete: / }));
  await user.click(
    screen.getByRole("button", { name: en["sched.deleteConfirm"] }),
  );
  const cancel = calls.find((call) => call.method === "POST");
  expect(cancel?.path).toBe(`/v1/scheduled-sends/${WAITING.id}/cancel`);
});

it("tells the reader to read the list again when the row is not the row on the server", async () => {
  const user = userEvent.setup();
  mountRefusing([WAITING], "PATCH");
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(screen.getByRole("button", { name: en["sched.moveSave"] }));
  expect(await screen.findByText(/List out of date/)).toBeTruthy();
  expect(screen.getByRole("button", { name: "Reload" })).toBeTruthy();
  // The raw server detail is the one thing that must not reach the reader: it
  // names a row version, which says nothing about what to do next.
  expect(screen.queryByText(/is not the current version/)).toBeNull();
});

// The three moments a rep most often wants are one press, and each is written
// as the instant it names in the reader's own zone.
it("moves a message to tomorrow morning in one press", async () => {
  const user = userEvent.setup();
  const { calls } = mount([WAITING]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  await user.click(screen.getByRole("button", { name: /Tomorrow morning/ }));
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

it("says the day a message goes out in words when it is tomorrow", async () => {
  mount([WAITING]);
  expect(await screen.findByText(/^Tomorrow · /)).toBeTruthy();
});

it("narrows to the messages that need attention and hides the timeline", async () => {
  const user = userEvent.setup();
  mount([WAITING, HELD]);
  await openTab(user, /^Needs attention/);
  expect(screen.getByText("The follow-up")).toBeTruthy();
  expect(screen.queryByText("The renewal quote")).toBeNull();
});

it("says nothing is scheduled once, and offers the way to write one", async () => {
  mount([], allowedPreview, [
    { id: "m1", provider: "gmail", status: "connected", can_backfill: true },
  ]);
  expect(await screen.findByText(en["sched.empty"])).toBeTruthy();
  const write = await screen.findByRole("link", { name: en["sched.write"] });
  expect(write.getAttribute("href")).toMatch(/#\/contacts$/);
  // One heading for the empty page, not one per group.
  expect(screen.getAllByRole("heading", { level: 2 })).toHaveLength(1);
  expect(screen.getByText(en["sched.writeHow"])).toBeTruthy();
});

it("offers no way to write a message without a mailbox to send from", async () => {
  mount([]);
  expect(await screen.findByText(en["sched.empty"])).toBeTruthy();
  expect(screen.queryByRole("link", { name: en["sched.write"] })).toBeNull();
});

// The queue says WHOSE decision stopped a message, in the composer's words.
//
// The held reason names a gate; this names the contact. A rep reading "consent
// withdrawn" has to decide whether to move the message or give up on it, and
// only "she asked us to stop, and nobody here can lift that" answers that.
it("names who decided against a held message, and that nobody may lift it", async () => {
  const anchored = {
    ...WAITING,
    to: ["anna@acme.test"],
    anchor_activity_id: "019f7e65-fbf7-7114-b114-40af4af63af0",
  };
  const { calls } = mount([anchored], (addresses) =>
    refusedPreview(addresses[0] ?? "", {
      reason_code: "marketing_objection",
      decided_by: "subject",
    }),
  );

  expect(await screen.findByText(/objected to marketing/i)).toBeInTheDocument();
  // Asked against the thread the message will join, about the addressee it
  // names: the same question the fire will ask.
  const asked = calls.find((call) => call.path.endsWith(":preview"));
  expect(asked?.path).toBe(
    "/v1/activities/019f7e65-fbf7-7114-b114-40af4af63af0/send-email:preview",
  );
  expect(previewedAddresses(asked?.body)).toEqual(["anna@acme.test"]);
});

// A message that already went, or was withdrawn, is not asked about: nothing
// about it will change on its own, and a verdict on it is noise.
it("asks nothing about a message that is no longer going to send", async () => {
  const user = userEvent.setup();
  const { calls } = mount([
    { ...SENT, anchor_activity_id: "019f7e65-fbf7-7114-b114-40af4af63af0" },
  ]);
  await openTab(user, /^History/);
  await screen.findByText("Last week's summary");
  expect(calls.some((call) => call.path.endsWith(":preview"))).toBe(false);
});

// The row asks the engine with the countries the sender stated, as the send
// does. Without them the preview judges the recipient under the record's country.
it("passes the recorded recipient countries to the row's preview", async () => {
  const { calls } = mount([
    {
      ...WAITING,
      anchor_activity_id: "019f7e65-fbf7-7114-b114-40af4af63af0",
      recipient_countries: [{ address: "ceo@acme.test", country: "DE" }],
    },
  ]);
  await screen.findByText("The renewal quote");
  await vi.waitFor(() =>
    expect(calls.some((call) => call.path.endsWith(":preview"))).toBe(true),
  );
  const asked = calls.find((call) => call.path.endsWith(":preview"));
  expect(asked?.body).toMatchObject({
    recipient_countries: [{ address: "ceo@acme.test", country: "DE" }],
  });
});

it("shows the exact date, time and zone before a reschedule is confirmed", async () => {
  const user = userEvent.setup();
  mount([{ ...WAITING, scheduled_tz: OTHER_ZONE }]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  const day = screen.getByRole("textbox", { name: /^New day for/ });
  await user.clear(day);
  await user.type(day, "02/09/2026");
  const time = screen.getByRole("textbox", { name: /^New time for/ });
  await user.clear(time);
  await user.type(time, "08:30");
  await user.tab();
  const line = await screen.findByText(/^Will send /);
  // The moment is named in the message's own zone, offset included.
  expect(line.textContent).toMatch(/08:30/);
  expect(line.textContent).toMatch(/UTC[+-]\d/);
});

// A stored zone this page cannot draw (a fixed offset) falls back to the
// reader's, so the stored wall clock would name another instant there.
it("prefills the picker with the message's own instant when its zone cannot be drawn", async () => {
  const user = userEvent.setup();
  const at = "2026-09-01T07:00:00Z";
  const readerTime = localDateTimeValue(at, readerZone).split("T")[1];
  const fixed = readerTime === "09:00" ? "Etc/GMT+5" : "Etc/GMT-2";
  const storedWall =
    fixed === "Etc/GMT-2" ? "2026-09-01T09:00" : "2026-09-01T02:00";
  mount([
    {
      ...WAITING,
      scheduled_at: at,
      scheduled_tz: fixed,
      scheduled_intent: { wall_clock: storedWall, timezone: fixed },
    },
  ]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  expect(screen.getByRole("textbox", { name: /^New time for/ })).toHaveProperty(
    "value",
    readerTime,
  );
});

it("starts an overdue message's picker empty, ready for a new choice", async () => {
  const user = userEvent.setup();
  mount([{ ...WAITING, scheduled_at: "2026-08-30T07:00:00Z" }]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  expect(screen.getByRole("textbox", { name: /^New day for/ })).toHaveProperty(
    "value",
    "",
  );
  expect(screen.getByRole("textbox", { name: /^New time for/ })).toHaveProperty(
    "value",
    "",
  );
});

it("tells a held row's reason once and names the recipient the dialog names", async () => {
  const reviewId = "019f7e65-fbf7-7114-b114-40af4af63af0";
  const user = userEvent.setup();
  const { calls } = mount(
    [
      {
        ...HELD,
        to: ["anna@acme.test"],
        review_id: reviewId,
        review_actions: ["direct_send"],
      },
    ],
    allowedPreview,
    [],
    {
      [`GET /communication-reviews/${reviewId}`]: () =>
        Response.json({
          id: reviewId,
          state: "needs_context",
          reason_code: "consent_withdrawn",
          refusals: [
            {
              address: "anna@acme.test",
              reason_code: "marketing_objection",
              can_be_overruled: true,
            },
          ],
          warning: { version: "override-v2", text: "The refusal stands." },
        }),
    },
  );
  await openTab(user, /^Needs attention/);
  // The review's recipient is on the row, from the review the dialog reads.
  const onRow = await screen.findAllByText("anna@acme.test");
  expect(onRow.length).toBeGreaterThan(0);
  expect(screen.getByText(en["sched.retryNote"])).toBeTruthy();
  // No live preview beside the hold's own reason.
  expect(calls.some((call) => call.path.endsWith(":preview"))).toBe(false);
  await user.click(
    await screen.findByRole("button", { name: en["directSend.open"] }),
  );
  const dialog = await screen.findByRole("dialog");
  expect(dialog.textContent).toContain("anna@acme.test");
});
