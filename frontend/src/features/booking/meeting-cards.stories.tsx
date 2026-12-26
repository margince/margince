import type { Meta, StoryObj } from "@storybook/react-vite";
import { QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { userEvent, within } from "storybook/test";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { bookingConnection, bookingProfile } from "../../testing/book.testkit";
import { jsonResponse, storyQueryClient } from "../../testing/story-utils";
import { bookingFrame } from "./book.storykit";
import { AvailabilityCard } from "./meeting-availability";
import { MeetingCalendarCard } from "./meeting-calendar";
import { GuestViewCard } from "./meeting-guest-view";
import { BookingLinksCard } from "./meeting-links";
import { MeetingSetupCard } from "./meeting-setup";
import { TeamLinksCard, TeamRequestsCard } from "./meeting-team";

// Each Meetings card alone, in the states the page composes them in. The
// whole page is in meeting-settings.stories.tsx.
// A card's draft saves through the page's bar, as it does in settings.
function onPage(card: ReactNode) {
  return (
    <SavePageProvider>
      {card}
      <PageSaveBar />
    </SavePageProvider>
  );
}

const meta: Meta = {
  title: "Settings/You/Meetings/Cards",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const expired = {
  "GET /connectors": () =>
    jsonResponse({
      data: [{ ...bookingConnection, status: "reauth_required" }],
    }),
};

export const Setup: Story = {
  render: bookingFrame(() => <MeetingSetupCard hoursChosen={false} hasLink />, {
    "GET /connectors": () =>
      jsonResponse({
        data: [],
        providers: [{ provider: "gmail", reason: "ready" }],
      }),
  }),
};
export const SetupDark: Story = { ...Setup, globals: { theme: "dark" } };
export const SetupPhone: Story = {
  ...Setup,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const refused = () =>
  jsonResponse({ title: "Service unavailable", status: 503 }, 503);

// One mail vendor ready and no connection: the seed and the read answer alike.
const READY_VENDOR = {
  data: [],
  providers: [{ provider: "gmail", reason: "ready" }],
};

/** A connect press the server refused: the reason sits under the steps. */
export const ConnectRefusal: Story = {
  render: bookingFrame(
    () => {
      // Seeded, so the press below finds the one ready vendor instead of
      // going to Connections before the read lands.
      const client = storyQueryClient();
      client.setQueryData(["connectors"], {
        notConfigured: false,
        captureAllowed: true,
        ...READY_VENDOR,
      });
      return (
        <QueryClientProvider client={client}>
          <MeetingSetupCard hoursChosen={false} hasLink />
        </QueryClientProvider>
      );
    },
    {
      "GET /connectors": () => jsonResponse(READY_VENDOR),
      "POST /connectors/gcal/connect": refused,
      "POST /connectors/graphcal/connect": refused,
    },
  ),
  play: async ({ canvasElement }) => {
    // state: Connect is pressed and the server refuses
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: /Connect/ }),
    );
    await canvas.findAllByRole("alert");
  },
};

export const BookingLinks: Story = {
  render: bookingFrame(() => <BookingLinksCard profile={bookingProfile} />),
};
export const BookingLinksDark: Story = {
  ...BookingLinks,
  globals: { theme: "dark" },
};
export const BookingLinksNeedsAttention: Story = {
  render: bookingFrame(
    () => <BookingLinksCard profile={bookingProfile} />,
    expired,
  ),
};
export const BookingLinksPhone: Story = {
  ...BookingLinks,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
export const BookingLinksNeedsAttentionDark: Story = {
  ...BookingLinksNeedsAttention,
  globals: { theme: "dark" },
};
export const NoLinkYet: Story = {
  render: bookingFrame(() => (
    <BookingLinksCard
      profile={{ ...bookingProfile, slug: undefined, public_url: undefined }}
    />
  )),
};

export const Calendar: Story = {
  render: bookingFrame(() =>
    onPage(<MeetingCalendarCard profile={bookingProfile} />),
  ),
};
export const CalendarDark: Story = { ...Calendar, globals: { theme: "dark" } };
export const CalendarExpired: Story = {
  render: bookingFrame(
    () => onPage(<MeetingCalendarCard profile={bookingProfile} />),
    expired,
  ),
};
export const CalendarExpiredDark: Story = {
  ...CalendarExpired,
  globals: { theme: "dark" },
};

export const Availability: Story = {
  render: bookingFrame(() =>
    onPage(<AvailabilityCard profile={bookingProfile} />),
  ),
};
export const AvailabilityDark: Story = {
  ...Availability,
  globals: { theme: "dark" },
};
/** A ticked day makes the card dirty: Discard and Save appear at its foot. */
export const AvailabilityDirty: Story = {
  render: bookingFrame(() =>
    onPage(<AvailabilityCard profile={bookingProfile} />),
  ),
  play: async ({ canvasElement }) => {
    // state: a day is ticked by a press, and the save bar follows it
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("checkbox", { name: "Saturday" }),
    );
    await canvas.findByRole("button", { name: "Save" });
  },
};
/** The hours write refused: the save bar says so once. */
export const AvailabilityRefused: Story = {
  render: bookingFrame(
    () => onPage(<AvailabilityCard profile={bookingProfile} />),
    {
      "PUT /me/working-hours": refused,
    },
  ),
  play: async ({ canvasElement }) => {
    // state: a day is ticked and saved by presses, and the server refuses
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("checkbox", { name: "Saturday" }),
    );
    await userEvent.click(await canvas.findByRole("button", { name: "Save" }));
    await canvas.findByRole("alert");
  },
};
export const HoursOnly: Story = {
  render: bookingFrame(() => onPage(<AvailabilityCard hoursOnly />)),
};

export const GuestView: Story = {
  render: bookingFrame(() => <GuestViewCard profile={bookingProfile} />),
};
export const GuestViewDark: Story = {
  ...GuestView,
  globals: { theme: "dark" },
};

const longTitle = "M".repeat(200);
export const BookingLinksLongName: Story = {
  render: bookingFrame(() => (
    <BookingLinksCard profile={{ ...bookingProfile, title: longTitle }} />
  )),
};
export const GuestViewLongName: Story = {
  render: bookingFrame(() => (
    <GuestViewCard profile={{ ...bookingProfile, title: longTitle }} />
  )),
};

const TEAM_CANDIDATES = [
  { user_id: "0198f011-bbbb-7000-8000-000000000001", name: "Grace Hopper" },
  { user_id: "0198f011-bbbb-7000-8000-000000000002", name: "Alan Turing" },
];

/** A link one colleague has confirmed and one has not, so it takes no bookings. */
export const TeamLinks: Story = {
  render: bookingFrame(() => <TeamLinksCard hostName="Ada Lovelace" />, {
    "GET /scheduling/team-candidates": () => jsonResponse(TEAM_CANDIDATES),
    "GET /scheduling/team-links": () =>
      jsonResponse([
        {
          id: "0198f011-bbbb-7000-8000-000000000005",
          title: "Meet Ada Lovelace, Grace Hopper and Alan Turing",
          enabled: true,
          slug: "team-slug",
          public_url: "https://crm.example.com/book/team-slug",
          blocker: "team_not_ready",
          team_members: [
            { ...TEAM_CANDIDATES[0], state: "confirmed" },
            { ...TEAM_CANDIDATES[1], state: "pending" },
          ],
        },
      ]),
  }),
};

/** A colleague's link that waits for this reader's answer. */
export const TeamRequests: Story = {
  render: bookingFrame(() => <TeamRequestsCard />, {
    "GET /scheduling/team-requests": () =>
      jsonResponse([
        {
          page_id: "0198f011-bbbb-7000-8000-000000000004",
          host_user_id: "0198f011-bbbb-7000-8000-000000000003",
          host_name: "Ada Lovelace",
          title: "Discovery call",
          state: "pending",
        },
      ]),
  }),
};
