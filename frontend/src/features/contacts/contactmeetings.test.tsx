// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { stubClipboard } from "../../design-system/clipboard-testing";
/** @vitest-environment happy-dom */
import { formatDayMonth } from "../../format/format";
import { formatTimeRange } from "../../format/meetingtime";
import { LocaleProvider, translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { proposalEmailBody } from "../../lib/booking-proposal-message";
import {
  ChannelReplyProvider,
  type HostedComposer,
} from "../../lib/channelreply";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import {
  bookingProfile,
  bookingProposals,
  bookingSlots,
} from "../../testing/book.testkit";
import { contactDocuments } from "../../testing/contactdocuments";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
} from "../../testing/story-utils";
import { ContactMeetingsTab } from "./contactmeetings";

type Proposal = components["schemas"]["MeetingProposal"];

// The composer is the boundary here: what this tab owes it is the message and
// the address it opens on, which is what the stand-in shows.
const COMPOSER: HostedComposer = {
  reply: () => null,
  relink: () => null,
  compose: ({ initialMessage, recordAddress }) => (
    <div role="dialog" aria-label="Compose">
      <p>{recordAddress}</p>
      <p>{initialMessage?.subject}</p>
      <pre>{initialMessage?.body}</pre>
    </div>
  ),
};

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const view: components["schemas"]["Contact360"] = {
  as_of: "2026-09-30T09:00:00Z",
  sections_omitted: [],
  contact: {
    id: "p-1",
    full_name: "Dana Buyer",
    attachable: true,
    first_name: "Dana",
    primary_email: "dana@buyer.example",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-06-01T08:00:00Z",
    updated_at: "2026-08-01T08:00:00Z",
  },
  activities: { data: [], page: { has_more: false } },
};

const [proposed, personal] = bookingProposals;

function mount(
  proposals: () => Proposal[],
  routes: RouteMap = {},
  allow: Parameters<typeof meRoute>[0] = { activity: ["read", "create"] },
  shown: components["schemas"]["Contact360"] = view,
  beside: ReactNode = null,
) {
  installFetchStub({
    "GET /me": meRoute(allow, { seat: "full" }),
    "GET /scheduling/proposals": () => jsonResponse({ data: proposals() }),
    ...routes,
  });
  const requests = vi.spyOn(globalThis, "fetch");
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone="UTC">
          {beside}
          <ChannelReplyProvider composer={COMPOSER}>
            <ContactMeetingsTab view={shown} />
          </ChannelReplyProvider>
        </ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { client, requests };
}

it("lists the invitations still waiting on the contact, between upcoming and past", async () => {
  const { requests } = mount(() => [proposed, personal]);
  expect(await screen.findByText("Project discovery")).toBeTruthy();
  expect(
    screen.getAllByRole("heading").map((heading) => heading.textContent),
  ).toEqual(["Upcoming", "Waiting on Dana", "Past"]);
  // A link that offers no times says what it is instead.
  const intro = screen.getByText("Intro call").closest("article");
  expect(intro?.textContent).toContain(
    englishCopy["contact.meetings.personalLink"],
  );
  const zone = "UTC";
  // Each offered time is its own label, so a reader scans them as a set.
  for (const slot of bookingSlots)
    expect(
      screen.getByText(
        `${formatDayMonth(slot.start, "en", zone)} · ${formatTimeRange(slot.start, slot.end, "en", zone)}`,
      ),
    ).toBeTruthy();
  expect(
    screen.getByText(
      `Sent ${formatDayMonth(proposed.created_at, "en", zone)} · expires ${formatDayMonth(proposed.expires_at, "en", zone)}`,
    ),
  ).toBeTruthy();
  // The list is asked for this contact, not for every open proposal.
  const asked = requests.mock.calls
    .map(([input, init]) =>
      input instanceof Request ? input : new Request(input, init),
    )
    .find((request) => request.url.includes("/scheduling/proposals"));
  expect(new URL(asked?.url ?? "").searchParams.get("contact_id")).toBe("p-1");
});

it("hides the waiting section when nothing is waiting", async () => {
  const { client } = mount(() => []);
  await waitFor(() =>
    expect(client.getQueryState(["meeting-proposals", "p-1"])?.status).toBe(
      "success",
    ),
  );
  expect(
    await screen.findByText(englishCopy["contact.meetings.emptyTitle"]),
  ).toBeTruthy();
  expect(screen.queryByRole("heading", { name: /Waiting on/ })).toBeNull();
});

it("withdraws an invitation by archiving it, then reads the list and the timeline again", async () => {
  const user = userEvent.setup();
  let open = [proposed, personal];
  const archived: string[] = [];
  const { client } = mount(() => open, {
    [`DELETE /activities/${proposed.id}`]: () => {
      archived.push(proposed.id);
      open = [personal];
      return jsonResponse({ id: proposed.id });
    },
  });
  const row = (await screen.findByText("Project discovery")).closest("article");
  if (!row) throw new Error("Each proposal is drawn as its own card");
  client.setQueryData(["contact360", "p-1"], view);
  // The rare verb is a glyph beside the row's worded verbs.
  await user.click(
    within(row).getByRole("button", { name: "Withdraw, Project discovery" }),
  );
  const dialog = await screen.findByRole("dialog");
  expect(
    within(dialog).getByText(englishCopy["contact.meetings.withdrawTitle"]),
  ).toBeTruthy();
  await user.click(
    within(dialog).getByRole("button", {
      name: englishCopy["contact.meetings.withdrawConfirm"],
    }),
  );
  await waitFor(() => expect(archived).toEqual([proposed.id]));
  await waitFor(() =>
    expect(screen.queryByText("Project discovery")).toBeNull(),
  );
  expect(screen.getByText("Intro call")).toBeTruthy();
  // The Withdraw button that opened the dialog went with its card.
  await waitFor(() =>
    expect(document.activeElement).toBe(
      screen.getByRole("button", {
        name: englishCopy["scheduling.bookContact"],
      }),
    ),
  );
  // The archived proposal still sits on the contact's timeline until it is read again.
  expect(client.getQueryState(["contact360", "p-1"])?.isInvalidated).toBe(true);
});

it("leaves focus on the booking verb when withdrawing the last invitation turns the tab empty", async () => {
  const user = userEvent.setup();
  let open = [proposed];
  mount(() => open, {
    [`DELETE /activities/${proposed.id}`]: () => {
      open = [];
      return jsonResponse({ id: proposed.id });
    },
  });
  await user.click(
    await screen.findByRole("button", { name: "Withdraw, Project discovery" }),
  );
  const dialog = await screen.findByRole("dialog");
  await user.click(
    within(dialog).getByRole("button", {
      name: englishCopy["contact.meetings.withdrawConfirm"],
    }),
  );

  await screen.findByText(englishCopy["contact.meetings.emptyTitle"]);
  await waitFor(() =>
    expect(document.activeElement).toBe(
      screen.getByRole("button", {
        name: englishCopy["scheduling.bookContact"],
      }),
    ),
  );
});

it("takes a withdrawn invitation's files out of the contact's Documents count", async () => {
  const user = userEvent.setup();
  const docs = contactDocuments(2);
  mount(
    () => [proposed],
    {
      "GET /attachments": () => docs.list(),
      [`DELETE /activities/${proposed.id}`]: () => {
        docs.becomes(1);
        return jsonResponse({ id: proposed.id });
      },
    },
    undefined,
    view,
    docs.strip,
  );
  await docs.shows(2);
  const row = (await screen.findByText("Project discovery")).closest("article");
  if (!row) throw new Error("Each proposal is drawn as its own card");
  await user.click(
    within(row).getByRole("button", { name: "Withdraw, Project discovery" }),
  );
  await user.click(
    within(await screen.findByRole("dialog")).getByRole("button", {
      name: englishCopy["contact.meetings.withdrawConfirm"],
    }),
  );
  await docs.shows(1);
});

it("returns focus to the proposal's Withdraw when the withdrawal is cancelled", async () => {
  const user = userEvent.setup();
  mount(() => [proposed]);
  const row = (await screen.findByText("Project discovery")).closest("article");
  if (!row) throw new Error("Each proposal is drawn as its own card");
  const withdraw = within(row).getByRole("button", {
    name: "Withdraw, Project discovery",
  });
  await user.click(withdraw);
  const dialog = await screen.findByRole("dialog");
  await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
  await waitFor(() => expect(document.activeElement).toBe(withdraw));
});

it("resends an invitation through the composer with the email it was sent with", async () => {
  const user = userEvent.setup();
  mount(() => [proposed]);
  const row = (await screen.findByText("Project discovery")).closest("article");
  if (!row) throw new Error("Each proposal is drawn as its own card");
  await user.click(within(row).getByRole("button", { name: "Resend" }));
  const composer = await screen.findByRole("dialog", { name: "Compose" });
  expect(within(composer).getByText("dana@buyer.example")).toBeTruthy();
  expect(within(composer).getByText("Project discovery")).toBeTruthy();
  // The same words the proposal was first sent with; the list carries no
  // description, so that paragraph is the one left out.
  const body = proposalEmailBody(
    (key, params) => translate("en", key, params),
    { description: "", options: proposed.options, url: proposed.url },
    "en",
    "UTC",
  );
  expect(composer.querySelector("pre")?.textContent).toBe(body);
  expect(body).toContain(proposed.url);
});

it("offers the host's booking link while the page takes bookings", async () => {
  mount(() => [], {
    "GET /scheduling/profile": () => jsonResponse(bookingProfile),
  });
  expect(
    await screen.findByRole("button", {
      name: englishCopy["contact.meetings.copyBookingLink"],
    }),
  ).toBeTruthy();
});

it("lets only the link copied last read Copied, since the clipboard holds one", async () => {
  const user = userEvent.setup();
  const clipboard = stubClipboard("accepts");
  mount(() => [proposed], {
    "GET /scheduling/profile": () => jsonResponse(bookingProfile),
  });
  await user.click(
    await screen.findByRole("button", {
      name: englishCopy["contact.meetings.copyBookingLink"],
    }),
  );
  await screen.findByRole("button", { name: "Copied" });
  await user.click(screen.getByRole("button", { name: "Copy link" }));

  await waitFor(() =>
    expect(clipboard.written).toEqual([
      bookingProfile.public_url,
      proposed.url,
    ]),
  );
  expect(screen.getAllByRole("button", { name: "Copied" })).toHaveLength(1);
  expect(
    screen.getByRole("button", {
      name: englishCopy["contact.meetings.copyBookingLink"],
    }),
  ).toBeTruthy();
});

it("keeps a paused booking link to itself", async () => {
  const { client } = mount(() => [], {
    "GET /scheduling/profile": () =>
      jsonResponse({ ...bookingProfile, enabled: false }),
  });
  await waitFor(() =>
    expect(client.getQueryState(["scheduling-profile"])?.status).toBe(
      "success",
    ),
  );
  expect(
    screen.queryByRole("button", {
      name: englishCopy["contact.meetings.copyBookingLink"],
    }),
  ).toBeNull();
});

it("does not ask for proposals when the reader may not book", async () => {
  const asked = vi.fn(() => [proposed]);
  const { client } = mount(asked, {}, {});
  await waitFor(() =>
    expect(client.getQueryState(["me"])?.status).toBe("success"),
  );
  // The empty tab points at no verb this reader lacks, and holds no empty slot.
  const empty = (
    await screen.findByText(englishCopy["contact.meetings.noneBooked"])
  ).closest(".empty");
  expect(empty?.querySelector(".empty-action")).toBeNull();
  expect(
    screen.queryByRole("button", {
      name: englishCopy["scheduling.bookContact"],
    }),
  ).toBeNull();
  expect(asked).not.toHaveBeenCalled();
  expect(screen.queryByRole("heading", { name: /Waiting on/ })).toBeNull();
});

type Activity = components["schemas"]["Activity"];

function meeting(
  row: Pick<Activity, "id" | "occurred_at"> & Partial<Activity>,
) {
  return {
    occurred_precision: "instant",
    offers_email: false,
    kind: "meeting",
    subject: "Weekly call",
    duration_seconds: 1800,
    is_done: false,
    source: "manual",
    captured_by: "human:u-1",
    content_state: "available",
    created_at: "2026-09-01T08:00:00Z",
    updated_at: "2026-09-01T08:00:00Z",
    ...row,
  } satisfies Activity;
}

function meetingsPage(rows: Activity[], nextCursor?: string) {
  return jsonResponse({
    data: rows,
    page: { has_more: Boolean(nextCursor), next_cursor: nextCursor ?? null },
  });
}

const booked = meeting({
  id: "0198f011-cccc-7000-8000-000000000001",
  occurred_at: "2026-10-02T09:00:00Z",
  meeting_status: "booked",
  invitation_status: "confirmed",
});

const withBooking: components["schemas"]["Contact360"] = {
  ...view,
  next_meeting: {
    activity_id: booked.id,
    starts_at: booked.occurred_at,
    occurred_precision: "instant",
    subject: "Weekly call",
    participants: [{ contact_id: "p-1", full_name: "Dana Buyer" }],
  },
};

it("offers the next meeting's join link and its own page, from the invitation the calendar made", async () => {
  mount(
    () => [],
    {
      "GET /activities": () => meetingsPage([booked]),
      [`GET /scheduling/invitations/${booked.id}`]: () =>
        jsonResponse({
          id: booked.id,
          status: "confirmed",
          start: "2026-10-02T09:00:00Z",
          end: "2026-10-02T09:45:00Z",
          subject: "Weekly call",
          location: "",
          version: 1,
          provider: "gcal",
          video_call: true,
          video_url: "https://meet.google.com/abc-defg-hij",
        }),
    },
    undefined,
    withBooking,
  );
  const join = await screen.findByRole("link", { name: "Join Google Meet" });
  expect(join.getAttribute("href")).toBe(
    englishCopy["scheduling.locationExample"],
  );
  // The end comes from the invitation, which the calendar keeps current.
  expect(
    screen.getByText(
      formatTimeRange(
        "2026-10-02T09:00:00Z",
        "2026-10-02T09:45:00Z",
        "en",
        "UTC",
      ),
    ),
  ).toBeTruthy();
  expect(
    screen.getByRole("link", { name: "Weekly call" }).getAttribute("href"),
  ).toBe(`/#/book/meeting-${booked.id}`);
});

it("asks for no invitation for a meeting that was not booked through Margince", async () => {
  const invitation = vi.fn(() => jsonResponse({}));
  mount(
    () => [],
    {
      "GET /activities": () =>
        meetingsPage([
          { ...booked, invitation_status: null },
          meeting({
            id: "m-held",
            subject: "Discovery call",
            occurred_at: "2026-09-24T08:00:00Z",
          }),
        ]),
      [`GET /scheduling/invitations/${booked.id}`]: invitation,
    },
    undefined,
    withBooking,
  );
  // The list has arrived, so the card knows how the meeting was booked.
  await screen.findByText("Discovery call");
  expect(screen.getByText("Weekly call")).toBeTruthy();
  expect(screen.queryByRole("link", { name: "Weekly call" })).toBeNull();
  expect(invitation).not.toHaveBeenCalled();
});

it("says what became of a meeting only where it is not the ordinary answer", async () => {
  mount(() => [], {
    "GET /activities": () =>
      meetingsPage([
        meeting({
          id: "m-held",
          subject: "Discovery call",
          occurred_at: "2026-09-24T08:00:00Z",
          meeting_status: "held",
        }),
        meeting({
          id: "m-missed",
          subject: "Intro call",
          occurred_at: "2026-09-17T08:00:00Z",
          meeting_status: "no_show",
        }),
      ]),
  });
  const held = await screen.findByRole("region", { name: "Past" });
  await within(held).findByText("Intro call");
  expect(within(held).getAllByText("No-show")).toHaveLength(1);
  expect(
    within(held).queryByText("Held", { selector: ".badge-label" }),
  ).toBeNull();
});

it("shows the face of the colleague who hosted a held meeting, named", async () => {
  mount(() => [], {
    "GET /activities": () =>
      meetingsPage([
        meeting({
          id: "m-held",
          subject: "Site visit",
          occurred_at: "2026-09-24T08:00:00Z",
          meeting_status: "held",
          host_user_id: "u-host",
        }),
      ]),
    "GET /users/names": () =>
      jsonResponse({ data: [{ id: "u-host", display_name: "Lena Fischer" }] }),
  });
  const held = await screen.findByRole("region", { name: "Past" });
  expect(
    await within(held).findByRole("img", { name: "With Lena Fischer" }),
  ).toBeTruthy();
});

it.each([
  [2, false],
  [3, true],
])(
  "draws the meeting rhythm once %i meetings make one: %s",
  async (count, shown) => {
    const days = ["2026-09-24", "2026-08-20", "2026-07-02"].slice(0, count);
    mount(() => [], {
      "GET /activities": () =>
        meetingsPage(
          days.map((day, index) =>
            meeting({
              id: `m-${index}`,
              occurred_at: `${day}T08:00:00Z`,
              meeting_status: "held",
            }),
          ),
        ),
    });
    await within(
      await screen.findByRole("region", { name: "Past" }),
    ).findAllByText("Weekly call");
    const rhythm = screen.queryByRole("region", {
      name: englishCopy["contact.meetings.rhythm.title"],
    });
    expect(Boolean(rhythm)).toBe(shown);
    if (rhythm) expect(rhythm.textContent).toContain("3 held in the past year");
  },
);

it("shows no faces for a held meeting nobody hosted or joined", async () => {
  mount(() => [], {
    "GET /activities": () =>
      meetingsPage([
        meeting({
          id: "m-held",
          subject: "Site visit",
          occurred_at: "2026-09-24T08:00:00Z",
          meeting_status: "held",
        }),
      ]),
  });
  const held = await screen.findByRole("region", { name: "Past" });
  await within(held).findByText("Site visit");
  expect(within(held).queryByRole("img", { name: /^With / })).toBeNull();
});

it("leaves the contact and the signed-in host out of the faces on the contact's own page", async () => {
  const me = "00000000-0000-4000-8000-000000000001";
  mount(() => [], {
    "GET /activities": () =>
      meetingsPage([
        meeting({
          id: "m-own",
          subject: "Site visit",
          occurred_at: "2026-09-24T08:00:00Z",
          meeting_status: "held",
          host_user_id: me,
          links: [{ entity_type: "contact", entity_id: "p-1" }],
        }),
        meeting({
          id: "m-colleague",
          subject: "Budget review",
          occurred_at: "2026-09-17T08:00:00Z",
          meeting_status: "held",
          host_user_id: "u-host",
          links: [{ entity_type: "contact", entity_id: "p-1" }],
        }),
      ]),
    "GET /users/names": () =>
      jsonResponse({
        data: [
          { id: me, display_name: "Test User" },
          { id: "u-host", display_name: "Lena Fischer" },
        ],
      }),
  });
  const held = await screen.findByRole("region", { name: "Past" });
  expect(
    await within(held).findByRole("img", { name: "With Lena Fischer" }),
  ).toBeTruthy();
  expect(within(held).getAllByRole("img", { name: /^With / })).toHaveLength(1);
});

it("tells a failed meetings list once, with one Retry, and draws no second Past panel", async () => {
  mount(() => [], {
    "GET /activities": () =>
      jsonResponse(
        { title: "Internal error", status: 500, code: "internal" },
        500,
      ),
  });
  const upcoming = await screen.findByRole("region", { name: "Upcoming" });
  await within(upcoming).findByRole("button", { name: "Retry" });
  expect(screen.getAllByRole("button", { name: "Retry" })).toHaveLength(1);
  expect(screen.queryByRole("region", { name: "Past" })).toBeNull();
});

it("words the empty tab for booking alone while the reader has no booking link", async () => {
  mount(() => [], { "GET /activities": () => meetingsPage([]) });
  expect(
    await screen.findByText(
      englishCopy["contact.meetings.emptyNote.contactNoLink"],
    ),
  ).toBeTruthy();
});

it("names the notes door by what it opens, with no check mark", async () => {
  mount(
    () => [],
    {
      "GET /activities": () =>
        meetingsPage([
          meeting({
            id: "m-noted",
            subject: "Site visit",
            occurred_at: "2026-09-24T08:00:00Z",
            meeting_status: "held",
            writable: true,
            meeting_notes: "Agreed the pilot.",
          }),
          meeting({
            id: "m-bare",
            subject: "Budget review",
            occurred_at: "2026-09-17T08:00:00Z",
            meeting_status: "held",
            writable: true,
          }),
        ]),
    },
    { activity: ["read", "update"] },
  );
  const held = await screen.findByRole("region", { name: "Past" });
  const withNotes = await within(held).findByRole("button", {
    name: /Edit notes on Site visit/,
  });
  expect(withNotes.textContent).toBe("Notes");
  const without = within(held).getByRole("button", {
    name: /Add notes to Budget review/,
  });
  expect(without.textContent).toBe("Add notes");
});

it("reads older meetings when the reader asks for them", async () => {
  const user = userEvent.setup();
  const pages = [
    meetingsPage(
      [
        meeting({
          id: "m-new",
          subject: "Review",
          occurred_at: "2026-09-24T08:00:00Z",
        }),
      ],
      "c-2",
    ),
    meetingsPage([
      meeting({
        id: "m-old",
        subject: "Kick-off",
        occurred_at: "2026-06-03T08:00:00Z",
      }),
    ]),
  ];
  let read = 0;
  const { requests } = mount(() => [], {
    "GET /activities": () => pages[Math.min(read++, pages.length - 1)],
  });
  await screen.findByText("Review");
  expect(screen.queryByText("Kick-off")).toBeNull();
  await user.click(
    screen.getByRole("button", {
      name: englishCopy["contact.meetings.showOlder"],
    }),
  );
  expect(await screen.findByText("Kick-off")).toBeTruthy();
  expect(
    screen.queryByRole("button", {
      name: englishCopy["contact.meetings.showOlder"],
    }),
  ).toBeNull();
  // Both reads are this contact's meetings; the second continues from the
  // first page's cursor.
  const asked = requests.mock.calls
    .map(([input, init]) =>
      input instanceof Request ? input : new Request(input, init),
    )
    .map((request) => new URL(request.url))
    .filter((url) => url.pathname.endsWith("/activities"));
  expect(asked).toHaveLength(2);
  for (const url of asked) {
    expect(url.searchParams.get("entity_id")).toBe("p-1");
    expect(url.searchParams.getAll("kind")).toEqual(["meeting"]);
  }
  expect(asked[0].searchParams.get("cursor")).toBeNull();
  expect(asked[1].searchParams.get("cursor")).toBe("c-2");
});

it("does not ask for meetings the reader's role may not see", async () => {
  const listed = vi.fn(() => meetingsPage([]));
  mount(() => [], { "GET /activities": listed }, undefined, {
    ...view,
    sections_omitted: ["activities"],
  });
  const held = await screen.findByRole("region", { name: "Past" });
  expect(within(held).getByText(englishCopy["state.withheld"])).toBeTruthy();
  expect(listed).not.toHaveBeenCalled();
  // No rhythm counts meetings it could not read.
  expect(
    screen.queryByRole("region", {
      name: englishCopy["contact.meetings.rhythm.title"],
    }),
  ).toBeNull();
});

it("says how far off each meeting ahead is, on the read's own clock", async () => {
  const soon = meeting({ id: "m-soon", occurred_at: "2026-10-01T23:00:00Z" });
  mount(
    () => [],
    {
      "GET /activities": () =>
        meetingsPage([
          meeting({
            id: "m-later",
            subject: "Rollout",
            occurred_at: "2026-10-09T09:00:00Z",
          }),
          meeting({
            id: "m-next",
            subject: "Review",
            occurred_at: "2026-10-02T09:00:00Z",
          }),
          soon,
        ]),
    },
    undefined,
    {
      ...view,
      // Late in the evening, so a meeting at 23:00 is still today and one the
      // next morning is tomorrow, whatever the clock of the machine reading it.
      as_of: "2026-10-01T22:30:00Z",
      next_meeting: {
        activity_id: soon.id,
        starts_at: soon.occurred_at,
        occurred_precision: "instant",
        subject: "Weekly call",
      },
    },
  );
  const upcoming = await screen.findByRole("region", { name: "Upcoming" });
  await within(upcoming).findByText("Rollout");
  expect(within(upcoming).getByText("Today")).toBeTruthy();
  expect(within(upcoming).getByText("Tomorrow")).toBeTruthy();
  expect(within(upcoming).getByText("In 8 days")).toBeTruthy();
});

it("lists a meeting that was called off with what became of it, not as upcoming", async () => {
  mount(() => [], {
    "GET /activities": () =>
      meetingsPage([
        meeting({
          id: "m-off",
          subject: "Site visit",
          occurred_at: "2026-10-07T09:00:00Z",
          meeting_status: "canceled",
        }),
      ]),
  });
  const held = await screen.findByRole("region", { name: "Past" });
  await within(held).findByText("Site visit");
  expect(within(held).getByText("Canceled")).toBeTruthy();
  expect(
    within(screen.getByRole("region", { name: "Upcoming" })).queryByText(
      "Site visit",
    ),
  ).toBeNull();
});

it("reads the next meeting's own row when a busy calendar pushed it off the first page", async () => {
  const later = Array.from({ length: 3 }, (_, index) =>
    meeting({
      id: `m-later-${index}`,
      subject: `Later call ${index}`,
      occurred_at: `2026-10-1${index}T09:00:00Z`,
    }),
  );
  const row = vi.fn(() => jsonResponse(booked));
  mount(
    () => [],
    {
      "GET /activities": () => meetingsPage(later, "c-2"),
      [`GET /activities/${booked.id}`]: row,
      [`GET /scheduling/invitations/${booked.id}`]: () =>
        jsonResponse({
          id: booked.id,
          status: "confirmed",
          start: booked.occurred_at,
          end: "2026-10-02T09:30:00Z",
          subject: "Weekly call",
          location: "",
          version: 1,
          provider: "graphcal",
          video_call: true,
          video_url: "https://teams.microsoft.com/l/meetup-join/abc",
        }),
    },
    undefined,
    withBooking,
  );
  expect(
    await screen.findByRole("link", { name: "Join Microsoft Teams" }),
  ).toBeTruthy();
  expect(row).toHaveBeenCalledTimes(1);
});

it("does not call the held list empty, or count what is ahead, while a page is still unread", async () => {
  // A first page of meetings still ahead: the held ones, and perhaps more
  // ahead, are on the next page.
  mount(() => [], {
    "GET /activities": () =>
      meetingsPage(
        [
          meeting({
            id: "m-a",
            subject: "Planning",
            occurred_at: "2026-10-08T09:00:00Z",
          }),
          meeting({
            id: "m-b",
            subject: "Review",
            occurred_at: "2026-10-06T09:00:00Z",
          }),
        ],
        "c-2",
      ),
  });
  const upcoming = await screen.findByRole("region", { name: "Upcoming" });
  await within(upcoming).findByText("Planning");
  expect(within(upcoming).queryByText("2")).toBeNull();
  const held = screen.getByRole("region", { name: "Past" });
  expect(
    within(held).queryByText(englishCopy["contact.meetings.noneLogged"]),
  ).toBeNull();
  expect(
    within(held).getByRole("button", {
      name: englishCopy["contact.meetings.showOlder"],
    }),
  ).toBeTruthy();
});

it.each([false, undefined])(
  "keeps proposal reads but offers no booking without attach rights: %s",
  async (attachable) => {
    const { client } = mount(
      () => [proposed],
      {},
      { activity: ["read", "create"], contact: ["read", "update"] },
      { ...view, contact: { ...view.contact, attachable } },
    );
    expect(await screen.findByText("Project discovery")).toBeTruthy();
    await waitFor(() =>
      expect(client.getQueryState(["me"])?.status).toBe("success"),
    );
    expect(
      screen.queryByRole("button", {
        name: englishCopy["scheduling.bookContact"],
      }),
    ).toBeNull();
    // The page's View only chip holds the reason for this contact.
    expect(
      screen.queryByText(translate("en", "contact.attachRefused")),
    ).toBeNull();
  },
);

it("says once why it offers no booking when the contact is the reader's to edit", async () => {
  mount(
    () => [proposed],
    {},
    { activity: ["read"], contact: ["read", "update"] },
    { ...view, contact: { ...view.contact, writable: true } },
  );
  expect(
    await screen.findAllByText(englishCopy["contact.meetings.bookRefused"]),
  ).toHaveLength(1);
  expect(
    screen.queryByRole("button", {
      name: englishCopy["scheduling.bookContact"],
    }),
  ).toBeNull();
});
