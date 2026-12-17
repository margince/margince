// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent } from "storybook/test";
import type { components } from "../../api/schema";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactsScreen } from "./contacts";

type Contact = components["schemas"]["Contact"];

// ContactsScreen reads through the api client on mount — fixtures mirror
// contacts.test.tsx's `anna`.
const meta: Meta = {
  title: "Records/Contacts",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const anna = {
  id: "p-1",
  full_name: "Anna Weber",
  title: "Head of Procurement",
  emails: [{ id: "e-1", email: "anna.weber@brandt.example", is_primary: true }],
  captured_by: "connector:gmail",
  source: "gmail",
  version: 1,
};

// A title and an employer, an employer alone, and neither.
const team = [
  {
    ...anna,
    primary_email: "anna.weber@brandt.example",
    employer: { company_id: "o-1", company_name: "Brandt Automotive" },
  },
  {
    ...anna,
    id: "p-2",
    full_name: "Jonas Keller",
    title: null,
    employer: { company_id: "o-1", company_name: "Brandt Automotive" },
  },
  { ...anna, id: "p-3", full_name: "Mira Hoang", title: null },
];

// The employer rides on the edge and company grants, so a seat that is sent
// one holds both.
const READS_EMPLOYERS: GrantSpec = {
  relationship: ["read"],
  company: ["read"],
};

function renderTeam() {
  installFetchStub({
    "GET /me": meRoute({ ...READS_EMPLOYERS, contact: ["read", "update"] }),
    "GET /contacts": () =>
      jsonResponse({
        data: team,
        page: { next_cursor: null, has_more: false },
      }),
  });
  return (
    <StoryProviders>
      <ContactsScreen />
    </StoryProviders>
  );
}

/** Each name leads with the contact's monogram; the title stays beside it. */
export const ContactsList: Story = {
  render: renderTeam,
};

/** `#/contacts/new`: the list with its create form open, as `C` opens it. */
export const CreateFormOpen: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read", "create"] }),
      "GET /contacts": () =>
        jsonResponse({
          data: [anna],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ContactsScreen startCreating />
      </StoryProviders>
    );
  },
};

/** Each address carries its copy glyph, which copies and opens nothing. */
export const ContactsListCopyAddress: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read", "update"] }),
      "GET /contacts": () =>
        jsonResponse({
          data: [{ ...anna, primary_email: "anna.weber@brandt.example" }],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ContactsScreen />
      </StoryProviders>
    );
  },
};

/** Each address's copy glyph waits for its row: only the hovered row shows one. */
export const ContactsListCopyOnRowHover: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read", "update"] }),
      "GET /contacts": () =>
        jsonResponse({
          data: [
            { ...anna, primary_email: "anna.weber@brandt.example" },
            {
              ...anna,
              id: "p-2",
              full_name: "Jonas Keller",
              primary_email: "jonas.keller@brandt.example",
            },
            {
              ...anna,
              id: "p-3",
              full_name: "Mira Hoang",
              primary_email: "mira.hoang@brandt.example",
            },
          ],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ContactsScreen />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the hover over a row, which no prop sets
    const address = await screen.findByText("jonas.keller@brandt.example");
    await userEvent.hover(address);
  },
};

/** A seat without the edge grant is sent no employer, so each one reads hidden. */
export const ContactsListEmployerHidden: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read"] }),
      "GET /contacts": () =>
        jsonResponse({
          data: team.map((contact) => ({ ...contact, employer: undefined })),
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ContactsScreen />
      </StoryProviders>
    );
  },
};

/** On a phone the title leaves the name for line two, ahead of the employer. */
export const ContactsListPhone: Story = {
  render: renderTeam,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// A seat that adds contacts: the head fills New contact, with the import beside.
function renderForWriter(data: readonly unknown[]) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({
        ...READS_EMPLOYERS,
        contact: ["read", "create", "update"],
      }),
      "GET /contacts": () =>
        jsonResponse({ data, page: { next_cursor: null, has_more: false } }),
    });
    return (
      <StoryProviders>
        <ContactsScreen />
      </StoryProviders>
    );
  };
}

export const ContactsListWithCreate: Story = { render: renderForWriter(team) };

export const ContactsListWithCreatePhone: Story = {
  render: renderForWriter(team),
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** The first-run list offers New contact after its sentence. */
export const ContactsListFirstRun: Story = { render: renderForWriter([]) };

// The list stories below are all about what the TABLE shows, so they share one
// session and it is the smallest one that makes the read legitimate: a contact
// reader. ContactsScreen gates no affordance on a grant — the archived badge
// paints off the row's own archived_at rather than off a delete verb — so a
// wider grant would claim affordances none of these stories draw.
const contactsReader = meRoute({ contact: ["read"] });

// The empty list: no rows, the "unit.contacts" copy from ListSurface's
// generic empty branch (table.none), nothing else on the page to distract
// from it.
export const ContactsListEmpty: Story = {
  render: () => {
    installFetchStub({
      "GET /me": contactsReader,
      "GET /contacts": () =>
        jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ContactsScreen />
      </StoryProviders>
    );
  },
};

// A never-resolving GET is the house pattern for a pending story: the query
// never settles, so ListTable stays on its skeleton rows rather than racing
// a timer against Storybook's own render.
export const ContactsListLoading: Story = {
  render: () => {
    installFetchStub({
      "GET /me": contactsReader,
      "GET /contacts": () => new Promise<Response>(() => undefined),
    });
    return (
      <StoryProviders>
        <ContactsScreen />
      </StoryProviders>
    );
  },
};

// A non-2xx body is what useListQuery's isError branch renders: the problem
// detail plus the retry button (listquery.tsx's `problem` slot), never a
// thrown exception the story would surface as a broken render instead.
//
// The session holds no contact grant, which is the same fact the 403 detail
// states — a fixture carrying contact:read here would have the seat and the
// server disagreeing about the very scope the story is showing refused.
export const ContactsListFailed: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({}, { roles: ["rep"] }),
      "GET /contacts": () =>
        jsonResponse(
          { title: "Forbidden", detail: "missing scope contacts:read" },
          403,
        ),
    });
    return (
      <StoryProviders>
        <ContactsScreen />
      </StoryProviders>
    );
  },
};

// has_more: true with a next_cursor is what lights the pager's "next" button
// even though only one page has loaded yet (design-system/listtable.tsx's
// Pager: `disabled={current === lastPage && !hasMore}`), so the load-more
// affordance is that button, not a separate control.
export const ContactsListMorePages: Story = {
  render: () => {
    installFetchStub({
      "GET /me": contactsReader,
      "GET /contacts": () =>
        jsonResponse({
          data: [anna],
          page: { next_cursor: "cursor-2", has_more: true },
        }),
    });
    return (
      <StoryProviders>
        <ContactsScreen />
      </StoryProviders>
    );
  },
};

// A row whose archived_at is set: the warning badge next to the name
// (contacts.tsx's name column) renders off the row's own field, independent
// of the includeArchived toggle's checked state. The checkbox itself starts
// unchecked every render (useListQuery seeds includeArchived: false with no
// prop to override it) and only flips on click, so this story shows the
// badge a toggled-on list would surface without claiming the checkbox is
// lit.
const archivedContact: Contact = {
  id: "p-2",
  full_name: "Mara Voss",
  title: "Former Head of Ops",
  // Every field the contract makes required, not just the ones the row
  // happens to paint: a partial email object still satisfies the response
  // stub, whose body is `unknown`, so the shape only fails where it is
  // typed. Typing it here is what catches the omission at all.
  emails: [
    {
      id: "e-2",
      email: "mara.voss@brandt.example",
      email_type: "work",
      is_primary: true,
      position: 0,
      source: "manual",
      captured_by: "human:u1",
    },
  ],
  captured_by: "human:u1",
  source: "manual",
  version: 1,
  created_at: "2026-05-01T08:00:00Z",
  updated_at: "2026-07-01T08:00:00Z",
  archived_at: "2026-07-01T08:00:00Z",
};

export const ContactsListArchivedRow: Story = {
  render: () => {
    installFetchStub({
      "GET /me": contactsReader,
      "GET /contacts": () =>
        jsonResponse({
          data: [anna, archivedContact],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ContactsScreen />
      </StoryProviders>
    );
  },
};
