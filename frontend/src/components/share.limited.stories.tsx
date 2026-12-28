// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { LimitedByRoleNotice } from "./share.limited";

const meta: Meta<typeof LimitedByRoleNotice> = {
  title: "Patterns/Share record role notice",
  component: LimitedByRoleNotice,
  parameters: { layout: "padded" },
  render: (args) => (
    <StoryProviders>
      <LimitedByRoleNotice {...args} />
    </StoryProviders>
  ),
};
export default meta;

type Story = StoryObj<typeof LimitedByRoleNotice>;

export const OneRecord: Story = {
  args: { name: "Mor Adler", record: "BÄR Pharma — Packaging QA" },
};

export const CompanyContacts: Story = {
  args: { name: "Mor Adler", record: null },
};
