import { en } from "../../i18n/en";
/** @vitest-environment happy-dom */

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { formatTimeOfDay } from "../../format/format";
import { browserZone } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import {
  bookingConnection,
  bookingInvitation,
  bookingProfile,
  bookingSlots,
} from "../../testing/book.testkit";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { BookingScreen, PUBLIC_BOOKING_CONSENT } from "./book";

type Call = { method: string; path: string; body: unknown; key: string | null };
type Seat = { allow: GrantSpec };
const BOOKER: GrantSpec = { activity: ["read", "create"] };
// The seat is read on every /me answer, so a test can withdraw a grant mid-run.
function serve(fail = false, seat: Seat = { allow: BOOKER }) {
  const calls: Call[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      const body =
        request.method === "POST" ? await request.clone().json() : null;
      calls.push({
        method: request.method,
        path,
        body,
        key: request.headers.get("Idempotency-Key"),
      });
      const post = request.method === "POST";
      const reply = post
        ? fail
          ? {
              status: 409,
              title: "Slot no longer available",
              detail: "Choose another time.",
            }
          : {
              invitation: {
                ...bookingInvitation,
                management_token: "private-link",
              },
            }
        : path.endsWith("/v1/me")
          ? meFixture({ allow: seat.allow })
          : path.endsWith("/connectors")
            ? { data: [bookingConnection] }
            : path.endsWith("/calendars")
              ? []
              : path.endsWith("/availability")
                ? { slots: bookingSlots, truncated: false }
                : path.includes("/meeting/")
                  ? bookingInvitation
                  : bookingProfile;
      return new Response(JSON.stringify(reply), {
        status: post ? (fail ? 409 : 201) : 200,
        headers: { "content-type": "application/json" },
      });
    }),
  );
  return calls;
}
function mount(hostSlug?: string) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <BookingScreen hostSlug={hostSlug} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return client;
}
const asksProfile = (calls: Call[]) =>
  calls.some((call) => call.path.endsWith("/scheduling/profile"));
// The guest page lists the chosen day's times by their time alone; the day is
// the calendar's, and the first day with a free time is chosen for the guest.
const slotName = (index: number, zone = browserZone()) =>
  formatTimeOfDay(bookingSlots[index].start, "en", zone);
const CONFIRM = /^Confirm \d/;
// The month on show is the one the guest opens the page in, so the clock is
// pinned to the month the fixture's free times fall in: midday UTC on the 1st
// is October in every zone.
function inBookingMonth() {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-10-01T12:00:00Z"));
}
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  window.location.hash = "";
});

it("offers one reusable copy action without requiring a contact", async () => {
  const calls = serve();
  mount();
  expect(
    await screen.findByDisplayValue(bookingProfile.public_url ?? ""),
  ).toBeTruthy();
  expect(screen.getByRole("button", { name: "Copy link" })).toBeTruthy();
  expect(
    screen.queryByRole("button", { name: "Copy signature link" }),
  ).toBeNull();
  expect(calls.some((call) => call.path.includes("/contacts"))).toBe(false);
});
it("answers a seat that may not book on the booking preview as on its own link page", async () => {
  const calls = serve(false, { allow: { activity: ["read"] } });
  mount("preview");
  expect(
    await screen.findByText(/You do not have permission for this action/),
  ).toBeTruthy();
  expect(screen.queryByText("Loading…")).toBeNull();
  expect(asksProfile(calls)).toBe(false);
});

it("answers a seat that may not book on its own link page instead of loading forever", async () => {
  const calls = serve(false, { allow: { activity: ["read"] } });
  mount();
  expect(
    await screen.findByText(/You do not have permission for this action/),
  ).toBeTruthy();
  expect(screen.queryByText("Loading…")).toBeNull();
  expect(screen.queryByRole("button", { name: "Copy link" })).toBeNull();
  expect(asksProfile(calls)).toBe(false);
});

it("drops the cached booking link once the seat loses the grant to book", async () => {
  const seat: Seat = { allow: BOOKER };
  const calls = serve(false, seat);
  const client = mount();
  expect(
    await screen.findByDisplayValue(bookingProfile.public_url ?? ""),
  ).toBeTruthy();
  const asked = calls.length;
  seat.allow = { activity: ["read"] };
  await client.refetchQueries({ queryKey: ["me"] });
  await waitFor(() =>
    expect(
      screen.queryByDisplayValue(bookingProfile.public_url ?? ""),
    ).toBeNull(),
  );
  expect(screen.queryByRole("button", { name: "Copy link" })).toBeNull();
  expect(asksProfile(calls.slice(asked))).toBe(false);
});

it("submits a real invitation only after the visitor confirms their details and consent", async () => {
  inBookingMonth();
  const user = userEvent.setup();
  const calls = serve();
  const fetchBooking = globalThis.fetch;
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input instanceof Request ? input.url : input);
      const response = await fetchBooking(input, init);
      return url.includes("/profile")
        ? Response.json({
            ...(await response.json()),
            privacy_information: "https://example.test/privacy",
          })
        : response;
    },
  );
  window.history.replaceState(null, "", "#/book/ada-lovelace");
  const entries = window.history.length;
  mount("ada-lovelace");
  await user.click(await screen.findByRole("button", { name: slotName(0) }));
  expect(calls.filter((call) => call.method === "POST")).toHaveLength(0);
  expect(screen.getByRole("button", { name: CONFIRM })).toHaveProperty(
    "disabled",
    true,
  );
  await user.type(screen.getByLabelText("Your name"), "Nina Weber");
  await user.type(screen.getByLabelText("Your email"), "nina@brandt.example");
  await user.click(screen.getByRole("checkbox"));
  await user.click(screen.getByRole("button", { name: CONFIRM }));
  await waitFor(() =>
    expect(window.location.hash).toBe("#/book/manage-private-link"),
  );
  // In the booking page's place: Back must not offer the slot again.
  expect(window.history.length).toBe(entries);
  const posted = calls.find((call) => call.method === "POST");
  expect(posted?.body).toMatchObject({
    ...bookingSlots[0],
    delivery: "calendar",
    booker: { name: "Nina Weber", email: "nina@brandt.example" },
    consent: {
      ...PUBLIC_BOOKING_CONSENT,
      wording: `${en["book.consentWording"]}\n${en["book.privacyInformation"]}: https://example.test/privacy`,
    },
  });
  expect(posted?.key).toBeTruthy();
});
it("retains the visitor's details and retry identity when a slot is refused", async () => {
  inBookingMonth();
  const user = userEvent.setup();
  const calls = serve(true);
  mount("ada-lovelace");
  await user.click(await screen.findByRole("button", { name: slotName(1) }));
  await user.type(screen.getByLabelText("Your name"), "Nina Weber");
  await user.type(screen.getByLabelText("Your email"), "nina@brandt.example");
  await user.click(screen.getByRole("checkbox"));
  await user.click(screen.getByRole("button", { name: CONFIRM }));
  await screen.findByText("Choose another time.");
  expect(screen.getByLabelText("Your email")).toHaveProperty(
    "value",
    "nina@brandt.example",
  );
  await user.click(screen.getByRole("button", { name: CONFIRM }));
  await waitFor(() =>
    expect(calls.filter((call) => call.method === "POST")).toHaveLength(2),
  );
  const posts = calls.filter((call) => call.method === "POST");
  expect(posts[0].key).toBe(posts[1].key);
  expect(window.location.hash).not.toContain("manage-");
});
it("keeps a pending provider operation distinct from a confirmed invitation", async () => {
  serve();
  mount("manage-private-link");
  // The status sits over the meeting's own name, not the page's title.
  expect(
    await screen.findByRole("heading", { level: 1, name: "Project discovery" }),
  ).toBeTruthy();
  expect(screen.getByRole("status").textContent).toBe(
    en["scheduling.pending"] + en["book.progress.pending"],
  );
  expect(screen.queryByText(en["scheduling.confirmed"])).toBeNull();
  expect(
    screen
      .getByRole("button", { name: en["scheduling.cancel"] })
      .hasAttribute("disabled"),
  ).toBe(false);
});

it("recovers the existing meeting from a used personal proposal", async () => {
  const user = userEvent.setup();
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({
            profile: { ...bookingProfile, enabled: false },
            used: true,
            options: [],
            description: "Project discovery",
            expires_at: "2026-10-06T09:00:00Z",
            meeting: {
              ...bookingInvitation,
              management_token: "recovered-link",
            },
          }),
          { headers: { "Content-Type": "application/json" } },
        ),
    ),
  );
  mount("proposal-personal-link");
  await user.click(
    await screen.findByRole("button", { name: en["scheduling.openMeeting"] }),
  );
  expect(window.location.hash).toContain("manage-recovered-link");
});

it("shows guest slots in the city selected from the timezone dropdown", async () => {
  inBookingMonth();
  const user = userEvent.setup();
  serve();
  mount("ada-lovelace");
  await user.click(await screen.findByRole("combobox", { name: "Time zone" }));
  await user.keyboard("Bangkok{Enter}");
  expect(
    await screen.findByRole("button", {
      name: slotName(0, "Asia/Bangkok"),
    }),
  ).toBeTruthy();
});

// The public booking experience presents the host and their company. Margince
// does not advertise itself on it, in any state a guest can reach (#10087).
function expectNoPromotion() {
  expect(screen.queryByText("Powered by")).toBeNull();
  expect(screen.queryByAltText(en["buyer.poweredByMargince"])).toBeNull();
}
it("shows the host's page without a Margince footer and names the booking in the tab", async () => {
  inBookingMonth();
  serve();
  mount("ada-lovelace");
  expect(await screen.findByRole("button", { name: slotName(0) })).toBeTruthy();
  expectNoPromotion();
  expect(document.title).toBe("Book a meeting with Ada Lovelace");
});
it("shows the guest's confirmed meeting without a Margince footer", async () => {
  serve();
  mount("manage-private-link");
  expect(
    await screen.findByRole("heading", { level: 1, name: "Project discovery" }),
  ).toBeTruthy();
  expectNoPromotion();
  expect(document.title).toBe(en["book.meetingTitle"]);
});
it("shows a missing booking page without a Margince footer or the host's name", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify({ status: 404, title: "Not found" }), {
          status: 404,
          headers: { "content-type": "application/problem+json" },
        }),
    ),
  );
  mount("retired-page");
  await waitFor(() => expect(document.title).toBe(en["scheduling.new"]));
  await screen.findByRole("alert");
  expectNoPromotion();
});
