// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, within } from "storybook/test";
import { translate } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../testing/story-utils";
import { RelationshipsTab } from "./relationshiprows";
import { AddRelationshipAction, type Relationship } from "./relationships";
import { dateRange } from "./relationships.edges";

// RelationshipsTab reads GET /relationships?contact_id=… (there is no
// GET /relationships/{id} in the contract — every row is hydrated straight
// off the list read). The fixture mirrors contacts.test.tsx's employmentRel.
//
// The panel is a WORK surface, so every story here holds all three verbs. Add
// follows the role; Edit and Remove follow the server's answer on each edge.
const MAY_WRITE_RELATIONSHIPS = {
  relationship: ["create", "update", "delete"],
  contact: ["update"],
  company: ["update"],
  deal: ["update"],
} as const;

const meta: Meta = {
  title: "Records/Company 360/Relationships",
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
  can_archive: true,
  can_update: true,
  started_at: "2024-01-01",
  ended_at: null,
  source: "manual",
  captured_by: "human:u1",
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const partnerOfRel = {
  ...employmentRel,
  id: "rel-2",
  kind: "partner_of",
  role: "referral partner",
  company_id: "o-2",
};

export const WithRelationships: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [employmentRel, partnerOfRel],
            page: { next_cursor: null, has_more: false },
          }),
      },
      MAY_WRITE_RELATIONSHIPS,
    );
    return (
      <StoryProviders>
        <RelationshipsTab scope={{ contact_id: "p-1" }} />
      </StoryProviders>
    );
  },
};

// A partner's own page. It referred o-2, which reads "Referred", and was itself
// referred by o-3, which reads "Referred by": one kind, read from each end.
export const ReferralsFromThePartner: Story = {
  render: () => {
    const referral = {
      ...employmentRel,
      kind: "referred_by",
      role: null,
      contact_id: null,
    };
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [
              {
                ...referral,
                id: "rel-r1",
                company_id: "o-2",
                counterparty_company_id: "o-1",
              },
              {
                ...referral,
                id: "rel-r2",
                company_id: "o-1",
                counterparty_company_id: "o-3",
              },
            ],
            page: { next_cursor: null, has_more: false },
          }),
      },
      MAY_WRITE_RELATIONSHIPS,
    );
    return (
      <StoryProviders>
        <RelationshipsTab scope={{ company_id: "o-1" }} />
      </StoryProviders>
    );
  },
};

/** The add form, open: the counterparty search above the edge's own fields. */
export const Adding: Story = {
  ...WithRelationships,
  play: async ({ canvasElement }) => {
    // state: the add form opens only on a press of the add button
    await userEvent.click(
      await within(canvasElement).findByTestId("add-relationship"),
    );
    await screen.findByRole("dialog");
  },
};

/**
 * The verb offered for one missing seat. Its description names the gap it
 * fills; its form shows that seat in the reader's words and sends its key.
 */
export const AddingForAMissingSeat: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /contacts": () =>
          jsonResponse({
            data: [{ id: "p-9", full_name: "Mai Tran" }],
            page: { next_cursor: null },
          }),
        "POST /relationships": () =>
          jsonResponse({ ...employmentRel, id: "rel-new" }, 201),
      },
      MAY_WRITE_RELATIONSHIPS,
    );
    return (
      <StoryProviders>
        <p id="missing-seat">Missing: an engaged champion</p>
        <AddRelationshipAction
          scope={{ deal_id: "d-1" }}
          seatRole="champion"
          describedBy="missing-seat"
        />
      </StoryProviders>
    );
  },
};

export const Empty: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [],
            page: { next_cursor: null, has_more: false },
          }),
      },
      MAY_WRITE_RELATIONSHIPS,
    );
    return (
      <StoryProviders>
        <RelationshipsTab scope={{ contact_id: "p-1" }} />
      </StoryProviders>
    );
  },
};

// A role holding no `relationship` grant at all: the head band keeps its
// measure with nothing beside the title, and the rows carry no verbs. A
// withheld verb is absent rather than disabled — there is no fact about this
// record to report, so there is nothing for a refusal to explain.
export const NoVerbsForThisRole: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [employmentRel, partnerOfRel],
            page: { next_cursor: null, has_more: false },
          }),
      },
      {},
    );
    return (
      <StoryProviders>
        <RelationshipsTab scope={{ contact_id: "p-1" }} />
      </StoryProviders>
    );
  },
};

const stakeholderRel = {
  ...employmentRel,
  id: "rel-3",
  kind: "deal_stakeholder",
  deal_id: "d-1",
  company_id: null,
  role: "champion",
  is_current_primary: false,
};

// The same panel under a deal scope: one kind, so the Kind column and the Kind
// picker both go — a column repeating one badge down every row, and a question
// with a single answer.
export const DealStakeholders: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [
              stakeholderRel,
              { ...stakeholderRel, id: "rel-4", role: "economic_buyer" },
            ],
            page: { next_cursor: null, has_more: false },
          }),
      },
      MAY_WRITE_RELATIONSHIPS,
    );
    return (
      <StoryProviders>
        <RelationshipsTab scope={{ deal_id: "d-1" }} />
      </StoryProviders>
    );
  },
};

export const DealStakeholdersEmpty: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /relationships": () =>
          jsonResponse({
            data: [],
            page: { next_cursor: null, has_more: false },
          }),
      },
      MAY_WRITE_RELATIONSHIPS,
    );
    return (
      <StoryProviders>
        <RelationshipsTab scope={{ deal_id: "d-1" }} />
      </StoryProviders>
    );
  },
};

export const ClosedDealSearch: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /contacts/p-1/360": () =>
          jsonResponse({
            contact: { id: "p-1" },
            employments: { data: [], page: { has_more: false } },
          }),
      },
      { relationship: ["create"], deal: ["read"], contact: ["read"] },
    );
    const routed = globalThis.fetch;
    globalThis.fetch = async (input, init) => {
      const url = new URL(
        input instanceof Request ? input.url : String(input),
        "https://storybook.local",
      );
      if (url.pathname.endsWith("/deals")) {
        return jsonResponse({
          data:
            url.searchParams.get("q") &&
            url.searchParams.get("status") === "won"
              ? [
                  {
                    id: "closed",
                    name: "Renewal paperwork",
                    status: "won",
                    writable: true,
                  },
                ]
              : [],
          page: { has_more: false },
        });
      }
      return routed(input, init);
    };
    return (
      <StoryProviders>
        <AddRelationshipAction
          scope={{ contact_id: "p-1" }}
          only={{ kind: "deal_stakeholder", label: "rel.seatOnDeal" }}
        />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the closed deal is offered only after its name is typed into the search
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["rel.seatOnDeal"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    await userEvent.type(
      within(dialog).getByRole("combobox", { name: /^Deal/ }),
      "Renewal",
    );
    await expect(
      await within(dialog).findByRole("option", {
        name: "Renewal paperwork Won",
      }),
    ).toBeVisible();
  },
};

export const CurrentAndFormerEmployment: Story = {
  render: () => {
    const current: Relationship = { ...employmentRel, kind: "employment" };
    const former: Relationship = {
      ...current,
      id: "rel-former",
      employment_status: "former",
    };
    return (
      <StoryProviders>
        <dl>
          <dt>Current role</dt>
          <dd>
            {dateRange(
              current,
              (key) => translate("en", key),
              "en",
              "UTC",
              "UTC",
            )}
          </dd>
          <dt>Former role</dt>
          <dd>
            {dateRange(
              former,
              (key) => translate("en", key),
              "en",
              "UTC",
              "UTC",
            )}
          </dd>
        </dl>
      </StoryProviders>
    );
  },
};
