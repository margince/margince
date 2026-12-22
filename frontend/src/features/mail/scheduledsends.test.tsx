/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { localDateTimeValue } from "../../format/calendarday";
import { en } from "../../i18n/en";
import {
  mountQueue,
  picker,
  readerZone,
  type Send,
  WAITING,
} from "../../testing/scheduledsends.testkit";
import {
  allowedPreview,
  previewedAddresses,
  refusedPreview,
} from "../../testing/sendpermission.testkit";

const ATTENTION = new RegExp(`^${en["sched.view.attention"]}`);
const OTHER_ZONE = readerZone === "Asia/Tokyo" ? "Europe/Berlin" : "Asia/Tokyo";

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

async function openRowMenu(
  user: ReturnType<typeof userEvent.setup>,
  subject: string,
) {
  await user.click(
    await screen.findByRole("button", { name: `Actions for ${subject}` }),
  );
}

/** Opens a tab by its name, which carries its count. */
async function openTab(user: ReturnType<typeof userEvent.setup>, name: RegExp) {
  await user.click(await screen.findByRole("button", { name }));
}

it("cuts the queue into three tabs and says why a held message stopped", async () => {
  const user = userEvent.setup();
  mountQueue([SENT, WAITING, HELD]);
  expect(await screen.findByText("The renewal quote")).toBeTruthy();
  expect(screen.queryByText("The follow-up")).toBeNull();
  expect(screen.queryByText("Last week's summary")).toBeNull();
  await openTab(user, ATTENTION);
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
  mountQueue([WAITING, sending, HELD, failed, SENT]);
  await screen.findByText("The renewal quote");
  for (const [name, rows] of [
    [/^Upcoming.*2/, ["The renewal quote", "On its way"]],
    [
      new RegExp(`^${en["sched.view.attention"]}.*2`),
      ["The follow-up", "Never left"],
    ],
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
  mountQueue([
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
  mountQueue([PARKED]);
  await openTab(user, ATTENTION);
  expect(
    screen.getByText(`Not sent. ${en["deliveryReason.footer"]}`),
  ).toBeTruthy();
  expect(screen.queryByText(/not authorized/)).toBeNull();
});

it("sends a parked message again from its row", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([PARKED], allowedPreview, [], {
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
  await openTab(user, ATTENTION);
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
  const { calls } = mountQueue([PARKED]);
  await openTab(user, ATTENTION);
  await user.click(
    screen.getByRole("button", { name: "Actions for Never left" }),
  );
  await user.click(
    await screen.findByRole("button", { name: "Discard: Never left" }),
  );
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
  mountQueue([{ ...PARKED, can_send_again: false }]);
  await openTab(user, ATTENTION);
  expect(screen.getByText(en["sched.noSendAgain"])).toBeTruthy();
  expect(screen.queryByText(/already sent again/)).toBeNull();
  expect(screen.queryByRole("button", { name: /^Send again/ })).toBeNull();
  expect(
    screen.getByRole("button", { name: "Actions for Never left" }),
  ).toBeTruthy();
});

it("files a discarded message in History as not sent", async () => {
  const user = userEvent.setup();
  mountQueue([{ ...PARKED, status: "cancelled", can_send_again: false }]);
  await openTab(user, /^History.*1/);
  expect(screen.getByText(en["sched.status.notSent"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: /^Actions for/ })).toBeNull();
});

it("words a delivery the provider never confirmed as unconfirmed, never as not sent", async () => {
  const user = userEvent.setup();
  mountQueue([
    {
      ...PARKED,
      delivery_outcome: "the provider never confirmed",
      delivery_reason_code: "outcome_unknown",
    },
  ]);
  await openTab(user, ATTENTION);
  expect(
    screen.getByText(`Not confirmed. ${en["deliveryReason.outcomeUnknown"]}`),
  ).toBeTruthy();
  expect(screen.getByText(en["sched.status.unconfirmed"])).toBeTruthy();
  expect(screen.queryByText(/^Not sent/)).toBeNull();
  expect(screen.queryByText(en["sched.status.parked"])).toBeNull();
});

it("tells the sender a discarded unconfirmed message is filed as not confirmed", async () => {
  const user = userEvent.setup();
  mountQueue([{ ...PARKED, delivery_reason_code: "outcome_unknown" }]);
  await openTab(user, ATTENTION);
  await user.click(
    screen.getByRole("button", { name: "Actions for Never left" }),
  );
  await user.click(
    await screen.findByRole("button", { name: "Discard: Never left" }),
  );
  expect(screen.getByText(en["sched.discardBodyUnconfirmed"])).toBeTruthy();
  expect(screen.queryByText(en["sched.discardBody"])).toBeNull();
});

it("names Replace token for a Telegram reply whose bot token was refused", async () => {
  const user = userEvent.setup();
  mountQueue([
    {
      ...PARKED,
      channel_provider: "telegram",
      delivery_reason_code: "connection_rejected",
    },
  ]);
  await openTab(user, ATTENTION);
  expect(
    screen.getByText(`Not sent. ${en["deliveryReason.connectionRejectedBot"]}`),
  ).toBeTruthy();
  expect(screen.queryByText(/mailbox/)).toBeNull();
});

it("files a discarded unconfirmed message in History as not confirmed", async () => {
  const user = userEvent.setup();
  mountQueue([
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

it("leads a History row with the moment it was sent, and opens no copy it does not have", async () => {
  const user = userEvent.setup();
  mountQueue([{ ...SENT, sent_at: "2026-09-01T07:05:41Z" }]);
  await openTab(user, /^History/);
  const row = (await screen.findByText(SENT.subject)).closest(
    ".scheduledsends-send",
  );
  expect(row?.querySelector("time")?.getAttribute("datetime")).toBe(
    "2026-09-01T07:05:41Z",
  );
  expect(row?.textContent).toContain(en["sched.status.sent"]);
  expect(screen.queryByRole("button", { name: /^Open sent copy/ })).toBeNull();
});

// A reason this build has no words for prints nothing: the row's own sentence
// stands alone rather than beside a reason nobody can act on.
it("prints no held reason for a reason this build does not know", async () => {
  const user = userEvent.setup();
  mountQueue([{ ...HELD, held_reason: "a_reason_from_a_later_release" }]);
  await openTab(user, ATTENTION);
  await screen.findByText(/ops@acme\.test and 2 more/);
  expect(document.querySelector(".scheduledsends-note")).toBeNull();
  expect(screen.queryByText(en["common.unknownValue"])).toBeNull();
});

// A held message whose refusal opened a review offers the confirm the server
// says this reader may make, and says that confirming sends it now.
it("offers the review a held message's refusal opened", async () => {
  const user = userEvent.setup();
  mountQueue([
    {
      ...HELD,
      review_id: "019f7e65-fbf7-7114-b114-40af4af63af0",
      review_actions: ["direct_send"],
    },
  ]);
  await openTab(user, ATTENTION);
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
    mountQueue(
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
    await openTab(user, ATTENTION);
    await user.click(
      await screen.findByRole("button", { name: en["directSend.open"] }),
    );
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("checkbox"),
    );
    await user.type(screen.getByLabelText(/^explanation$/i), "They asked.");
    await user.click(screen.getByRole("button", { name: /send email/i }));
    expect(await screen.findByText(said)).toBeTruthy();
  },
);

// The id alone is a pointer, never permission: without the server's action
// the row offers nothing to press.
it("offers no confirm on a review the reader may only read", async () => {
  const user = userEvent.setup();
  mountQueue([{ ...HELD, review_id: "019f7e65-fbf7-7114-b114-40af4af63af0" }]);
  await openTab(user, ATTENTION);
  await screen.findByText(/ops@acme\.test and 2 more/);
  expect(
    screen.queryByRole("button", { name: en["directSend.open"] }),
  ).toBeNull();
  expect(screen.queryByText(en["sched.held.confirmChoosesWhen"])).toBeNull();
});

it("counts the recipients it is not listing", async () => {
  const user = userEvent.setup();
  mountQueue([HELD]);
  await openTab(user, ATTENTION);
  expect(await screen.findByText(/ops@acme\.test and 2 more/)).toBeTruthy();
});

it("offers no verb on a message that has already gone", async () => {
  const user = userEvent.setup();
  mountQueue([SENT]);
  await openTab(user, /^History/);
  expect(await screen.findByText("Sent")).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Reschedule/ })).toBeNull();
  expect(screen.queryByRole("button", { name: /Delete/ })).toBeNull();
});

// A refused channel reply is held for Send anyway on its review. The mail
// composer cannot carry it, so it offers neither Edit nor Reschedule.
it("names a held channel reply and offers only its review and Delete", async () => {
  const user = userEvent.setup();
  mountQueue([
    {
      ...HELD,
      held_reason: "send_refused",
      subject: "",
      to: [],
      channel_provider: "telegram",
    },
  ]);
  await openTab(user, ATTENTION);
  expect(await screen.findByText(en["sched.channelReply"])).toBeTruthy();
  expect(screen.getByText(en["sched.channelReplyTo"])).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Reschedule/ })).toBeNull();
  await user.click(
    screen.getByRole("button", {
      name: `Actions for ${en["sched.channelReply"]}`,
    }),
  );
  expect(await screen.findByRole("button", { name: /Delete/ })).toBeTruthy();
  expect(screen.queryByRole("button", { name: /^Edit/ })).toBeNull();
});

it("names the zone a moment was picked in when it is not the reader's", async () => {
  mountQueue([{ ...WAITING, scheduled_tz: OTHER_ZONE }]);
  const named = await screen.findByText(/^.+ in .+ Time · UTC[+-]\d+$/);
  expect(named.textContent).not.toContain(OTHER_ZONE);
});

// A row under a day heading is read on the reader's calendar. In another zone
// the same instant can sit on a different day, so the note says the weekday.
it("names the weekday when the other zone's calendar is a day off", async () => {
  const farZone =
    readerZone === "Pacific/Kiritimati"
      ? "Pacific/Pago_Pago"
      : "Pacific/Kiritimati";
  mountQueue([
    { ...WAITING, scheduled_at: "2026-09-01T10:00:00Z", scheduled_tz: farZone },
  ]);
  const note = await screen.findByText(/ in .+ · UTC[+-]\d+$/);
  expect(note.textContent).toMatch(/^[A-Z][a-z]{2} \d{2}:\d{2} in /);
});

it("stays silent about the zone when it is the reader's own", async () => {
  mountQueue([WAITING]);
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
    mountQueue([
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

it("asks before deleting a message, names it, and sends nothing if the reader declines", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await openRowMenu(user, WAITING.subject);
  await user.click(await screen.findByRole("button", { name: /Delete: / }));
  const dialog = await screen.findByRole("dialog");
  expect(screen.getByText(en["sched.deleteTitle"])).toBeTruthy();
  expect(screen.getByText(en["sched.deleteBody"])).toBeTruthy();
  expect(dialog.textContent).toContain(WAITING.subject);
  expect(dialog.textContent).toContain("To ceo@acme.test · ");
  await user.keyboard("{Escape}");
  expect(calls.some((call) => call.method === "POST")).toBe(false);
});

it("deletes the message on confirm", async () => {
  const user = userEvent.setup();
  const { calls } = mountQueue([WAITING]);
  await openRowMenu(user, WAITING.subject);
  await user.click(await screen.findByRole("button", { name: /Delete: / }));
  await user.click(
    screen.getByRole("button", { name: en["sched.deleteConfirm"] }),
  );
  const cancel = calls.find((call) => call.method === "POST");
  expect(cancel?.path).toBe(`/v1/scheduled-sends/${WAITING.id}/cancel`);
});

it("says the day a message goes out in words when it is tomorrow", async () => {
  // Today and tomorrow are the reader's calendar days, so both are built there.
  vi.setSystemTime(new Date(2026, 7, 31, 12));
  mountQueue([
    { ...WAITING, scheduled_at: new Date(2026, 8, 1, 9).toISOString() },
  ]);
  expect(
    await screen.findByRole("heading", { name: /^Tomorrow · / }),
  ).toBeTruthy();
});

it("narrows to the messages that need attention and hides the timeline", async () => {
  const user = userEvent.setup();
  mountQueue([WAITING, HELD]);
  await openTab(user, ATTENTION);
  expect(screen.getByText("The follow-up")).toBeTruthy();
  expect(screen.queryByText("The renewal quote")).toBeNull();
});

it("says nothing is scheduled once, and offers the way to write one", async () => {
  mountQueue([], allowedPreview, [
    { id: "m1", provider: "gmail", status: "connected", can_backfill: true },
  ]);
  expect(await screen.findByText(en["sched.empty"])).toBeTruthy();
  const write = await screen.findByRole("link", { name: en["sched.write"] });
  expect(write.getAttribute("href")).toMatch(/#\/contacts$/);
  // One heading for the empty page, not one per group.
  expect(screen.getAllByRole("heading", { level: 2 })).toHaveLength(1);
  expect(screen.getByText(en["sched.writeHow"])).toBeTruthy();
});

it("sends the reader to connect a mailbox when there is none to send from", async () => {
  mountQueue([]);
  expect(await screen.findByText(en["sched.noMailbox"])).toBeTruthy();
  const connect = screen.getByRole("link", {
    name: en["compose.mailboxNotConnectedGoto"],
  });
  expect(connect.getAttribute("href")).toMatch(/#\/settings\/connections$/);
  expect(screen.queryByRole("link", { name: en["sched.write"] })).toBeNull();
});

// The queue says WHOSE decision stopped a message, in the composer's words.
//
// The held reason names a gate; this names the contact. A rep reading "consent
// withdrawn" has to decide whether to move the message or give up on it, and
// only "she asked us to stop, and nobody here can lift that" answers that.
it("names who decided against a held message, and that nobody may lift it", async () => {
  const user = userEvent.setup();
  const anchored = {
    ...WAITING,
    to: ["anna@acme.test"],
    anchor_activity_id: "019f7e65-fbf7-7114-b114-40af4af63af0",
  };
  const { calls } = mountQueue([anchored], (addresses) =>
    refusedPreview(addresses[0] ?? "", {
      reason_code: "marketing_objection",
      decided_by: "subject",
    }),
  );

  // The row says it in one line; who decided waits behind that line.
  const line = await screen.findByRole("button", {
    name: en["sendPermission.refused"],
  });
  expect(
    screen.queryByText(
      new RegExp(en["consent.stopKind.marketing_objection"], "i"),
    ),
  ).toBeNull();
  await user.click(line);
  expect(
    await screen.findByText(
      new RegExp(en["consent.stopKind.marketing_objection"], "i"),
    ),
  ).toBeInTheDocument();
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
  const { calls } = mountQueue([
    { ...SENT, anchor_activity_id: "019f7e65-fbf7-7114-b114-40af4af63af0" },
  ]);
  await openTab(user, /^History/);
  await screen.findByText("Last week's summary");
  expect(calls.some((call) => call.path.endsWith(":preview"))).toBe(false);
});

// The row asks the engine with the countries the sender stated, as the send
// does. Without them the preview judges the recipient under the record's country.
it("passes the recorded recipient countries to the row's preview", async () => {
  const { calls } = mountQueue([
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

it("tells a held row's reason once and names the recipient the dialog names", async () => {
  const reviewId = "019f7e65-fbf7-7114-b114-40af4af63af0";
  const user = userEvent.setup();
  const { calls } = mountQueue(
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
  await openTab(user, ATTENTION);
  // The review's recipient is on the row, from the review the dialog reads.
  const onRow = await screen.findAllByText("anna@acme.test");
  expect(onRow.length).toBeGreaterThan(0);
  // No live preview beside the hold's own reason.
  expect(calls.some((call) => call.path.endsWith(":preview"))).toBe(false);
  await user.click(
    await screen.findByRole("button", { name: en["directSend.open"] }),
  );
  const dialog = await screen.findByRole("dialog");
  expect(dialog.textContent).toContain("anna@acme.test");
});

it("shows the exact date, time and zone before a reschedule is confirmed", async () => {
  const user = userEvent.setup();
  mountQueue([{ ...WAITING, scheduled_tz: OTHER_ZONE }]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  const day = picker().getByRole("textbox", {
    name: en["compose.scheduleDate"],
  });
  await user.clear(day);
  await user.type(day, "02/09/2026");
  const time = picker().getByRole("textbox", {
    name: en["compose.scheduleTime"],
  });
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
  mountQueue([
    {
      ...WAITING,
      scheduled_at: at,
      scheduled_tz: fixed,
      scheduled_intent: { wall_clock: storedWall, timezone: fixed },
    },
  ]);
  await user.click(await screen.findByRole("button", { name: /Reschedule: / }));
  expect(
    picker().getByRole("textbox", { name: en["compose.scheduleTime"] }),
  ).toHaveProperty("value", readerTime);
});

it("calls out held messages above the tabs and opens them in one press", async () => {
  const user = userEvent.setup();
  mountQueue([WAITING, HELD]);
  expect(
    await screen.findByText(
      en["sched.attentionTitle_one"].replace("{count}", "1"),
    ),
  ).toBeTruthy();
  await user.click(
    screen.getByRole("button", { name: en["sched.attentionReview"] }),
  );
  expect(await screen.findByText(HELD.subject)).toBeTruthy();
  expect(screen.queryByText(WAITING.subject)).toBeNull();
  expect(
    screen.queryByRole("button", { name: en["sched.attentionReview"] }),
  ).toBeNull();
});

it("says what an empty tab would hold, in that tab's words", async () => {
  const user = userEvent.setup();
  mountQueue([WAITING]);
  await openTab(user, /^History/);
  expect(await screen.findByText(en["sched.empty.history"])).toBeTruthy();
  await openTab(user, ATTENTION);
  expect(await screen.findByText(en["sched.empty.attention"])).toBeTruthy();
});

it("counts down to the next message in whole minutes, and in seconds only in its last minute", async () => {
  const inMs = (ms: number) => new Date(Date.now() + ms).toISOString();
  mountQueue([{ ...WAITING, scheduled_at: inMs(45 * 60_000 + 42_000) }]);
  const next = await screen.findByText(/^Next:/);
  expect(next.textContent).toMatch(/in 45m$/);
  cleanup();
  mountQueue([{ ...WAITING, scheduled_at: inMs(40_000) }]);
  expect((await screen.findByText(/^Next:/)).textContent).toMatch(/in 0m 40s$/);
});

it("reads each day's messages as one list", async () => {
  mountQueue([
    WAITING,
    {
      ...WAITING,
      id: "019f7e65-fbf7-7114-b114-40af4af63aeb",
      subject: "Second",
    },
  ]);
  const list = (await screen.findByText(WAITING.subject)).closest("ul");
  expect(list).not.toBeNull();
  expect(within(list as HTMLElement).getAllByRole("listitem")).toHaveLength(2);
});

it("groups History by week, newest first, and names each row's day", async () => {
  // Clock and rows sit on the reader's own calendar. A week and a weekday then
  // read the same in any zone the suite runs in.
  vi.setSystemTime(new Date(2026, 7, 31, 12));
  const user = userEvent.setup();
  const closed = (id: string, subject: string, sentAt: string): Send => ({
    ...SENT,
    id,
    subject,
    sent_at: sentAt,
  });
  mountQueue([
    closed(
      "019f7e65-fbf7-7114-b114-40af4af63af1",
      "Older",
      new Date(2026, 7, 10, 9).toISOString(),
    ),
    closed(
      "019f7e65-fbf7-7114-b114-40af4af63af2",
      "Monday",
      new Date(2026, 7, 31, 9).toISOString(),
    ),
    closed(
      "019f7e65-fbf7-7114-b114-40af4af63af3",
      "Friday",
      new Date(2026, 7, 28, 9).toISOString(),
    ),
  ]);
  await openTab(user, /^History/);
  const headings = (await screen.findAllByRole("heading", { level: 2 })).map(
    (heading) => heading.textContent,
  );
  expect(headings).toEqual([
    en["sched.week.this"],
    en["sched.week.last"],
    expect.stringMatching(/^Week of /),
  ]);
  const row = screen.getByText("Friday").closest(".scheduledsends-send");
  expect(row?.querySelector("time")?.textContent).toMatch(/^Fri/);
});

it("says the list is loading while the first read is out", async () => {
  mountQueue([], allowedPreview, [], {
    "GET /scheduled-sends": () => new Promise<Response>(() => {}),
  });
  expect(await screen.findByText(en["sched.loading"])).toBeTruthy();
});

it("says a refused move under the row it was made on", async () => {
  const user = userEvent.setup();
  const refusal = "The new time falls outside the sending window.";
  mountQueue(
    [
      WAITING,
      {
        ...SENT,
        status: "scheduled",
        id: "019f7e65-fbf7-7114-b114-40af4af63aeb",
        subject: "Another one",
      },
    ],
    allowedPreview,
    [],
    {
      [`PATCH /scheduled-sends/${WAITING.id}`]: () =>
        new Response(
          JSON.stringify({
            title: "Unprocessable",
            status: 422,
            detail: refusal,
          }),
          {
            status: 422,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
    },
  );
  await user.click(
    await screen.findByRole("button", {
      name: `${en["sched.move"]}: ${WAITING.subject}`,
    }),
  );
  await user.click(
    screen.getByRole("button", {
      name: new RegExp(en["compose.scheduleTomorrow"]),
    }),
  );
  const row = (await screen.findByText(refusal)).closest(
    ".scheduledsends-send",
  );
  expect(row?.textContent).toContain(WAITING.subject);
  expect(row?.textContent).not.toContain("Another one");
});
