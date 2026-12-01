import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { OfferScreen } from "./offers";

const meta: Meta = {
  title: "Records/Offers/Page",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const consultingLine = {
  id: "li-1",
  position: 1,
  product_id: null,
  description: "Consulting hours",
  unit: "hour",
  quantity: 10,
  unit_price_minor: 10000,
  discount_pct: 0,
  tax_rate: 19,
  tax_category: "standard",
  line_net_minor: 100000,
  line_tax_minor: 19000,
  line_total_minor: 119000,
  evidence: null,
  price_grounded: true,
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

const draftOffer = {
  id: "o-1",
  deal_id: "d-1",
  offer_number: "ANG-2026-0007",
  revision: 1,
  status: "draft",
  currency: "EUR",
  buyer_company_id: null,
  valid_until: "2026-08-01",
  intro_text: null,
  terms_text: null,
  net_minor: 100000,
  tax_minor: 19000,
  gross_minor: 119000,
  template_id: null,
  line_items: [consultingLine],
  source: "manual",
  captured_by: "human:u1",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

// The deal the offer belongs to, named as the head panel's link reads it.
const dealReference = {
  data: [{ id: "d-1", name: "Warehouse rollout", archived: false }],
};

export const Draft: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        deal: ["read", "update"],
        offer: ["read", "update", "delete"],
      }),
      "GET /records/references": () => jsonResponse(dealReference),
      "GET /offers/o-1": () => jsonResponse(draftOffer),
      "GET /offer-templates": () => jsonResponse(emptyPage),
      "GET /products": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <OfferScreen id="o-1" />
      </StoryProviders>
    );
  },
};

/** A discarded draft: archived, with every control to change it gone. */
export const Archived: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        deal: ["read", "update"],
        offer: ["read", "update", "delete"],
      }),
      "GET /records/references": () => jsonResponse(dealReference),
      "GET /offers/o-1": () =>
        jsonResponse({ ...draftOffer, archived_at: "2026-06-02T08:00:00Z" }),
      "GET /offer-templates": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <OfferScreen id="o-1" />
      </StoryProviders>
    );
  },
};

/** The draft's header form, open over the offer. */
export const EditingTheHeader: Story = {
  ...Draft,
  play: async ({ canvasElement }) => {
    // state: the dialog opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Edit header" }),
    );
    await screen.findByRole("dialog");
  },
};

// An AI-proposed line whose price couldn't be grounded: unit_price_minor is
// the honest 0 sentinel, never rendered as a real €0.00 price (P11).
export const DraftUnpricedLine: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        deal: ["read", "update"],
        offer: ["read", "update", "delete"],
      }),
      "GET /records/references": () => jsonResponse(dealReference),
      "GET /offers/o-1": () =>
        jsonResponse({
          ...draftOffer,
          line_items: [
            consultingLine,
            {
              ...consultingLine,
              id: "li-2",
              position: 2,
              description: "Bespoke integration (AI-proposed)",
              unit_price_minor: 0,
              line_net_minor: 0,
              line_tax_minor: 0,
              line_total_minor: 0,
              price_grounded: false,
              version: 1,
            },
          ],
        }),
      "GET /offer-templates": () => jsonResponse(emptyPage),
      "GET /products": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <OfferScreen id="o-1" />
      </StoryProviders>
    );
  },
};

export const Sent: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        deal: ["read", "update"],
        offer: ["read", "update", "delete"],
      }),
      "GET /records/references": () => jsonResponse(dealReference),
      "GET /offers/o-1": () =>
        jsonResponse({
          ...draftOffer,
          status: "sent",
          revision: 2,
          intro_text: "Thank you for your interest.\nHere is our offer.",
          terms_text: "Payable within 30 days.",
        }),
      "GET /offer-templates": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <OfferScreen id="o-1" />
      </StoryProviders>
    );
  },
};

/** Rejecting a sent offer: the reason box and the danger confirm. */
export const Rejecting: Story = {
  ...Sent,
  play: async ({ canvasElement }) => {
    // state: the dialog opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", { name: "Reject" }),
    );
    await screen.findByRole("dialog");
  },
};

// Task 4.1 (OP-11): the AI provenance notice + diff summary a fresh AI draft
// carries on its own 201 regenerate response (the `Sent` story above already
// exercises the plain regenerate button, since it's shown for any `sent`
// offer regardless of provenance).
export const RegeneratedWithAiDisclosure: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        deal: ["read", "update"],
        offer: ["read", "update", "delete"],
      }),
      "GET /records/references": () => jsonResponse(dealReference),
      "GET /offers/o-2": () =>
        jsonResponse({
          ...draftOffer,
          id: "o-2",
          revision: 3,
          status: "draft",
          ai_generated: true,
          ai_disclosure: "Drafted with AI assistance. Review before sending.",
          diff_from_previous: {
            added: [
              {
                ...consultingLine,
                id: "li-added",
                description: "Post-launch support retainer",
              },
            ],
            removed: [],
            changed: [
              {
                before: { ...consultingLine, description: "Consulting hours" },
                after: {
                  ...consultingLine,
                  description: "Consulting hours (scope expanded)",
                },
              },
            ],
          },
        }),
      "GET /offer-templates": () => jsonResponse(emptyPage),
      "GET /products": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <OfferScreen id="o-2" />
      </StoryProviders>
    );
  },
};

// Task 4.2 (OP-12): the render-PDF card. The `installFetchStub` route map has
// no entry for a mutation the user hasn't clicked yet, so both stories load
// exactly like `Draft` until the button is pressed — the render itself is
// exercised in offers.test.tsx, which can assert on the request/response in
// a way a static story render cannot.
export const PdfRendered: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        deal: ["read", "update"],
        offer: ["read", "update", "delete"],
      }),
      "GET /records/references": () => jsonResponse(dealReference),
      "GET /offers/o-1": () =>
        jsonResponse({
          ...draftOffer,
          pdf_asset_ref: "https://assets.example/offers/o-1.pdf",
        }),
      "GET /offer-templates": () => jsonResponse(emptyPage),
      "GET /products": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <OfferScreen id="o-1" />
      </StoryProviders>
    );
  },
};

export const PdfRenderUnavailable: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        deal: ["read", "update"],
        offer: ["read", "update", "delete"],
      }),
      "GET /records/references": () => jsonResponse(dealReference),
      "GET /offers/o-1": () => jsonResponse(draftOffer),
      "GET /offer-templates": () => jsonResponse(emptyPage),
      "GET /products": () => jsonResponse(emptyPage),
      "POST /offers/o-1/render": () =>
        jsonResponse(
          { title: "Not Implemented", detail: "blobstore not wired" },
          501,
        ),
    });
    return (
      <StoryProviders>
        <OfferScreen id="o-1" />
      </StoryProviders>
    );
  },
};

export const LoadError: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({
        deal: ["read", "update"],
        offer: ["read", "update", "delete"],
      }),
      "GET /records/references": () => jsonResponse(dealReference),
      "GET /offers/o-1": () =>
        jsonResponse(
          { title: "server error", detail: "offer unavailable" },
          500,
        ),
    });
    return (
      <StoryProviders>
        <OfferScreen id="o-1" />
      </StoryProviders>
    );
  },
};
