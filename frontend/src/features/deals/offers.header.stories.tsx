// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent } from "storybook/test";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { Offer } from "./offers";
import { EditOfferHeaderModal } from "./offers.header";

const meta: Meta = {
  title: "Records/Offers/Header form",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const draftOffer: Offer = {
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
  net_minor: 0,
  tax_minor: 0,
  gross_minor: 0,
  template_id: null,
  line_items: [],
  source: "manual",
  ai_generated: false,
  captured_by: "human:u1",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

export const Open: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      "GET /offer-templates": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <EditOfferHeaderModal open onClose={() => {}} offer={draftOffer} />
      </StoryProviders>
    );
  },
};

/** An installation with two legal entities picks which one issues the offer. */
export const TwoLegalEntities: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      "GET /offer-templates": () => jsonResponse(emptyPage),
      "GET /legal-entities": () =>
        jsonResponse({
          data: [
            { id: "le-default", is_default: true, display_name: "Acme" },
            { id: "le-vienna", is_default: false, display_name: "Acme Wien" },
          ].map((entity) => ({
            ...entity,
            address: {},
            member_count: 0,
            version: 1,
            created_at: "2026-06-01T08:00:00Z",
            updated_at: "2026-06-01T08:00:00Z",
          })),
        }),
    });
    return (
      <StoryProviders>
        <EditOfferHeaderModal
          open
          onClose={() => {}}
          offer={{ ...draftOffer, legal_entity_id: "le-vienna" }}
        />
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the entities arrive from the stubbed read
    await screen.findByRole("combobox", { name: "Issued by" });
  },
};

/** The calendar behind "Valid until", open on the day the offer runs to. */
export const PickingValidUntil: Story = {
  ...Open,
  play: async () => {
    // state: the calendar opens on a press
    await userEvent.click(
      await screen.findByRole("button", { name: /^Choose date/ }),
    );
    await screen.findByRole("dialog", { name: /^Choose date/ });
  },
};

/** A valid-until day the server cannot store, refused on its field. */
export const ValidUntilOutOfRange: Story = {
  ...Open,
  play: async () => {
    // state: the day is typed and the field left by presses
    const day = await screen.findByRole("textbox", { name: "Valid until" });
    await userEvent.clear(day);
    await userEvent.type(day, "31/12/9999");
    await userEvent.tab();
    await screen.findByText(
      "Valid until must be from 02/01/0001 to 30/12/9999.",
    );
  },
};
