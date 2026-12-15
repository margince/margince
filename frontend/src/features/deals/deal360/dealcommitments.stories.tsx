// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealCommitmentsCard } from "./dealcommitments";

// What the customer committed to on a deal. A deal with none folds the card to
// one line under its title.

const meta: Meta<typeof DealCommitmentsCard> = {
  title: "Records/Deal 360/Customer commitments",
  component: DealCommitmentsCard,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxWidth: 420 }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof DealCommitmentsCard>;

export const NoneOpen: Story = {
  args: { dealId: "d1" },
  render: (args) => {
    installFetchStub({
      "GET /deals/d1/commitments": () =>
        jsonResponse({ data: [], complete: true, has_more: false }),
    });
    return <DealCommitmentsCard {...args} />;
  },
};
