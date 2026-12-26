// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HistoryEdgeDetail } from "./historyedge";
import "./history.css";

const meta: Meta<typeof HistoryEdgeDetail> = {
  title: "Records/Record 360/Record history/Linked record",
  component: HistoryEdgeDetail,
  parameters: { layout: "padded" },
  render: (args) => {
    installFetchStub({ "GET /me": meRoute({ company: ["read"] }) });
    return (
      <StoryProviders>
        <HistoryEdgeDetail {...args} />
      </StoryProviders>
    );
  },
};
export default meta;
type Story = StoryObj<typeof HistoryEdgeDetail>;

/** A contact joined to an employer: the change is a link, and the company opens. */
export const JoinedToACompany: Story = {
  args: {
    edge: {
      kind: "employment",
      other_entity_type: "company",
      other_entity_id: "00000000-0000-4000-8000-000000000009",
      other_label: "Brandt Automotive GmbH",
      role: "cto",
    },
  },
};
