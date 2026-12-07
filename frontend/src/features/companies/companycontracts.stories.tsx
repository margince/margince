// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { components } from "../../api/schema";
import type { GrantSpec } from "../../testing/mefixture";
import { openedMenuLines } from "../../testing/overflowmenu.play";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContractForm } from "../projects/contractform";
import { CompanyContractsCard } from "./companycontracts";

// The agreements on an account, and the form that records one.
//
// The form's signed-file field is a FileDropzone (design-system), the same
// control the Add a document dialog uses — the two used to be one screen-local
// copy whose stylesheet only the company page loaded.

const meta: Meta = {
  title: "Records/Company 360/Contracts",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Contract = components["schemas"]["Contract"];

const page = { has_more: false, next_cursor: null };

const framework: Contract = {
  id: "c-1",
  title: "Pallet pooling framework",
  contract_number: "SM-2026-014",
  status: "active",
  value_basis: "annualized_12m",
  under_contract: true,
  term_state: "in_force",
  auto_renew: false,
  source: "manual",
  captured_by: "human:u1",
  version: 1,
  created_at: "2026-10-20T00:00:00Z",
  updated_at: "2026-10-20T00:00:00Z",
  value_minor: 14850000,
  currency: "EUR",
  starts_on: "2026-11-01",
  ends_on: "2027-10-31",
  signed_on: "2026-10-20",
};

const contracts: Contract[] = [framework];

const FULL_GRANTS = {
  // All four: Add needs `create`, Edit needs `update`, Archive needs `delete`,
  // and the list itself needs `read`. A story holding fewer draws a card with
  // verbs missing and is named for none of it.
  contract: ["read", "create", "update", "delete"],
} as const;

// One filed document, named by its file — which is what the row shows, and the
// only field the chip needs beyond its id and its size.
function paper(id: string, filename: string) {
  return {
    id,
    filename,
    entity_type: "company",
    entity_id: "o-1",
    contract_id: "c-1",
    byte_size: 184_320,
    source: "upload",
    captured_by: "human:u-1",
    created_at: "2026-10-21T09:00:00Z",
  };
}

function routes(data: Contract[], grants: GrantSpec = FULL_GRANTS) {
  installFetchStub({
    "GET /companies/o-1/contracts": () => jsonResponse({ data, page }),
    "GET /me": meRoute({ ...grants }),
  });
}

/** The card with one agreement on it. */
export const Populated: Story = {
  render: () => {
    routes(contracts);
    return (
      <StoryProviders>
        <div style={{ maxWidth: 720 }}>
          <CompanyContractsCard companyId="o-1" />
        </div>
      </StoryProviders>
    );
  },
};

/** More filed paper than one page of the documents endpoint holds. The chips
 * the read reached are still offered, and what did not fit is counted under
 * them: a row that showed the first page alone would read as the whole file. */
export const PaperBeyondOnePage: Story = {
  render: () => {
    // The route map keys on the path and not the query, so the pages come out
    // in the order the row asks for them.
    let asked = 0;
    installFetchStub({
      "GET /companies/o-1/contracts": () =>
        jsonResponse({ data: contracts, page }),
      "GET /me": meRoute({ ...FULL_GRANTS }),
      "GET /companies/o-1/documents": () => {
        asked += 1;
        return asked === 1
          ? jsonResponse({
              data: [
                paper("a-1", "SM-2026-014.pdf"),
                paper("a-2", "SM-2026-014-nachtrag-1.pdf"),
              ],
              page: { has_more: true, next_cursor: "page-2" },
            })
          : jsonResponse({
              data: [paper("a-3", "x.pdf"), paper("a-4", "y.pdf")],
              page: { has_more: false, next_cursor: null },
            });
      },
    });
    return (
      <StoryProviders>
        <div style={{ maxWidth: 720 }}>
          <CompanyContractsCard companyId="o-1" />
        </div>
      </StoryProviders>
    );
  },
};

/** A renewal beside the agreement it replaced, and a cancellation recorded
 * before its term began: neither row says it renews. */
export const CancelledAndReplaced: Story = {
  render: () => {
    routes([
      {
        ...framework,
        id: "c-2",
        contract_number: "SM-2027-002",
        starts_on: "2027-11-01",
        ends_on: "2028-10-31",
        under_contract: false,
        term_state: "not_started",
        renewal_on: "2028-11-01",
        cancellation_notice_on: "2027-06-01",
        cancellation_effective_on: "2028-10-31",
      },
      {
        ...framework,
        status: "superseded",
        renewal_on: "2027-11-01",
        superseded_by_id: "c-2",
      },
    ]);
    return (
      <StoryProviders>
        <div style={{ maxWidth: 720 }}>
          <CompanyContractsCard companyId="o-1" />
        </div>
      </StoryProviders>
    );
  },
};

/** No agreement on record — which is a fact about the account, not a failed
 * read, and the two must not look the same. */
export const Empty: Story = {
  render: () => {
    routes([]);
    return (
      <StoryProviders>
        <div style={{ maxWidth: 720 }}>
          <CompanyContractsCard companyId="o-1" />
        </div>
      </StoryProviders>
    );
  },
};

/** The form itself, open, so the signed-file dropzone is visible without
 * driving the card to reach it. */
export const FormOpen: Story = {
  render: () => {
    routes(contracts);
    return (
      <StoryProviders>
        <ContractForm companyId="o-1" open onClose={() => {}} />
      </StoryProviders>
    );
  },
};

function contractCard(grants?: GrantSpec) {
  return () => {
    routes(contracts, grants);
    return (
      <StoryProviders>
        <div style={{ maxWidth: 720 }}>
          <CompanyContractsCard companyId="o-1" />
        </div>
      </StoryProviders>
    );
  };
}

const contractMenu = async (canvasElement: HTMLElement) =>
  openedMenuLines(
    await within(canvasElement).findByRole("button", {
      name: /^Actions for /,
    }),
  );

// What can be done to the agreement, then Archive alone below a separator.
export const RowMenu: Story = {
  render: contractCard(),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, Archive stands in a group of its own
    const lines = await contractMenu(canvasElement);
    await expect(lines.slice(-2)).toEqual(["|", "Archive"]);
    await expect(lines.filter((line) => line === "|")).toHaveLength(1);
  },
};

// A seat that may change agreements but not archive one: no separator is left.
export const RowMenuWithoutArchive: Story = {
  render: contractCard({ contract: ["read", "create", "update"] }),
  play: async ({ canvasElement }) => {
    // browser: css-visibility, an emptied group draws neither itself nor its separator
    const lines = await contractMenu(canvasElement);
    await expect(lines).not.toContain("|");
    await expect(lines).not.toContain("Archive");
  },
};
