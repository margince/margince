/** @vitest-environment happy-dom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { formatDateTime } from "../../format/format";
import { browserZone, wallClockIntent } from "../../format/timezone";
import { type Locale, LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  ChannelReplyProvider,
  type HostedComposer,
} from "../../lib/channelreply";
import { watchAddress } from "../../lib/router";
import {
  bookingConnection,
  bookingContact,
  bookingHours,
  bookingInvitation,
  bookingProfile,
  bookingSlots,
} from "../../testing/book.testkit";
import { meFixture } from "../../testing/mefixture";
import { BookingInviteScreen } from "./booking-invite";

// The composer is the boundary: the screen owes it what the message opens with.
const COMPOSER: HostedComposer = {
  reply: () => null,
  relink: () => null,
  compose: ({
    initialMessage,
    initialReason,
    entityType,
    entityId,
    initialDealId,
  }) => (
    <div
      role="dialog"
      aria-label="Compose"
      data-reason={initialReason}
      data-entity-type={entityType}
      data-entity-id={entityId}
      data-deal-id={initialDealId}
    >
      {initialMessage?.body}
    </div>
  ),
};

function mount(
  configured = true,
  horizon = 30,
  availability: (
    window: URLSearchParams,
  ) => typeof bookingSlots | components["schemas"]["Problem"] = () =>
    bookingSlots,
  hoursAnswer: unknown = bookingHours,
  // The contact as the server answers for it. Overridden by the case that asks
  // what an invite does for somebody with no live address.
  contactBody: Record<string, unknown> = {
    primary_email: "nina@brandt.example",
    emails: [{ email: "nina@brandt.example", is_primary: false }],
  },
  context: {
    openDealId?: string;
    replyActivityId?: string;
    dealId?: string;
    dealStatus?: string;
    stakeholder?: boolean;
    seatCurrent?: boolean;
    replyContactId?: string;
    beforeContextRead?: (path: string) => Promise<void>;
    locale?: Locale;
  } = {},
) {
  const params = new URLSearchParams();
  if (context.replyActivityId) params.set("activity", context.replyActivityId);
  if (context.dealId) params.set("deal", context.dealId);
  window.location.hash = `#/book/contact-${bookingContact.id}?${params}`;
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-09-27T06:00:00Z"));
  const proposals: unknown[] = [];
  const invitations: unknown[] = [];
  const paths: string[] = [];
  const windows: URLSearchParams[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      paths.push(path);
      if (path.endsWith("/360") || path.includes("/activities/")) {
        await context.beforeContextRead?.(path);
      }
      let body: unknown;
      if (path === "/v1/me") {
        body = meFixture({
          allow: { activity: ["read", "create"], contact: ["read", "update"] },
        });
      } else if (request.method === "POST" && path.endsWith("/invitations")) {
        invitations.push(await request.json());
        body = { ...bookingInvitation, id: "meeting-1" };
      } else if (request.method === "POST") {
        proposals.push(await request.json());
        body = {
          id: "proposal-1",
          url: "https://crm.example.test/#/book/proposal-private",
          expires_at: "2026-10-06T09:00:00Z",
        };
      } else if (path.endsWith("/connectors"))
        body = {
          data: [
            {
              ...bookingConnection,
              scopes: configured
                ? bookingConnection.scopes
                : ["https://www.googleapis.com/auth/calendar.readonly"],
            },
          ],
        };
      else if (path === "/v1/search")
        body = {
          data: [{ type: "contact", id: "contact-b", title: "Other buyer" }],
        };
      else if (path.endsWith("/360"))
        body = {
          contact: bookingContact,
          sections_omitted: [],
          deal_roles: {
            data:
              context.dealId &&
              context.stakeholder !== false &&
              path.includes(bookingContact.id)
                ? [
                    {
                      relationship_id: "rel-1",
                      deal_id: context.dealId,
                      role: "champion",
                      deal_status: context.dealStatus ?? "open",
                      seat_current: context.seatCurrent ?? true,
                    },
                  ]
                : [],
            page: { has_more: false },
          },
          commercial: {
            committee: [],
            related_deals: [],
            ...(context.openDealId
              ? {
                  deal: {
                    deal_id: context.openDealId,
                    title: "Open negotiation",
                  },
                }
              : {}),
          },
        };
      else if (path.includes("/activities/"))
        body = {
          id: context.replyActivityId,
          kind: "email",
          direction: "inbound",
          email_summary: {
            counterparty_contact_id:
              context.replyContactId ?? bookingContact.id,
          },
          links: [{ entity_type: "contact", entity_id: bookingContact.id }],
        };
      else if (path.includes("/contacts/"))
        body = { ...bookingContact, ...contactBody };
      else if (path.endsWith("/availability")) {
        windows.push(new URL(request.url).searchParams);
        const answer = availability(new URL(request.url).searchParams);
        if (!Array.isArray(answer))
          return new Response(JSON.stringify(answer), {
            status: 422,
            headers: { "content-type": "application/problem+json" },
          });
        body = { slots: answer, truncated: false };
      } else if (path.endsWith("/me/working-hours")) body = hoursAnswer;
      else
        body = {
          ...bookingProfile,
          horizon_days: horizon,
          provider: configured ? "gcal" : "",
        };
      return new Response(JSON.stringify(body), {
        status: 200,
        headers: { "content-type": "application/json" },
      });
    }),
  );
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial={context.locale ?? "en"}>
        <ChannelReplyProvider composer={COMPOSER}>
          <BookingInviteScreen contactId={bookingContact.id} />
        </ChannelReplyProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { proposals, invitations, paths, windows };
}

afterEach(() => {
  cleanup();
  window.location.hash = "";
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const slotName = (start: string) =>
  formatDateTime(start, "en", browserZone()).replace(/\s+/g, " ");

it("prefills the contact and saved details, then offers two picked times in one step", async () => {
  const user = userEvent.setup();
  const { proposals } = mount();
  expect(await screen.findByDisplayValue("nina@brandt.example")).toBeTruthy();
  expect(
    screen.getByRole("heading", { name: "Book a meeting with Nina Weber" }),
  ).toBeTruthy();
  expect(
    await screen.findByRole("button", { name: en["scheduling.pickTwo"] }),
  ).toHaveProperty("disabled", true);
  for (const slot of bookingSlots)
    await user.click(
      await screen.findByRole("button", { name: slotName(slot.start) }),
    );
  expect(screen.getByText("2 of 3")).toBeTruthy();
  await user.click(
    screen.getByRole("button", { name: "Review email · 2 times" }),
  );
  await waitFor(() => expect(proposals).toHaveLength(1));
  expect(proposals[0]).toMatchObject({
    contact_id: bookingContact.id,
    attendee_email: "nina@brandt.example",
    subject: bookingProfile.title,
    location: "",
    video_call: true,
    options: bookingSlots,
  });
  const email = await screen.findByRole("dialog", { name: "Compose" });
  expect(email.textContent).toContain(
    "https://crm.example.test/#/book/proposal-private",
  );
  expect(screen.getByText(/Link created/)).toBeTruthy();

  // The link carries what was proposed, so a change after it means another one.
  await user.type(screen.getByLabelText(en["scheduling.subject"]), "!");
  expect(screen.queryByText(/Link created/)).toBeNull();
  expect(screen.getByText(/so it gets a new link/)).toBeTruthy();
});

it("removes an offered time from the review list", async () => {
  const user = userEvent.setup();
  mount();
  await user.click(
    await screen.findByRole("button", {
      name: slotName(bookingSlots[0].start),
    }),
  );
  expect(screen.getByText("1 of 3")).toBeTruthy();
  await user.click(
    screen.getByRole("button", {
      name: `Remove ${formatDateTime(bookingSlots[0].start, "en", browserZone())}`,
    }),
  );
  expect(screen.getByText("0 of 3")).toBeTruthy();
  expect(screen.getByText(en["scheduling.pickOfferEmpty"])).toBeTruthy();
});

it("sends an agreed time as an invitation without a video link when switched off", async () => {
  const user = userEvent.setup();
  const { invitations } = mount();
  const entries = window.history.length;
  await user.click(
    await screen.findByRole("radio", { name: /Send an invite/ }),
  );
  await user.click(
    screen.getByRole("switch", { name: en["scheduling.videoGoogle"] }),
  );
  await user.click(screen.getByText(/^Details/));
  const location = screen.getByLabelText(en["scheduling.location"]);
  expect((location as HTMLInputElement).placeholder).toBe(
    en["scheduling.locationExample"],
  );
  expect(location.getAttribute("aria-describedby")).toBeNull();
  await user.clear(location);
  await user.type(location, "Office, Room 2");
  await user.click(
    await screen.findByRole("button", {
      name: slotName(bookingSlots[1].start),
    }),
  );
  await user.click(
    screen.getByRole("button", {
      name: `Send invite · ${formatDateTime(bookingSlots[1].start, "en", browserZone())}`,
    }),
  );
  await waitFor(() => expect(invitations).toHaveLength(1));
  expect(invitations[0]).toMatchObject({
    ...bookingSlots[1],
    start_intent: wallClockIntent(bookingSlots[1].start, browserZone()),
    location: "Office, Room 2",
    video_call: false,
  });
  await waitFor(() =>
    expect(window.location.hash).toBe("#/book/meeting-meeting-1"),
  );
  // In the form's place: Back must not offer to send it again.
  expect(window.history.length).toBe(entries);
});

it("shows the calendar setup step instead of times when no calendar can send invites", async () => {
  const { paths } = mount(false);
  expect(
    await screen.findByRole("link", { name: en["scheduling.openSettings"] }),
  ).toBeTruthy();
  expect(
    screen.getByText(/Set up calendars and availability in Settings/),
  ).toBeTruthy();
  expect(
    screen.getByRole("button", { name: en["scheduling.connectFirst"] }),
  ).toHaveProperty("disabled", true);
  expect(paths.some((path) => path.endsWith("/availability"))).toBe(false);
});

it("lets the guest pick for a personal link, showing the open times without asking for any", async () => {
  const user = userEvent.setup();
  const { proposals } = mount();
  const slot = slotName(bookingSlots[0].start);
  await user.click(await screen.findByRole("button", { name: slot }));
  await user.click(
    screen.getByRole("radio", { name: /Share a personal link/ }),
  );
  // The same week stays on screen as the times the guest will choose from,
  // and none of them is a time the host can pick.
  expect(
    screen.getByRole("heading", { name: en["scheduling.openTimes"] }),
  ).toBeTruthy();
  expect(screen.getByText(slot)).toBeTruthy();
  expect(screen.queryByRole("button", { name: slot })).toBeNull();
  expect(screen.getByText("Nina Weber picks the time")).toBeTruthy();
  // The link books a meeting of the length chosen here.
  await user.click(screen.getByRole("button", { name: "45 min" }));
  await user.click(
    screen.getByRole("button", { name: en["scheduling.createLinkReview"] }),
  );
  await waitFor(() => expect(proposals).toHaveLength(1));
  expect(proposals[0]).toMatchObject({ options: [], duration_minutes: 45 });
});

it("stops at the booking horizon when paging forward by week", async () => {
  const user = userEvent.setup();
  mount(true, 10);
  const next = await screen.findByRole("button", { name: "Next week" });
  expect(next).toHaveProperty("disabled", false);
  await user.click(next);
  expect(
    await screen.findByRole("button", { name: "Next week" }),
  ).toHaveProperty("disabled", true);
  expect(
    screen.getByRole("button", { name: en["scheduling.previousWeek"] }),
  ).toHaveProperty("disabled", false);
});
it("says in German that a busy week has no free time, finds later times, and stops at the horizon", async () => {
  const user = userEvent.setup();
  let calls = 0;
  const { windows } = mount(
    true,
    30,
    () => (++calls === 1 ? [] : bookingSlots),
    bookingHours,
    undefined,
    { locale: "de" },
  );
  expect((await screen.findAllByText("Keine freie Zeit"))[0]).toBeTruthy();

  await user.click(
    screen.getByRole("button", { name: "Nächste freie Zeiten suchen" }),
  );
  for (const slot of bookingSlots) {
    expect(
      await screen.findByRole("button", {
        name: formatDateTime(slot.start, "de", browserZone()).replace(
          /\s+/g,
          " ",
        ),
      }),
    ).toBeTruthy();
  }
  expect(windows).toHaveLength(2);
  expect(screen.getByRole("button", { name: "Nächste Woche" })).toHaveProperty(
    "disabled",
    false,
  );
  for (let week = 0; week < 4; week++) {
    await user.click(screen.getByRole("button", { name: "Nächste Woche" }));
  }
  expect(screen.getByRole("button", { name: "Nächste Woche" })).toHaveProperty(
    "disabled",
    true,
  );
});
it("searches beyond a busy month in bounded requests and finds November within a longer horizon", async () => {
  const user = userEvent.setup();
  let calls = 0;
  const novemberSlots = bookingSlots.map((slot) => ({
    start: slot.start.replace("2026-10-05", "2026-11-02"),
    end: slot.end.replace("2026-10-05", "2026-11-02"),
  }));
  const { windows } = mount(true, 90, () => (++calls < 3 ? [] : novemberSlots));
  await user.click(
    await screen.findByRole("button", { name: en["scheduling.findNext"] }),
  );
  await waitFor(() => expect(windows).toHaveLength(3));
  expect(
    await screen.findByRole("button", {
      name: slotName(novemberSlots[0].start),
    }),
  ).toBeTruthy();
  for (const window of windows) {
    const length =
      Date.parse(window.get("to") ?? "") - Date.parse(window.get("from") ?? "");
    expect(length).toBeGreaterThan(0);
    expect(length).toBeLessThanOrEqual(31 * 86400000);
  }
  expect(Date.parse(windows[2].get("from") ?? "")).toBeGreaterThan(
    Date.parse("2026-10-27"),
  );
});

it("finds a meeting crossing a search chunk boundary without losing it", async () => {
  const user = userEvent.setup();
  const start = "2026-10-28T05:45:00Z";
  const end = "2026-10-28T06:15:00Z";
  const { windows } = mount(true, 90, (window) =>
    Date.parse(window.get("from") ?? "") <= Date.parse(start) &&
    Date.parse(window.get("to") ?? "") >= Date.parse(end)
      ? [{ start, end }]
      : [],
  );
  await user.click(
    await screen.findByRole("button", { name: en["scheduling.findNext"] }),
  );
  expect(
    await screen.findByRole("button", { name: slotName(start) }),
  ).toBeTruthy();
  expect(windows).toHaveLength(3);
  expect(Date.parse(windows[2].get("from") ?? "")).toBe(
    Date.parse(windows[1].get("to") ?? "") - 30 * 60000,
  );
});
it("ends a forward search cleanly when the server's horizon ends before the browser's", async () => {
  const user = userEvent.setup();
  let count = 0;
  mount(true, 90, () =>
    ++count < 3
      ? []
      : {
          type: "about:blank",
          status: 422,
          code: "validation_error",
          details: {
            errors: [
              {
                field: "from",
                code: "booking_horizon",
                message: "Past horizon",
              },
            ],
          },
        },
  );
  await user.click(
    await screen.findByRole("button", { name: en["scheduling.findNext"] }),
  );
  expect(
    await screen.findByText(/No available times within the booking horizon/),
  ).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});

it("keeps the contact draft usable if the hours response is missing its required window", async () => {
  const user = userEvent.setup();
  mount(true, 30, () => bookingSlots, { chosen: false });
  const message = await screen.findByLabelText(en["scheduling.agenda"]);
  await user.type(message, "Keep this draft");
  expect(screen.getByDisplayValue("Keep this draft")).toBeTruthy();
  expect(await screen.findByDisplayValue("nina@brandt.example")).toBeTruthy();
});

// A contact every address of which is archived has no address the server will
// name, and an invite must not reach for the retired one. The rule used to live
// here, and read the only entry in `emails` whatever its state.
it("offers no address when the server names none", async () => {
  mount(true, 30, () => bookingSlots, bookingHours, {
    primary_email: null,
    emails: [{ email: "retired@brandt.example", is_primary: false }],
  });
  expect(
    await screen.findByRole("heading", {
      name: "Book a meeting with Nina Weber",
    }),
  ).toBeTruthy();
  expect(screen.queryByDisplayValue("retired@brandt.example")).toBeNull();
});

it.each([
  [{ openDealId: "d-1" }, "active_deal_followup", "contact", bookingContact.id],
  [{ dealId: "d-2" }, "active_deal_followup", "contact", bookingContact.id],
  [
    { replyActivityId: "mail-1" },
    "requested_followup",
    "contact",
    bookingContact.id,
  ],
  [{ dealId: "d-2", dealStatus: "lost" }, null, "contact", bookingContact.id],
  [{ dealId: "d-2", stakeholder: false }, null, "contact", bookingContact.id],
  [{ dealId: "d-2", seatCurrent: false }, null, "contact", bookingContact.id],
  [
    { replyActivityId: "mail-1", replyContactId: "other-contact" },
    null,
    "contact",
    bookingContact.id,
  ],
  [{}, null, "contact", bookingContact.id],
])(
  "presets the booking composer from %j",
  async (context, reason, entityType, entityId) => {
    const user = userEvent.setup();
    mount(true, 30, () => bookingSlots, bookingHours, {}, context);
    for (const slot of bookingSlots) {
      await user.click(
        await screen.findByRole("button", { name: slotName(slot.start) }),
      );
    }
    await user.click(
      screen.getByRole("button", { name: "Review email · 2 times" }),
    );
    const composer = await screen.findByRole("dialog", { name: "Compose" });
    await waitFor(() =>
      expect(composer.getAttribute("data-reason")).toBe(reason),
    );
    expect(composer.getAttribute("data-entity-type")).toBe(entityType);
    expect(composer.getAttribute("data-entity-id")).toBe(entityId);
  },
);

it.each([
  { dealId: "d-2", reason: "active_deal_followup", path: "/360" },
  {
    replyActivityId: "mail-1",
    reason: "requested_followup",
    path: "/activities/mail-1",
  },
])(
  "waits for booking context before opening the composer: %j",
  async (context) => {
    const user = userEvent.setup();
    let release = () => {};
    const loaded = new Promise<void>((resolve) => {
      release = resolve;
    });
    mount(
      true,
      30,
      () => bookingSlots,
      bookingHours,
      {},
      {
        ...context,
        beforeContextRead: async (path) => {
          if (path.endsWith(context.path)) await loaded;
        },
      },
    );
    for (const slot of bookingSlots) {
      await user.click(
        await screen.findByRole("button", { name: slotName(slot.start) }),
      );
    }
    const review = screen.getByRole("button", {
      name: "Review email · 2 times",
    });
    expect(review).toHaveProperty("disabled", true);
    expect(screen.queryByRole("dialog", { name: "Compose" })).toBeNull();
    release();
    await waitFor(() => expect(review).toHaveProperty("disabled", false));
    await user.click(review);
    const composer = await screen.findByRole("dialog", { name: "Compose" });
    await waitFor(() =>
      expect(composer.getAttribute("data-reason")).toBe(context.reason),
    );
  },
);

it("drops the starting deal when the booking contact changes", async () => {
  const user = userEvent.setup();
  mount(true, 30, () => bookingSlots, bookingHours, {}, { dealId: "d-2" });
  await user.type(
    await screen.findByRole("combobox", { name: en["scheduling.contact"] }),
    "Other",
  );
  await user.click(await screen.findByRole("option", { name: "Other buyer" }));
  for (const slot of bookingSlots) {
    await user.click(
      await screen.findByRole("button", { name: slotName(slot.start) }),
    );
  }
  await user.click(
    screen.getByRole("button", { name: "Review email · 2 times" }),
  );
  const composer = await screen.findByRole("dialog", { name: "Compose" });
  expect(composer.getAttribute("data-reason")).toBeNull();
  expect(composer.getAttribute("data-deal-id")).toBeNull();
  expect(composer.getAttribute("data-entity-id")).toBe("contact-b");
});

it.each([false, undefined])(
  "refuses a direct booking before proposal creation without attach rights: %s",
  async (attachable) => {
    const user = userEvent.setup();
    const { proposals } = mount(true, 30, () => bookingSlots, bookingHours, {
      attachable,
    });
    expect(await screen.findByText(en["contact.attachRefused"])).toBeTruthy();
    for (const slot of bookingSlots) {
      await user.click(
        await screen.findByRole("button", { name: slotName(slot.start) }),
      );
    }
    const review = screen.getByRole("button", {
      name: "Review email · 2 times",
    });
    expect(review).toHaveProperty("disabled", true);
    await user.click(review);
    expect(proposals).toHaveLength(0);
  },
);

it("closes onto the contact's meetings by going back when it was opened from them", async () => {
  const user = userEvent.setup();
  window.history.replaceState(
    null,
    "",
    `#/contacts/${bookingContact.id}/meetings`,
  );
  const stop = watchAddress(() => undefined);
  mount();
  // The traversal settles as a real step would land it. Left in flight, its
  // one-second fallback replaces the address in whichever test runs next.
  const go = vi
    .spyOn(globalThis.history, "go")
    .mockImplementation(() => globalThis.dispatchEvent(new Event("pageshow")));
  await user.click(await screen.findByRole("button", { name: "Close" }));
  expect(go.mock.calls).toEqual([[-1]]);
  go.mockRestore();
  stop();
});

it("closes onto the contact's meetings in place when it was opened elsewhere", async () => {
  const user = userEvent.setup();
  mount();
  const entries = window.history.length;
  await user.click(await screen.findByRole("button", { name: "Close" }));
  expect(window.location.hash).toBe(`#/contacts/${bookingContact.id}/meetings`);
  expect(window.history.length).toBe(entries);
});
