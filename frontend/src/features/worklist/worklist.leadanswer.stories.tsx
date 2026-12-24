// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { row } from "./worklist.fixtures";
import { LeadAnswer } from "./worklist.leadanswer";

const LEAD = "11111111-2222-4333-8444-555555555555";

const meta: Meta<typeof LeadAnswer> = {
  title: "Records/Worklist/Lead answer",
  component: LeadAnswer,
  parameters: { layout: "padded" },
  args: {
    item: row({
      source: "lead_response",
      subject: { type: "lead", id: LEAD },
    }),
    title: "Weber GmbH",
    href: `/#/leads/${LEAD}`,
  },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ lead: ["read", "update"] }) });
      return (
        <StoryProviders>
          <div className="worklist-row-acts">
            <Story />
          </div>
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof LeadAnswer>;

/** A new lead: open it first, hand it on second. */
export const NewLead: Story = {};
export const NewLeadDark: Story = { globals: { theme: "dark" } };
