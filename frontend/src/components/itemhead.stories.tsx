// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { useItemHead } from "./itemhead";
import { WorkDetailHead } from "./workdetail";

type WorklistItem = components["schemas"]["WorklistItem"];

function Head({ item }: Readonly<{ item: WorklistItem }>) {
  return <WorkDetailHead {...useItemHead(item).head} />;
}

const meta: Meta<typeof Head> = {
  title: "Records/Worklist/Details head",
  component: Head,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({ deal: ["read"] }),
        "GET /deals/d1": () =>
          jsonResponse({ id: "d1", amount_minor: 5_080_000, currency: "EUR" }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof Head>;

const DEAL: WorklistItem = {
  id: "deal-1",
  source: "deal_at_risk",
  category: "deals_at_risk",
  level: 3,
  consequence: "deal_drifts",
  occurred_precision: "instant",
  because: [],
  actions: [],
  subject: { type: "deal", id: "d1", label: "Pilot rollout" },
  deal_company: { id: "co1", name: "Kessler Maschinenbau" },
};

/** A deal: its company above, its name as the way there, its value at the end. */
export const ADeal: Story = { args: { item: DEAL } };

/** A contact with its employer. A deal's value is no figure of a contact. */
export const AContact: Story = {
  args: {
    item: {
      ...DEAL,
      source: "relationship_decay",
      category: "relationships",
      subject: undefined,
      deal_company: undefined,
      contact: {
        id: "c1",
        label: "Ana Kessler",
        employer: { company_id: "co1", company_name: "Kessler Maschinenbau" },
      },
    },
  },
};
