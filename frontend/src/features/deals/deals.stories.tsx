// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { DealScreen, FxLine } from "./deals";

// FxLine is prop-driven (no fetch/react-query inside) — the deal 360 supplies
// the amount/rate and the installation's base currency. Rendered here converted
// into a euro base, converted into a base that is NOT the euro (the case a
// hard-coded currency got wrong on every non-euro installation), and with the
// base still unnamed, where a converted figure cannot be stated at all. The
// DealScreen stories exercise the offers panel over the shared fetch stub.
const meta: Meta = {
  title: "Records/Deal 360/Page",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

export const FxConverted: Story = {
  render: () => (
    <LocaleProvider initial="en">
      <FxLine
        amountMinor={100000}
        baseCurrency="EUR"
        fxRateToBase="0.92"
        fxRateDate="2026-07-01"
        locale="en"
      />
    </LocaleProvider>
  ),
};

export const FxNoDate: Story = {
  render: () => (
    <LocaleProvider initial="en">
      <FxLine
        amountMinor={250000}
        baseCurrency="CHF"
        fxRateToBase="1.17"
        fxRateDate={null}
        locale="en"
      />
    </LocaleProvider>
  ),
};

export const FxBaseUnknown: Story = {
  render: () => (
    <LocaleProvider initial="en">
      <FxLine
        amountMinor={250000}
        baseCurrency={null}
        fxRateToBase="1.17"
        fxRateDate="2026-07-01"
        locale="en"
      />
    </LocaleProvider>
  ),
};

const deal = {
  id: "d1",
  name: "Fleet retrofit",
  amount_minor: 4_800_000,
  currency: "EUR",
  pipeline_id: "pl",
  stage_id: "s1",
  status: "open",
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

const offer = {
  id: "o1",
  deal_id: "d1",
  offer_number: "OFF-0001",
  revision: 1,
  status: "draft",
  currency: "EUR",
  net_minor: 100_000,
  tax_minor: 19_000,
  gross_minor: 119_000,
  ai_generated: false,
  line_items: [],
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

// A deal whose company, partner and amount the reader may not read. The wire
// sends each as null and names it in `masked_fields`, so every one of them has
// to read as withheld rather than as a deal nobody has linked or priced.
const withheldDeal = {
  ...deal,
  amount_minor: null,
  currency: null,
  company_id: null,
  partner_company_id: null,
  masked_fields: ["amount_minor", "company_id", "partner_company_id"],
};

// The caller the page asks about by default. It holds no grant at all, which is
// the reading the frames below document; a frame about an AVAILABLE verb has to
// name the grant that verb reads, or the page draws a refusal.
//
// A fixture like the records above it, so it is named with them rather than
// written inline as a parameter default.
const ungrantedCaller = {
  user: { id: "u-9", display_name: "Me" },
  roles: ["rep"],
  teams: [],
};

function installDealStub(
  offers: unknown[],
  record: unknown = deal,
  me: unknown = ungrantedCaller,
) {
  installFetchStub({
    "GET /deals/d1": () => jsonResponse(record),
    "GET /deals/d1/offers": () =>
      jsonResponse({
        data: offers,
        page: { next_cursor: null, has_more: false },
      }),
    "GET /deals/d1/stakeholders": () => jsonResponse(emptyPage),
    "GET /pipelines": () => jsonResponse(emptyPage),
    "GET /approvals": () =>
      jsonResponse({ data: [], page: { next_cursor: null } }),
    "GET /activities": () => jsonResponse(emptyPage),
    "GET /records/deal/d1/context": () =>
      jsonResponse({ anchor: { type: "deal", id: "d1" }, sections: [] }),
    "GET /me": () => jsonResponse(me),
  });
}

export const WithOffers: Story = {
  render: () => {
    installDealStub([offer]);
    return (
      <StoryProviders>
        <DealScreen id="d1" />
      </StoryProviders>
    );
  },
};

export const NoOffers: Story = {
  render: () => {
    installDealStub([]);
    return (
      <StoryProviders>
        <DealScreen id="d1" />
      </StoryProviders>
    );
  },
};

export const WithheldReferences: Story = {
  render: () => {
    installDealStub([], withheldDeal);
    return (
      <StoryProviders>
        <DealScreen id="d1" />
      </StoryProviders>
    );
  },
};

// WON and writable, which is the only reading that offers all four rows: Reopen
// answers a closed deal and nothing else, and the other stories' deal carries no
// `writable`, which fails closed — a menu of four refusals would document the
// state this frame is not about.
const wonDeal = { ...deal, status: "won", stage_id: "s3", writable: true };

// The seat and the grant those verbs read alongside the row's own `writable`.
// lib/capability.ts asks all three, so a row flag on its own still refuses.
const writer = meFixture({ allow: { deal: ["read", "update", "delete"] } });

/**
 * The header's overflow, open.
 *
 * The head carries identity and ONE verb, the mail; edit, share, reopen and
 * archive are worded rows in this list, because each is a verb whose
 * consequence a reader has to read before pressing and a row is where a verb
 * can say what it does. No glyphs in it: a column of icons beside four labels
 * is decoration to scan past. Archive goes last, farthest from the press that
 * opened the menu.
 */
export const HeaderMenu: Story = {
  name: "Header overflow, open",
  play: async ({ canvasElement }) => {
    // state: the overflow menu opens on a press
    const canvas = within(canvasElement);
    // FOUND, not got: the screen renders its pending skeleton first, so a
    // synchronous read runs against a `role="status"` with no verbs in it.
    await userEvent.click(
      await canvas.findByRole("button", {
        name: englishCopy["list.headActions"],
      }),
    );
    // The panel is portalled to the body — a Panel clips its own overflow —
    // so the frame is settled when an ITEM is in the document, not the canvas.
    await within(canvasElement.ownerDocument.body).findByRole("button", {
      name: englishCopy["deal.archive"],
    });
  },
  render: () => {
    installDealStub([offer], wonDeal, writer);
    return (
      <StoryProviders>
        <DealScreen id="d1" />
      </StoryProviders>
    );
  },
};
