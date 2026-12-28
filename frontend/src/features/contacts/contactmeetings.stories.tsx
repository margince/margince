import type { Decorator, Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { bookingProfile, bookingProposals } from "../../testing/book.testkit";
import {
  MEETINGS,
  meeting,
  NEXT_INVITATION,
  NEXT_MEETING_ID,
  OLDER_MEETINGS,
} from "../../testing/meetingfixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactMeetingsTab } from "./contactmeetings";
import { useMeetingProposals, WaitingSection } from "./contactmeetings.waiting";

const view: components["schemas"]["Contact360"] = {
  as_of: "2026-10-05T09:00:00Z",
  sections_omitted: [],
  contact: {
    id: "contact-1",
    full_name: "Nina Weber",
    writable: true,
    attachable: true,
    first_name: "Nina",
    primary_email: "nina@brandt.example",
    source: "manual",
    captured_by: "human:host",
    created_at: "2026-10-01T09:00:00Z",
    updated_at: "2026-10-01T09:00:00Z",
  },
};

// The tab's reads, with the proposals and the host's profile the story names.
// A factory where a route answers differently on its second call, so every
// render of the story starts again from the first page.
function withRoutes(
  routes: RouteMap | (() => RouteMap),
  locale: "en" | "de" = "en",
): Decorator {
  return (Story) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["create"] }, { seat: "full" }),
      ...(typeof routes === "function" ? routes() : routes),
    });
    return (
      <StoryProviders locale={locale}>
        <Story />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof ContactMeetingsTab> = {
  title: "Records/Contact 360/Meetings",
  component: ContactMeetingsTab,
};
export default meta;
type Story = StoryObj<typeof ContactMeetingsTab>;
type Activity = components["schemas"]["Activity"];
export const Empty: Story = {
  decorators: [withRoutes({})],
  args: {
    view: { ...view, activities: { data: [], page: { has_more: false } } },
  },
};
export const EmptyDark: Story = { ...Empty, globals: { theme: "dark" } };
export const Phone: Story = { ...Empty, tags: ["uat-phone"] };

// A contact this reader may only view, whose page says so in its head. The
// tab offers no booking and names none.
export const EmptyViewOnly: Story = {
  decorators: [
    withRoutes({
      "GET /me": meRoute({ activity: ["create"], contact: ["update"] }),
    }),
  ],
  args: {
    view: {
      ...view,
      contact: { ...view.contact, writable: false, attachable: false },
      activities: { data: [], page: { has_more: false } },
    },
  },
};

// Two invitations still unanswered, one offering times and one a personal
// link, with the host's own booking link offered beside "Book a meeting".
export const WaitingOnReply: Story = {
  ...Empty,
  decorators: [
    withRoutes({
      "GET /scheduling/proposals": () =>
        jsonResponse({ data: bookingProposals }),
      "GET /scheduling/profile": () => jsonResponse(bookingProfile),
    }),
  ],
};
export const WaitingOnReplyDark: Story = {
  ...WaitingOnReply,
  globals: { theme: "dark" },
};
export const WaitingOnReplyPhone: Story = {
  ...WaitingOnReply,
  tags: ["uat-phone"],
};

const bookedView: components["schemas"]["Contact360"] = {
  ...view,
  as_of: "2026-10-01T09:00:00Z",
  next_meeting: {
    activity_id: NEXT_MEETING_ID,
    starts_at: "2026-10-02T09:00:00Z",
    occurred_precision: "instant",
    subject: "Weekly call: rollout planning",
    participants: [
      { contact_id: "contact-2", full_name: "Sabine Mayer" },
      { contact_id: "contact-1", full_name: "Nina Weber" },
    ],
  },
  moment: {
    claim_key: `meeting_prep:contact-1:${NEXT_MEETING_ID}`,
    evidence_fingerprint: "fp-meeting-1",
    rule: "meeting_prep",
    headline: "Nina's weekly call is tomorrow.",
    why_now: "Prepare before the meeting, not after.",
    confidence: "observed_fact",
    evidence: [
      {
        type: "activity",
        id: NEXT_MEETING_ID,
        label: "Weekly call: rollout planning, 2 Oct",
        observed_at: "2026-10-02T09:00:00Z",
      },
    ],
    recommended_action: {
      kind: "open_meeting_brief",
      label: "Open meeting brief",
      destination: { surface: "meeting_brief" },
      state: "available",
    },
    secondary_actions: [
      { kind: "draft_reply", label: "Draft agenda", state: "available" },
    ],
  },
};
export const Booked: Story = {
  decorators: [
    withRoutes(() => {
      let read = 0;
      return {
        "GET /scheduling/proposals": () =>
          jsonResponse({ data: bookingProposals }),
        "GET /scheduling/profile": () => jsonResponse(bookingProfile),
        "GET /activities": () =>
          read++ === 0
            ? jsonResponse({
                data: MEETINGS,
                page: { has_more: true, next_cursor: "c2" },
              })
            : jsonResponse({
                data: OLDER_MEETINGS,
                page: { has_more: false },
              }),
        [`GET /scheduling/invitations/${NEXT_MEETING_ID}`]: () =>
          jsonResponse(NEXT_INVITATION),
        "GET /users/names": () =>
          jsonResponse({
            data: [{ id: "u-host", display_name: "Lena Fischer" }],
          }),
      };
    }),
  ],
  args: {
    view: bookedView,
    onBriefMeeting: () => undefined,
    onAction: () => undefined,
  },
};

// A role that may edit the contact but add no meeting. No head chip says so,
// so the tab does, once.
export const BookedNoBooking: Story = {
  decorators: [
    withRoutes({
      "GET /me": meRoute({ activity: ["read"], contact: ["read", "update"] }),
      "GET /scheduling/proposals": () => jsonResponse({ data: [] }),
      "GET /activities": () =>
        jsonResponse({ data: MEETINGS, page: { has_more: false } }),
      [`GET /scheduling/invitations/${NEXT_MEETING_ID}`]: () =>
        jsonResponse(NEXT_INVITATION),
      "GET /users/names": () =>
        jsonResponse({
          data: [{ id: "u-host", display_name: "Lena Fischer" }],
        }),
    }),
  ],
  args: { view: bookedView, onBriefMeeting: () => undefined },
};
export const BookedDark: Story = { ...Booked, globals: { theme: "dark" } };
export const BookedPhone: Story = { ...Booked, tags: ["uat-phone"] };

// The waiting list could not be read: the section stays, says so, and offers
// the read again rather than vanishing as if nothing were waiting.
function WaitingUnreadable() {
  const proposals = useMeetingProposals(view.contact.id);
  return (
    <WaitingSection
      contact={view.contact}
      proposals={proposals}
      copied={{ url: null, onCopied: () => undefined }}
      afterWithdraw={() => null}
    />
  );
}
export const WaitingFailed: StoryObj = {
  decorators: [
    withRoutes({
      "GET /scheduling/proposals": () =>
        jsonResponse({ title: "Unavailable", status: 503 }, 503),
    }),
  ],
  render: () => <WaitingUnreadable />,
};

// Held meetings that still owe an outcome, in German at a phone's width. Each
// row's three verbs wrap inside the row instead of running past its edge.
const owedMeetings: Activity[] = [
  meeting(
    "0198f011-bbbb-7000-8000-000000000011",
    "2026-09-29T08:00:00Z",
    "Abstimmung zum Rollout",
    "booked",
    { awaiting_outcome: true, writable: true, version: 2 },
  ),
  meeting(
    "0198f011-bbbb-7000-8000-000000000012",
    "2026-09-22T08:00:00Z",
    "Erstgespräch Terminplanung",
    "booked",
    { awaiting_outcome: true, writable: true, version: 1 },
  ),
  meeting(
    "0198f011-bbbb-7000-8000-000000000013",
    "2026-09-15T07:00:00Z",
    "Vorstellung der Preisstaffel",
    "held",
    { host_user_id: "u-host" },
  ),
];
export const OutcomesOwedGermanPhone: Story = {
  decorators: [
    withRoutes(
      {
        "GET /me": meRoute(
          { activity: ["create", "update"] },
          { seat: "full" },
        ),
        "GET /scheduling/proposals": () => jsonResponse({ data: [] }),
        "GET /activities": () =>
          jsonResponse({ data: owedMeetings, page: { has_more: false } }),
        "GET /users/names": () =>
          jsonResponse({
            data: [{ id: "u-host", display_name: "Lena Fischer" }],
          }),
      },
      "de",
    ),
  ],
  tags: ["uat-phone"],
  args: { view, onBriefMeeting: () => undefined },
};
