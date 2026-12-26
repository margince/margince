// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../testing/story-utils";
import { VoiceKinds } from "./voicekinds";

const meta: Meta<typeof VoiceKinds> = {
  title: "Patterns/Writing to bring",
  component: VoiceKinds,
  parameters: { layout: "padded" },
  render: () => (
    <StoryProviders>
      <VoiceKinds />
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof VoiceKinds>;

export const ThreeKinds: Story = {};

export const ThreeKindsOnAPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
