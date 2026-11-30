// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  bookingInvitation,
  bookingProfile,
} from "../../src/testing/book.testkit";
import { publicSlots } from "./fixtures";

export const schedulingProfile = {
  ...bookingProfile,
  slug: "host-1",
  public_url: "https://crm.example.test/#/book/host-1",
};

export const calendars = [
  { id: "primary", name: "Work calendar", writable: true, primary: true },
];

export const guestBooking = { ...bookingInvitation, ...publicSlots[0] };

export const hostAvailability = { slots: publicSlots };

export const availability = {
  slots: [
    { start: "2026-07-06T09:00:00Z", end: "2026-07-06T09:30:00Z" },
    { start: "2026-07-06T10:00:00Z", end: "2026-07-06T10:30:00Z" },
  ],
};
