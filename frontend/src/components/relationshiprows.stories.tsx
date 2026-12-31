// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { Users } from "../design-system/icons";
import { en } from "../i18n/en";
import { type GrantSpec, READS_RECORDS } from "../testing/mefixture";
import { recordNamesRoutes } from "../testing/recordnames.testkit";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../testing/story-utils";
import { lineTops } from "../testing/textlines";
import { RelationshipRows, RelationshipsTab } from "./relationshiprows";

// The rows without their panel, the shape the deal's committee card mounts.
// The remove dialog portals to document.body, so it is reached via `screen`.
const meta: Meta = {
  title: "Records/Record 360/Relationship rows",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const employmentRel = {
  id: "rel-1",
  kind: "employment",
  contact_id: "p-1",
  company_id: "o-1",
  role: "cto",
  is_current_primary: true,
  started_at: "2024-01-01",
  ended_at: null,
  source: "manual",
  captured_by: "human:u1",
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const editableRel = { ...employmentRel, can_update: true };

// A refused hard delete keeps the dialog open and says why under the question.
export const RemoveRefused: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [{ ...employmentRel, can_archive: true, can_update: true }],
            page: { next_cursor: null, has_more: false },
          }),
        "DELETE /relationships/rel-1": () =>
          jsonResponse(
            {
              type: "about:blank",
              title: "Relationship in use",
              status: 409,
              detail: "This edge is the contact's current primary employment.",
            },
            409,
          ),
      },
      { ...READS_RECORDS, relationship: ["create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <RelationshipRows scope={{ contact_id: "p-1" }} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the refusal shows only after the removal is confirmed and the server answers
    await userEvent.click(
      await within(canvasElement).findByTestId("remove-relationship"),
    );
    await userEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Remove",
      }),
    );
    await screen.findByRole("alert");
  },
};

const partnerRel = {
  ...employmentRel,
  id: "rel-2",
  kind: "partner_of",
  role: "Implementation partner",
  contact_id: null,
  counterparty_company_id: "o-2",
  is_current_primary: false,
};

const WRITES_EDGES: GrantSpec = {
  ...READS_RECORDS,
  contact: ["read", "update"],
  company: ["read", "update"],
  relationship: ["create", "update", "delete"],
};

const edgeAnswers = (update: boolean, archive = update) => ({
  can_update: update,
  can_archive: archive,
});

// Two jobs, one on the reader's own contact and one on a colleague's, and a
// partnership. A job hangs on its contact, and a partnership on the company.
function CompanyEdges({
  contact = false,
  company = false,
  removes = true,
  refusedReasonId,
}: Readonly<{
  contact?: boolean;
  company?: boolean;
  // Whether the role holds the delete grant.
  removes?: boolean;
  refusedReasonId?: string;
}>) {
  stubWithSession(
    {
      ...recordNamesRoutes({
        contact: { "p-1": "Dana Buyer", "p-2": "Jonas Keller" },
        company: { "o-2": "Nordlicht Systems GmbH" },
      }),
      "GET /relationships": () =>
        jsonResponse({
          data: [
            { ...employmentRel, ...edgeAnswers(contact, contact && removes) },
            {
              ...employmentRel,
              id: "rel-3",
              contact_id: "p-2",
              role: "Head of procurement",
              ...edgeAnswers(false),
            },
            { ...partnerRel, ...edgeAnswers(company, company && removes) },
          ],
          page: { next_cursor: null, has_more: false },
        }),
      "GET /contacts": () =>
        jsonResponse({
          data: [
            { id: "p-1", full_name: "Dana Buyer", writable: true },
            { id: "p-2", full_name: "Dana Keller", writable: false },
          ],
          page: { next_cursor: null, has_more: false },
        }),
    },
    WRITES_EDGES,
  );
  return (
    <StoryProviders>
      <RelationshipsTab
        scope={{ company_id: "o-1" }}
        scopeWritable={company}
        refusedReasonId={refusedReasonId}
      />
      <span id="page-reason" className="sr-only">
        {en["record.archivedReadOnly"]}
      </span>
    </StoryProviders>
  );
}

// The reader's own contact at a company they may only view: that contact's job
// keeps its verbs, and the other rows have none.
export const MixedOwnContact: Story = {
  render: () => <CompanyEdges contact />,
};

export const MixedOwnContactPhone: Story = {
  ...MixedOwnContact,
  tags: ["uat-phone"],
};

export const MixedOwnContactDark: Story = {
  ...MixedOwnContact,
  globals: { theme: "dark" },
};

// The same reader without the delete grant: Edit stands alone.
export const MixedEditOnly: Story = {
  render: () => <CompanyEdges contact removes={false} />,
};

// The reader's own company, with contacts that belong to colleagues: only the
// partnership keeps its verbs.
export const MixedOwnCompany: Story = {
  render: () => <CompanyEdges company />,
};

// No row is this reader's to change: the edges alone, with no column for verbs.
export const ViewOnly: Story = {
  render: () => <CompanyEdges />,
};

// An archived company keeps the verbs, refused by the page's sentence.
export const Archived: Story = {
  render: () => <CompanyEdges refusedReasonId="page-reason" />,
};

export const ArchivedPhone: Story = { ...Archived, tags: ["uat-phone"] };

// Add on a company the reader may only view offers one kind, a job. A
// colleague's contact is listed with the reason it cannot be picked.
export const AddOwnContactOnly: Story = {
  ...MixedOwnContact,
  play: async ({ canvasElement }) => {
    // state: the form and its search answer open only on a press and a typed name
    await userEvent.click(
      await within(canvasElement).findByTestId("add-relationship"),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await userEvent.type(
      dialog.getByRole("combobox", { name: /^Contact/ }),
      "Dana",
    );
    await dialog.findByRole("option", { name: "Dana Buyer" });
  },
};

export const AddOwnContactOnlyPhone: Story = {
  ...AddOwnContactOnly,
  tags: ["uat-phone"],
};

// A deal role reads in the reader's words, in the row and in its edit form,
// never as the key the coverage rules count.
export const StakeholderRoleInVietnamese: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [
              {
                ...employmentRel,
                can_update: true,
                kind: "deal_stakeholder",
                deal_id: "d-1",
                company_id: undefined,
                role: "economic_buyer",
                is_current_primary: false,
              },
            ],
            page: { next_cursor: null, has_more: false },
          }),
      },
      { ...READS_RECORDS, relationship: ["read", "update"] },
    );
    return (
      <StoryProviders locale="vi">
        <RelationshipRows scope={{ deal_id: "d-1" }} />
      </StoryProviders>
    );
  },
};

export const CompanyContactsWithDates: Story = {
  render: () => {
    stubWithSession(
      {
        ...recordNamesRoutes({
          contact: {
            "p-1": "Dana Buyer",
            "p-2": "Maximiliane Oberhauser-Lindqvist",
          },
        }),
        "GET /relationships": () =>
          jsonResponse({
            data: [
              {
                ...editableRel,
                started_at: "2023-01-01",
                ended_at: "2024-05-01",
                is_current_primary: false,
              },
              {
                ...editableRel,
                id: "rel-2",
                contact_id: "p-2",
                role: "Head of procurement and supplier development",
                started_at: "2024-06-01",
              },
              { ...editableRel, id: "rel-3", started_at: null },
              {
                ...editableRel,
                id: "rel-4",
                started_at: "2021-03-01",
                employment_status: "unknown",
                is_current_primary: false,
              },
              {
                ...editableRel,
                id: "rel-5",
                started_at: null,
                ended_at: "2022-12-01",
                is_current_primary: false,
              },
            ],
            page: { next_cursor: null, has_more: false },
          }),
      },
      { ...READS_RECORDS, relationship: ["create", "update", "delete"] },
    );
    return (
      <StoryProviders>
        <RelationshipsTab scope={{ company_id: "o-1" }} />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // browser: layout, a dated range breaks only between its dates and the table stays unfolded
    await datesStayWhole(canvasElement);
    await expectUnfolded(canvasElement);
  },
};

// Unfolded but squeezed below the width its cells ask for: the columns give
// way, and only here does a date need holding whole.
export const CompanyContactsWithDatesSqueezed: Story = {
  ...CompanyContactsWithDates,
  decorators: [
    (Story) => (
      <div style={{ inlineSize: 640 }}>
        <Story />
      </div>
    ),
  ],
};

async function expectUnfolded(canvasElement: HTMLElement) {
  await expect(
    within(canvasElement).getByRole("columnheader", { name: "Dates" }),
  ).toBeVisible();
  const row = canvasElement.querySelector("tbody > tr");
  if (!row) throw new Error("the table drew no row");
  await expect(getComputedStyle(row).display).toBe("table-row");
}

// A dated range breaks only between its dates, and the page never scrolls.
async function datesStayWhole(canvasElement: HTMLElement) {
  await within(canvasElement).findByText("Maximiliane Oberhauser-Lindqvist");
  const dates = [...canvasElement.querySelectorAll(".relationshiprows-date")];
  await expect(dates).toHaveLength(7);
  for (const date of dates) {
    await waitFor(() => expect(lineTops(date).size).toBe(1));
  }
  for (const date of dates) {
    const cell = date.closest("td");
    if (!cell) throw new Error("a date sits outside a table cell");
    await expect(lineTops(cell).size).toBeLessThanOrEqual(2);
  }
  const page = document.documentElement;
  await expect(page.scrollWidth).toBeLessThanOrEqual(page.clientWidth);
}

// Folded, every cell stays inside the table's box: nothing scrolls sideways.
export const CompanyContactsWithDatesPhone: Story = {
  ...CompanyContactsWithDates,
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, folded rows keep every cell inside the table's box
    await datesStayWhole(canvasElement);
    const box = canvasElement.querySelector(".table-scroll");
    if (!box) throw new Error("the table drew no scroll box");
    await expect(box.scrollWidth).toBeLessThanOrEqual(box.clientWidth);
    const edge = box.getBoundingClientRect().right;
    for (const row of box.querySelectorAll("tbody > tr")) {
      await expect(getComputedStyle(row).display).toBe("flex");
      for (const cell of row.querySelectorAll("td")) {
        await expect(cell.getBoundingClientRect().right).toBeLessThanOrEqual(
          edge + 0.5,
        );
      }
    }
  },
};

export const CompanyContactsWithDatesPhoneDark: Story = {
  ...CompanyContactsWithDatesPhone,
  globals: { theme: "dark" },
  tags: ["uat-phone"],
};

/** The panel under its caller's own name, folded to one quiet line while empty. */
export const EmptyUnderItsOwnName: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [],
            page: { next_cursor: null, has_more: false },
          }),
      },
      { ...READS_RECORDS, relationship: ["read", "create"] },
    );
    return (
      <StoryProviders>
        <RelationshipsTab
          scope={{ company_id: "o-1" }}
          title={en["co.connections.relationships"]}
          emptyGlyph={Users}
        />
      </StoryProviders>
    );
  },
};
