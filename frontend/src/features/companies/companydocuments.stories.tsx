// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import type { GrantSpec } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyDocumentsCard } from "./companydocuments";

// The account's document library. The rule the card is built around is
// invisible on a well-behaved fixture: `doc_state` is asserted, never inferred
// from upload order — so the fixture below deliberately lists its DRAFT after
// the final one, which is the case an upload-date guess would get wrong.

const meta: Meta = {
  title: "Records/Company 360/Documents",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Attachment = components["schemas"]["Attachment"];

const page = { has_more: false, next_cursor: null };

const documents: [Attachment, Attachment, Attachment] = [
  {
    id: "d-1",
    filename: "Rahmenvertrag.pdf",
    title: "Framework agreement — signed",
    category: "contract",
    doc_state: "final",
    pinned: true,
    created_at: "2026-08-01T09:00:00Z",
    entity_type: "company",
    entity_id: "o-1",
    source: "upload",
    captured_by: "human:u-1",
  },
  {
    id: "d-2",
    filename: "scan_0001.pdf",
    category: "other",
    doc_state: "draft",
    pinned: false,
    created_at: "2026-08-02T09:00:00Z",
    entity_type: "company",
    entity_id: "o-1",
    source: "upload",
    captured_by: "human:u-1",
  },
  {
    id: "d-3",
    filename: "Kuendigung.pdf",
    title: "Notice of termination",
    category: "legal",
    doc_state: "current",
    pinned: false,
    created_at: "2026-08-03T09:00:00Z",
    entity_type: "company",
    entity_id: "o-1",
    source: "upload",
    captured_by: "human:u-1",
  },
];

const deal = {
  id: "deal-1",
  name: "Pallet Handling Programme — Graz",
  company_id: "o-1",
  status: "open",
};

const dealDocument: Attachment = {
  id: "d-4",
  filename: "order_form.txt",
  category: "other",
  doc_state: "current",
  pinned: false,
  created_at: "2026-08-17T09:00:00Z",
  entity_type: "deal",
  entity_id: "deal-1",
  source: "upload",
  captured_by: "human:u-1",
};

function Documents({
  data,
  allow = { deal: ["update"], company: ["update"] },
  seat = "full",
  archived = false,
}: Readonly<{
  data: Attachment[];
  allow?: GrantSpec;
  seat?: "full" | "read";
  archived?: boolean;
}>) {
  installFetchStub({
    "GET /companies/o-1/documents": () => jsonResponse({ data, page }),
    // Spelled out rather than defaulted: the Accept control on a deal-scoped
    // reading and the Add a document button are both grant-gated, so a story
    // that left /me unrouted would draw the refused branch it is not named for.
    "GET /me": meRoute(allow, { seat }),
    "GET /deals": () => jsonResponse({ data: [deal], page }),
    // 204 means "nobody has read this file yet". A freshly added document is
    // in that state, and the offer to read is drawn from it. It is not a
    // failure, and the panel cannot invent it.
    "GET /attachments/d-4/extraction": () =>
      new Response(null, { status: 204 }),
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 640 }}>
        <CompanyDocumentsCard
          companyId="o-1"
          writable={!archived}
          {...(archived && {
            refusedReasonId: "page-reason",
            refusedReason: en["record.archivedReadOnly"],
          })}
        />
        {archived && (
          <span id="page-reason" className="sr-only">
            {en["record.archivedReadOnly"]}
          </span>
        )}
      </div>
    </StoryProviders>
  );
}

export const Populated: Story = {
  render: () => <Documents data={documents} />,
};

// A file hanging off a DEAL, which is the only kind the extraction panel offers
// to read — and, before the Add a document dialog, the only kind no control in
// the product could create.
export const OnADeal: Story = {
  render: () => <Documents data={[dealDocument]} />,
};

// A read seat holding the very same grants: it may open every document listed
// and write none of them. The seat is the only axis that differs from
// `Populated`, which is the point — the server clamps it on the HTTP method,
// before RBAC ever runs.
export const ReadOnlySeat: Story = {
  render: () => <Documents data={documents} seat="read" />,
};

// An archived account keeps Add on show, refused, with the reason in the panel.
export const Archived: Story = {
  render: () => <Documents data={documents} archived />,
};

// An unfiltered zero is the account's own emptiness — the only case the card
// says "no documents" rather than "no matches in this category".
export const Empty: Story = { render: () => <Documents data={[]} /> };

// The two things the library holds BACK, and why each is reachable anyway.
//
// The signed paper carries a `contract_id`, so it is read on its agreement's row
// in the contracts card above and does not appear here — one file, one place.
// The replaced version sits behind the Superseded toggle, because three uploads
// of one document are one document to a rep.
export const WithheldRows: Story = {
  render: () => (
    <Documents
      data={[
        ...documents,
        {
          ...documents[0],
          id: "d-4",
          filename: "GR-2026-0092.pdf",
          contract_id: "c-1",
        },
        {
          ...documents[1],
          id: "d-5",
          filename: "scan_0001_v0.pdf",
          doc_state: "superseded",
        },
      ]}
    />
  ),
};

// Every file on the account is filed against an agreement, so the library has
// nothing of its own to show. It says exactly that: "no documents on this
// account" would be a lie about an account that has one.
export const AllFiledToAgreements: Story = {
  render: () => <Documents data={[{ ...documents[0], contract_id: "c-1" }]} />,
};
