import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  bookingContact,
  bookingInvitation,
  bookingProfile,
} from "../../testing/book.testkit";
import { jsonResponse } from "../../testing/story-utils";
import { BookingScreen } from "./book";
import { bookingFrame, bookingStory } from "./book.storykit";

const meta: Meta<typeof BookingScreen> = {
  parameters: { layout: "fullscreen" },
  title: "Signed out/Booking page",
  component: BookingScreen,
};
export default meta;
type Story = StoryObj<typeof BookingScreen>;

export const PublicSlotsOffered: Story = {
  render: bookingStory("ada-lovelace"),
};
export const PublicSlotsOfferedDark: Story = {
  ...PublicSlotsOffered,
  globals: { theme: "dark" },
};
// A whole working day at 15-minute steps, the length that made one button per
// row run far below the month: the times sit in Morning and Afternoon groups.
const fullDay = Array.from({ length: 33 }, (_, step) => {
  const start = Date.parse("2026-10-05T09:00:00Z") + step * 15 * 60000;
  return {
    start: new Date(start).toISOString(),
    end: new Date(start + 30 * 60000).toISOString(),
  };
}).filter(({ start }) => !start.includes("T12:"));
export const PublicFullDay: Story = {
  render: bookingStory("ada-lovelace", {
    "GET /public/booking/ada-lovelace/availability": () =>
      jsonResponse({ slots: fullDay, truncated: false }),
  }),
};
export const PublicNoAvailability: Story = {
  render: bookingStory("ada-lovelace", {
    "GET /public/booking/ada-lovelace/availability": () =>
      jsonResponse({ slots: [], truncated: false }),
  }),
};
export const PublicNoAvailabilityDark: Story = {
  ...PublicNoAvailability,
  globals: { theme: "dark" },
};
export const Paused: Story = {
  render: bookingStory("ada-lovelace", {
    "GET /public/booking/ada-lovelace/profile": () =>
      jsonResponse({ ...bookingProfile, enabled: false }),
  }),
};
export const PausedDark: Story = { ...Paused, globals: { theme: "dark" } };
export const Pending: Story = { render: bookingStory("manage-private-link") };
export const PendingDark: Story = { ...Pending, globals: { theme: "dark" } };
export const Confirmed: Story = {
  render: bookingStory("manage-private-link", {
    "GET /public/meeting/private-link": () =>
      jsonResponse({ ...bookingInvitation, status: "confirmed" }),
  }),
};
export const ConfirmedDark: Story = {
  ...Confirmed,
  globals: { theme: "dark" },
};
export const NeedsAttention: Story = {
  render: bookingStory("manage-private-link", {
    "GET /public/meeting/private-link": () =>
      jsonResponse({ ...bookingInvitation, status: "needs_attention" }),
  }),
};
export const NeedsAttentionDark: Story = {
  ...NeedsAttention,
  globals: { theme: "dark" },
};
export const Canceled: Story = {
  render: bookingStory("manage-private-link", {
    "GET /public/meeting/private-link": () =>
      jsonResponse({ ...bookingInvitation, status: "canceled" }),
  }),
};
export const CanceledDark: Story = { ...Canceled, globals: { theme: "dark" } };
export const PersonalProposal: Story = {
  render: bookingStory("proposal-personal-link"),
};
export const PersonalProposalDark: Story = {
  ...PersonalProposal,
  globals: { theme: "dark" },
};
export const MyBookingLink: Story = { render: bookingStory() };
export const MyBookingLinkDark: Story = {
  ...MyBookingLink,
  globals: { theme: "dark" },
};
export const ArrangeMeeting: Story = {
  render: bookingStory(`contact-${bookingContact.id}`),
};
export const ArrangeMeetingDark: Story = {
  ...ArrangeMeeting,
  globals: { theme: "dark" },
};

export const RecoveredProposal: Story = {
  render: bookingStory("proposal-personal-link", {
    "GET /public/proposal/personal-link": () =>
      jsonResponse({
        profile: { ...bookingProfile, enabled: false },
        used: true,
        options: [],
        description: "Project discovery",
        expires_at: "2026-10-06T09:00:00Z",
        meeting: { ...bookingInvitation, management_token: "private-link" },
      }),
  }),
};
export const RecoveredProposalDark: Story = {
  ...RecoveredProposal,
  globals: { theme: "dark" },
};

// The page support sends an erased contact to. No other page links to it.
export const ReturnRequest: Story = {
  render: bookingFrame(() => (
    <BookingScreen hostSlug="ada-lovelace" page="return" />
  )),
};
export const ReturnRequestDark: Story = {
  ...ReturnRequest,
  globals: { theme: "dark" },
};
