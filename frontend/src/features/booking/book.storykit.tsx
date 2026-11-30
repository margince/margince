import type { QueryClient } from "@tanstack/react-query";
import type { ReactNode } from "react";
import {
  bookingConnection,
  bookingContact,
  bookingHours,
  bookingInvitation,
  bookingProfile,
  bookingSlots,
} from "../../testing/book.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { BookingScreen } from "./book";
// `client` builds the query client a story seeds before the screen mounts.
export function bookingFrame(
  view: () => ReactNode,
  overrides: RouteMap = {},
  client?: () => QueryClient,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read", "create"] }),
      "GET /me/working-hours": () => jsonResponse(bookingHours),
      "GET /connectors": () => jsonResponse({ data: [bookingConnection] }),
      "GET /scheduling/profile": () => jsonResponse(bookingProfile),
      "GET /scheduling/team-candidates": () => jsonResponse([]),
      "GET /scheduling/team-links": () => jsonResponse([]),
      "GET /scheduling/team-requests": () => jsonResponse([]),
      "GET /scheduling/calendars": () =>
        jsonResponse([
          {
            id: "primary",
            name: "Work calendar",
            primary: true,
            writable: true,
          },
          {
            id: "personal",
            name: "Personal calendar",
            primary: false,
            writable: false,
          },
        ]),
      "GET /public/booking/ada-lovelace/profile": () =>
        jsonResponse(bookingProfile),
      "GET /public/booking/ada-lovelace/availability": () =>
        jsonResponse({ slots: bookingSlots, truncated: false }),
      "GET /availability": () =>
        jsonResponse({ slots: bookingSlots, truncated: false }),
      [`GET /contacts/${bookingContact.id}`]: () =>
        jsonResponse(bookingContact),
      "GET /public/meeting/private-link": () => jsonResponse(bookingInvitation),
      "GET /public/proposal/personal-link": () =>
        jsonResponse({
          profile: {
            ...bookingProfile,
            title: "Project discovery",
            location: "Video call",
            duration_minutes: 30,
          },
          description: "Let's explore the scope and next steps.",
          options: bookingSlots,
          expires_at: "2026-10-06T09:00:00Z",
          used: false,
        }),
      "GET /public/proposal/personal-link/availability": () =>
        jsonResponse({ slots: bookingSlots, truncated: false }),
      ...overrides,
    });
    return <StoryProviders client={client?.()}>{view()}</StoryProviders>;
  };
}
export function bookingStory(hostSlug?: string, overrides: RouteMap = {}) {
  return bookingFrame(() => <BookingScreen hostSlug={hostSlug} />, overrides);
}
