// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { ShareBack } from "./share.back";

const meta: Meta<typeof ShareBack> = {
  title: "Patterns/Share record back link",
  component: ShareBack,
  parameters: { layout: "padded" },
  render: (args) => (
    <StoryProviders>
      <ShareBack {...args} />
    </StoryProviders>
  ),
};
export default meta;

type Story = StoryObj<typeof ShareBack>;

export const ToADeal: Story = {
  args: {
    recordType: "deal",
    recordId: "d-1",
    name: "BÄR Pharma — Packaging QA",
  },
};
