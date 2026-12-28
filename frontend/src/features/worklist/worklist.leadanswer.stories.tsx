// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { WorkGroup } from "../../design-system/workrow";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import { WorklistRow } from "./worklist.row";

const LEAD = "11111111-2222-4333-8444-555555555555";

const meta: Meta<typeof WorklistRow> = {
  title: "Records/Worklist/Lead answer",
  component: WorklistRow,
  parameters: { layout: "padded" },
  args: {
    item: row({
      source: "lead_response",
      subject: { type: "lead", id: LEAD, label: "Weber GmbH" },
    }),
    owner: "",
  },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ lead: ["read", "update"] }) });
      return (
        <StoryProviders>
          <WorkGroup heading="Now">
            <Story />
          </WorkGroup>
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof WorklistRow>;

/** A new lead: open it; its menu hands it on or calls it spam. */
export const NewLead: Story = {};
export const NewLeadDark: Story = { globals: { theme: "dark" } };
