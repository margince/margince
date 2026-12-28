// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import type { components } from "../../api/schema";
import {
  type ActivityGate,
  contactOnSight,
  useActivityGate,
} from "../../components/activitygate";
import { en } from "../../i18n/en";
import { openedMenuLines } from "../../testing/overflowmenu.play";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactActions } from "./contactactions";

type Contact360 = components["schemas"]["Contact360"];

// The contact header's action row: the verbs a rep reaches for daily in the
// open, everything else one press behind the ellipsis. The division is what
// the story is for — read the row closed first, then the menu.
const meta: Meta = {
  title: "Records/Contact 360/Header actions",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const CAPTURED = {
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-05-01T08:00:00Z",
  updated_at: "2026-07-01T08:00:00Z",
} as const;

// With an address and a number on file, so the lead verb is the mail one and
// Call dials. Each missing way to reach them is its own story below.
const VIEW: Contact360 = {
  as_of: "2026-08-13T09:00:00Z",
  contact: {
    id: "p-1",
    full_name: "Anna Weber",
    title: "Head of Procurement",
    writable: true,
    attachable: true,
    version: 3,
    primary_email: "anna.weber@brandt.example",
    emails: [
      {
        id: "e-1",
        contact_id: "p-1",
        email: "anna.weber@brandt.example",
        email_type: "work",
        is_primary: true,
        position: 0,
        ...CAPTURED,
      },
    ],
    phones: [
      {
        id: "ph-1",
        contact_id: "p-1",
        phone: "+49 30 1234 5678",
        phone_type: "work",
        is_primary: true,
        position: 0,
        ...CAPTURED,
      },
    ],
    ...CAPTURED,
  },
  sections_omitted: [],
  activities: { data: [], page: { has_more: false } },
  deal_roles: { data: [], page: { has_more: false } },
  profile_fields: [],
};

const ROUTES = {
  "GET /me": meRoute(
    { contact: ["read", "update"], activity: ["create"] },
    { seat: "full" },
  ),
  "GET /custom-fields": () =>
    jsonResponse({ page: { has_more: false }, data: [] }),
  // Which messaging providers exist is a deployment fact, so a channel has no
  // name until the directory supplies one.
  "GET /channel-providers": () => jsonResponse({ data: [] }),
  // The reader's own connected mailbox, which is what makes an address on the
  // page the composer's rather than their mail client's.
  "GET /connectors": () =>
    jsonResponse({
      data: [{ id: "g1", provider: "gmail", status: "connected", scopes: [] }],
    }),
};

function Header({
  view = VIEW,
  activity,
  refusedReasonId,
  writeRefusalId,
}: Readonly<{
  view?: Contact360;
  activity?: ActivityGate;
  refusedReasonId?: string;
  writeRefusalId?: string;
}>) {
  return (
    // The head's own bar class, so the verbs draw as the icon row they are on
    // the record page.
    <div style={{ maxWidth: "18.75rem" }}>
      <div className="record-split-verbs">
        <ContactActions
          view={view}
          contactId={view.contact.id}
          onWrite={() => undefined}
          onResearch={() => undefined}
          onLogActivity={() => undefined}
          onAddTask={() => undefined}
          activity={activity}
          refusedReasonId={refusedReasonId}
          writeRefusalId={writeRefusalId}
        />
      </div>
    </div>
  );
}

export const Closed: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <Header />
      </StoryProviders>
    );
  },
};

// Every secondary verb, in its group, each led by its glyph. Archive is last
// because it is the destructive one.
export const MenuOpen: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <Header />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the menu opens from the More actions button, which no prop presses

    // The panel portals to the body, so it is reached through `screen` and
    // never through a canvas-scoped query.
    await userEvent.click(
      screen.getByRole("button", { name: en["record.moreActions"] }),
    );
    await waitFor(() =>
      expect(screen.getByTestId("archive-record")).toBeVisible(),
    );
  },
};

// A contact this reader may not change. The verbs that write the record are
// left out of the menu, and the page's one sentence says why. Logging and mail
// carry gates of their own, so the activity verbs stay.
export const RefusedWrites: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <Header
          view={{ ...VIEW, contact: { ...VIEW.contact, writable: false } }}
          refusedReasonId="contact-not-writable"
        />
        <p id="contact-not-writable" className="t-caption">
          You cannot change this contact. Ask their owner to share them with
          you.
        </p>
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the menu opens from the More actions button, which no prop presses
    await userEvent.click(
      screen.getByRole("button", { name: en["record.moreActions"] }),
    );
    await screen.findByRole("button", { name: en["log.addTask"] });
  },
};

// Nowhere to write to: the lead verb explains itself rather than merely
// dimming, and the rest of the row is untouched.
export const NoTransport: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <Header
          view={{
            ...VIEW,
            contact: { ...VIEW.contact, emails: [], primary_email: null },
          }}
        />
      </StoryProviders>
    );
  },
};

// Nowhere to write to, and the rail states why. The verb points at that
// sentence and shows it in its tip.
export const NoTransportStatedByThePage: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <Header
          view={{
            ...VIEW,
            contact: { ...VIEW.contact, emails: [], primary_email: null },
          }}
          writeRefusalId="write-refused"
        />
        <p id="write-refused" className="t-caption">
          {en["contact.action.noTransport"]}
        </p>
      </StoryProviders>
    );
  },
};

// Reachable only on a chat this reader's team setting keeps from them. No reply
// is offered, and the verb names the chat rather than "no thread".
export const ChatNotShared: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <Header
          view={{
            ...VIEW,
            contact: {
              ...VIEW.contact,
              emails: [],
              primary_email: null,
              reachability: [
                { provider: "whatsapp", reachable: true, since: VIEW.as_of },
              ],
            },
            activities: {
              data: [
                {
                  id: "wa-unread",
                  kind: "message",
                  channel_provider: "whatsapp",
                  content_state: "withheld",
                  occurred_at: VIEW.as_of,
                  occurred_precision: "instant",
                  offers_email: false,
                  is_done: true,
                  source: "whatsapp",
                  captured_by: "system:capture",
                  created_at: VIEW.as_of,
                  updated_at: VIEW.as_of,
                },
              ],
              page: { has_more: false },
            },
          }}
        />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the reason is a tooltip, which only hovering opens
    const host = screen
      .getByRole("button", { name: en["contact.action.write"] })
      .closest(".icon-action");
    if (!(host instanceof HTMLElement)) throw new Error("no tooltip host");
    await userEvent.hover(host);
    await screen.findByRole("tooltip");
  },
};

// A role that may change the contact but not log activity: Email, Meet and Log
// are left out of the row.
export const LogRefused: Story = {
  render: () => {
    installFetchStub({
      ...ROUTES,
      "GET /me": meRoute({ contact: ["read", "update"] }, { seat: "full" }),
    });
    return (
      <StoryProviders>
        <Header />
      </StoryProviders>
    );
  },
};

// An archived contact takes no activity either: every verb points at the
// page's one sentence, and no second refusal is printed beside it.
export const Archived: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <Header
          view={{
            ...VIEW,
            contact: {
              ...VIEW.contact,
              writable: false,
              archived_at: "2026-08-14T09:00:00Z",
            },
          }}
          refusedReasonId="contact-archived"
        />
        <p id="contact-archived" className="t-caption">
          {en["contact.rail.archivedReadOnly"]}
        </p>
      </StoryProviders>
    );
  },
};

// The page's own gate on a contact this reader may only view: they may log on a
// deal of theirs, so Log stays, and Meet, which names no deal, is left out.
function ViewOnlyHeader() {
  const contact = { ...VIEW.contact, writable: false, attachable: false };
  const activity = useActivityGate("contact", contactOnSight(contact));
  return <Header view={{ ...VIEW, contact }} activity={activity} />;
}
export const ViewOnly: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <ViewOnlyHeader />
      </StoryProviders>
    );
  },
};

// A reader who may only read: Act, Admin and Remove empty out, and only the
// one separator between Organise and Inspect is left standing.
export const ReadShare: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <Header
          view={{
            ...VIEW,
            contact: { ...VIEW.contact, writable: false, attachable: false },
          }}
        />
      </StoryProviders>
    );
  },
  play: async () => {
    // browser: css-visibility, an emptied group draws neither itself nor its separator
    const lines = await openedMenuLines(
      screen.getByRole("button", { name: en["record.moreActions"] }),
    );
    await expect(lines.filter((line) => line === "|")).toHaveLength(1);
    await expect(lines.at(0)).toBe(en["record.copyLink"]);
    await expect(lines.at(-1)).toBe(en["contact.action.research"]);
  },
};

export const ReadShareDark: Story = {
  ...ReadShare,
  globals: { theme: "dark" },
};
