// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { company360 } from "../../testing/company.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { CompanyOverviewCards } from "./companyoverviewcards";
import "../../components/record360/recordpage.css";

// The cards under a company's Focus card. An account with no contacts on file
// is one line; a reader the sections are withheld from is told so.

const meta: Meta<typeof CompanyOverviewCards> = {
  title: "Records/Company 360/Overview cards",
  component: CompanyOverviewCards,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxWidth: 820 }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof CompanyOverviewCards>;

export const NoContacts: Story = {
  args: {
    view: company360,
    onOpenTab: () => undefined,
    onOpenTask: () => undefined,
  },
};

export const Withheld: Story = {
  args: {
    view: { ...company360, sections_omitted: ["next_steps", "contacts"] },
    onOpenTab: () => undefined,
    onOpenTask: () => undefined,
  },
};
