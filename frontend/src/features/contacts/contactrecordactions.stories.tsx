// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { MenuGroup, OverflowMenu } from "../../design-system/overflowmenu";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactRecordActions } from "./contactrecordactions";

type Contact = components["schemas"]["Contact"];

// The record's core write verbs as the contact header draws them: the Admin
// and Remove groups that close its OverflowMenu, each row led by its glyph. The
// menu is what the story is FOR — these verbs have no standalone face, so a
// story showing them in a bare row would document a shape the product does not
// have.
const meta: Meta = {
  title: "Records/Contact 360/Write verbs",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const ANNA: Contact = {
  id: "p-1",
  full_name: "Anna Weber",
  title: "Head of Procurement",
  emails: [
    {
      id: "e-1",
      contact_id: "p-1",
      email: "anna.weber@brandt.example",
      email_type: "work",
      is_primary: true,
      position: 0,
      source: "manual",
      captured_by: "human:u1",
    },
  ],
  version: 3,
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-05-01T08:00:00Z",
  updated_at: "2026-07-01T08:00:00Z",
};

// The real hook rather than a hand-built ObjectCustomFields: the schema read
// is what decides which rows the edit form carries, and a fixture standing in
// for it would document a form the product does not build.
function ContactMenu({
  contact,
  disabledReasonId,
}: Readonly<{ contact: Contact; disabledReasonId?: string }>) {
  return (
    <OverflowMenu label="More actions" glyphs="action">
      {/* The caller's own groups come first; on the record page these are
          Act, Organise and Inspect. */}
      <MenuGroup>
        <Button action="share">Share</Button>
      </MenuGroup>
      <ContactRecordActions
        contact={contact}
        disabledReasonId={disabledReasonId}
      />
    </OverflowMenu>
  );
}

const ROUTES = {
  "GET /me": meRoute({ contact: ["read", "update"] }),
  "GET /custom-fields": () =>
    jsonResponse({ page: { has_more: false }, data: [] }),
};

export const OpenMenu: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <ContactMenu contact={ANNA} />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the menu opens from the More actions button, which no prop presses

    // The panel portals to the body, so it is reached through `screen` and
    // never through a canvas-scoped query.
    await userEvent.click(screen.getByRole("button", { name: "More actions" }));
    await waitFor(() =>
      expect(screen.getByTestId("archive-record")).toBeVisible(),
    );
  },
};

// An archived record is read-only, and the rows say so rather than
// disappearing: a missing control states nothing about the record, a refused
// one names the reason (STATE-4a). The sentence belongs to the page, and each
// row points at it.
export const RefusedByArchive: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <ContactMenu
          contact={{ ...ANNA, archived_at: "2026-07-13T00:00:00Z" }}
          disabledReasonId="contact-archived"
        />
        <p id="contact-archived" className="t-caption">
          This contact is archived, so it takes no changes.
        </p>
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the menu opens from the More actions button, which no prop presses
    await userEvent.click(screen.getByRole("button", { name: "More actions" }));
    await waitFor(() =>
      expect(screen.getByTestId("archive-record")).toBeVisible(),
    );
  },
};

// A role that only reads: Archive names the role, since no owner can lift it.
export const ArchiveRefusedReadOnlyRole: Story = {
  render: () => {
    installFetchStub({ ...ROUTES, "GET /me": meRoute({ contact: ["read"] }) });
    return (
      <StoryProviders>
        <ContactMenu contact={{ ...ANNA, archivable: false }} />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the menu opens from the More actions button, which no prop presses
    await userEvent.click(screen.getByRole("button", { name: "More actions" }));
    // Merge and Archive both name the role.
    await waitFor(() =>
      expect(
        screen.getAllByText(englishCopy["record.roleReadsOnly"])[0],
      ).toBeVisible(),
    );
  },
};

// A writing role on somebody else's contact: Archive is its owner's or a manager's.
export const ArchiveRefusedNotYours: Story = {
  render: () => {
    installFetchStub(ROUTES);
    return (
      <StoryProviders>
        <ContactMenu contact={{ ...ANNA, archivable: false }} />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the menu opens from the More actions button, which no prop presses
    await userEvent.click(screen.getByRole("button", { name: "More actions" }));
    await waitFor(() =>
      expect(
        screen.getByText(englishCopy["record.archiveRefused"]),
      ).toBeVisible(),
    );
  },
};
