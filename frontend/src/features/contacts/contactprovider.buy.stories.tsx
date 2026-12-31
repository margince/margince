// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { BuyPriced } from "./contactprovider.buy";
import { providerCompletedProfile } from "./contactprovider.fixtures";
import { useEnrichRun } from "./contactprovider.run";

const meta: Meta = {
  title: "Records/Contact 360/Buy a priced detail",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

function Offers() {
  return (
    <BuyPriced
      contactId="p-1"
      profile={{
        ...providerCompletedProfile,
        provider: "surfe",
        emails: [],
        mobile_phones: [],
      }}
      enrich={useEnrichRun()}
      running={false}
    />
  );
}

function offers(emails: { email: string; email_type: string }[]) {
  stubWithSession(
    {
      "GET /provider-connections": () =>
        jsonResponse({
          data: [
            {
              provider: "surfe",
              status: "connected",
              credential_present: true,
              catalog: [
                {
                  category: "professional_email",
                  free: false,
                  cost: { email: 1 },
                },
                {
                  category: "mobile",
                  free: false,
                  cost: { mobile: 1, email: 1 },
                  requires: "professional_email",
                },
              ],
              configuration: {
                categories: { professional_email: true, mobile: true },
              },
              credits: { pools: {} },
              version: 1,
              created_at: "2026-08-20T09:00:00Z",
              updated_at: "2026-08-20T09:00:00Z",
            },
          ],
        }),
      "GET /contacts/p-1/360": () =>
        jsonResponse({ contact: { id: "p-1", emails, phones: [] } }),
    },
    { contact: ["read", "update"] },
  );
  return (
    <StoryProviders>
      <Offers />
    </StoryProviders>
  );
}

/** Nothing held yet: each detail has its own button with its own price. */
export const NothingHeld: Story = { render: () => offers([]) };

/** The record already holds the work email that a mobile lookup buys again. */
export const BuysTheEmailAgain: Story = {
  render: () => offers([{ email: "ada@example.test", email_type: "work" }]),
};
