// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealStageCheckCard } from "./dealstagecheck";

// What the deal's stage asks for, and which of it the evidence shows.

type Check = components["schemas"]["DealStageCheck"];

const meta: Meta<typeof DealStageCheckCard> = {
  title: "Records/Deal 360/Stage requirements",
  component: DealStageCheckCard,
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

type Story = StoryObj<typeof DealStageCheckCard>;

function story(check: Check): Story {
  return {
    args: { dealId: "d1", stageId: check.stage_id },
    render: (args) => {
      installFetchStub({
        "GET /me": meRoute({ pipeline: ["read", "update"] }),
        "GET /deals/d1/stage-evidence": () =>
          jsonResponse({ data: [], page: {}, stage_check: check }),
      });
      return <DealStageCheckCard {...args} />;
    },
  };
}

const criterion = {
  criterion_id: "11111111-1111-4111-8111-111111111111",
  label: "Buyer confirmed the need",
  kind: "buyer_confirmed",
  required: true,
  met: true,
} as const;

export const OneMetOneMissing: Story = story({
  stage_id: "s1",
  stage_name: "Discovery",
  automatic_move: { enabled: true, ready: true },
  criteria: [
    criterion,
    {
      ...criterion,
      criterion_id: "22222222-2222-4222-8222-222222222222",
      label: "Discovery meeting held",
      kind: "event_held",
      met: false,
    },
  ],
});

export const NotConfigured: Story = story({
  stage_id: "s2",
  stage_name: "Proposal",
  automatic_move: {
    enabled: true,
    ready: false,
    blocked_reason: "no_criteria",
  },
  criteria: [],
});
