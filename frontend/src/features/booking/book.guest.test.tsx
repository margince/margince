/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { formatDateTime, formatTimeOfDay } from "../../format/format";
import { browserZone, wallClockIntent } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { de } from "../../i18n/de";
import {
  bookingInvitation,
  bookingProfile,
  bookingSlots,
} from "../../testing/book.testkit";
import { meFixture } from "../../testing/mefixture";
import { BookingScreen } from "./book";

// The booking pages in German. The host copies their own link. A guest books
// a time, consents in the words the page shows, finds the time taken, or
// moves a booked meeting.

type Posted = { body: Record<string, unknown>; key: string | null };

// The second free time is taken by the time the guest confirms it. The server
// says so by its code, not by a sentence of its own.
function serveBooking() {
  const posted: Posted[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      if (request.method === "POST") {
        const body = await request.clone().json();
        posted.push({ body, key: request.headers.get("Idempotency-Key") });
        return body.start === bookingSlots[1].start
          ? Response.json(
              {
                title: "Conflict",
                detail: "slot no longer available",
                code: "slot_taken",
              },
              { status: 409 },
            )
          : Response.json(
              {
                invitation: {
                  ...bookingInvitation,
                  management_token: "guest-booking",
                },
              },
              { status: 201 },
            );
      }
      if (path.endsWith("/v1/me")) {
        return Response.json(
          meFixture({ allow: { activity: ["read", "create"] } }),
        );
      }
      if (path.endsWith("/availability")) {
        return Response.json({ slots: bookingSlots, truncated: false });
      }
      return Response.json(
        path.includes("/meeting/") ? bookingInvitation : bookingProfile,
      );
    }),
  );
  return posted;
}

// The screen the address names, drawn again when the guest is sent on.
function mount(hostSlug?: string) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const tree = (slug?: string) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="de">
        <BookingScreen hostSlug={slug} />
      </LocaleProvider>
    </QueryClientProvider>
  );
  const { rerender } = render(tree(hostSlug));
  return (slug: string) => rerender(tree(slug));
}

// The guest page opens on the month the fixture's free times fall in.
function inBookingMonth() {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-10-01T12:00:00Z"));
}

const slot = (index: number) =>
  screen.findByRole("button", {
    name: formatTimeOfDay(bookingSlots[index].start, "de", browserZone()),
  });
const confirm = () => screen.getByRole("button", { name: / bestätigen$/ });

async function fillGuest(user: ReturnType<typeof userEvent.setup>) {
  await user.type(
    screen.getByRole("textbox", { name: de["book.name"] }),
    "Jonas Beispiel",
  );
  await user.type(
    screen.getByRole("textbox", { name: de["book.email"] }),
    "jonas@beispiel.example",
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  window.location.hash = "";
});

it("offers the host's reusable link to copy", async () => {
  serveBooking();
  mount();

  expect(
    await screen.findByRole("textbox", { name: de["scheduling.myLink"] }),
  ).toHaveValue(bookingProfile.public_url);
  expect(
    screen.getByRole("button", { name: de["scheduling.copyLink"] }),
  ).toBeEnabled();
});

it("books only with consent, and sends the consent in the words the page shows", async () => {
  inBookingMonth();
  const user = userEvent.setup();
  const posted = serveBooking();
  const sendOn = mount("ada-lovelace");

  await user.click(await slot(0));
  expect(confirm()).toBeDisabled();
  await fillGuest(user);
  expect(confirm()).toBeDisabled();
  await user.click(
    screen.getByRole("checkbox", { name: de["book.consentWording"] }),
  );
  expect(confirm()).toBeEnabled();
  const shown = screen.getByText(de["book.consentWording"], { exact: true });
  await user.click(confirm());

  await waitFor(() =>
    expect(window.location.hash).toBe("#/book/manage-guest-booking"),
  );
  const [sent] = posted;
  const consent = sent.body.consent as Record<string, unknown>;
  expect(consent.wording).toBe(shown.textContent);
  expect(consent.policy_version).toBeTruthy();
  expect(consent).not.toHaveProperty("purpose_id");
  expect(sent.key).toMatch(/^[0-9a-f-]{36}$/);

  // The page it lands on says the invitation is on its way, not that it is made.
  sendOn("manage-guest-booking");
  expect(
    await screen.findByText("Deine Einladung wird erstellt…"),
  ).toBeVisible();
  expect(screen.queryByText("Kalendereinladung erstellt")).toBeNull();
});

it("says a taken time is taken, and confirms nothing", async () => {
  inBookingMonth();
  const user = userEvent.setup();
  serveBooking();
  mount("ada-lovelace");

  await user.click(await slot(1));
  await fillGuest(user);
  await user.click(screen.getByRole("checkbox"));
  await user.click(confirm());

  expect(
    await screen.findByText(
      "Dieser Zeitpunkt ist nicht mehr verfügbar. Einen anderen Zeitpunkt auswählen.",
    ),
  ).toBeVisible();
  expect(screen.queryByText(de["scheduling.confirmed"])).toBeNull();
  expect(window.location.hash).not.toContain("manage-");
});

// The guest's own meeting, which takes a new time only once it is confirmed.
function serveMeeting() {
  const changes: unknown[] = [];
  let status = "confirmed";
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      if (request.method !== "PATCH" && path.endsWith("/availability")) {
        return Response.json({ slots: bookingSlots, truncated: false });
      }
      if (request.method === "PATCH") {
        // The guest reschedules through the public meeting path with their own token.
        if (!path.endsWith("/public/meeting/guest-booking")) {
          return Response.json({ status: 404 }, { status: 404 });
        }
        changes.push(await request.clone().json());
        status = "rescheduling";
      }
      return Response.json({ ...bookingInvitation, status });
    }),
  );
  return changes;
}

it("moves the guest's meeting only once the new time is confirmed", async () => {
  inBookingMonth();
  const user = userEvent.setup();
  const changes = serveMeeting();
  mount("manage-guest-booking");

  await user.click(
    await screen.findByRole("button", { name: "Termin verschieben" }),
  );
  const later = bookingSlots[1];
  await user.click(
    await screen.findByRole("button", {
      name: formatDateTime(later.start, "de", browserZone()),
    }),
  );
  expect(changes).toEqual([]);
  await user.click(
    screen.getByRole("button", { name: "Neue Zeit bestätigen" }),
  );

  expect(await screen.findByRole("status")).toHaveTextContent(
    "Dein Termin wird verschoben…",
  );
  expect(changes).toEqual([
    {
      action: "reschedule",
      version: bookingInvitation.version,
      ...later,
      start_intent: wallClockIntent(later.start, browserZone()),
    },
  ]);
});
