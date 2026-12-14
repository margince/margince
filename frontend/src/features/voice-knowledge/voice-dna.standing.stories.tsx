// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import { PROFILE } from "../../testing/voice-dna.testkit";
import type { VoiceProfile } from "./voice-dna";
import { DerivedVoice, VoiceStanding } from "./voice-dna.standing";

// The profile's standing at the end of the jump bar, and the derived voice a
// build wrote. A ready profile names only its version; a profile no build has
// written names only its state.

const BUILT: VoiceProfile = {
  ...PROFILE,
  status: "ready",
  maturity: "building",
  quality_band: "good",
  voice_profile_md:
    "Short sentences. Concrete nouns. Names the next step in the first line.",
  profile_version: 3,
};

const meta = {
  title: "Settings/You/Writing voice/Standing",
  component: VoiceStanding,
  args: { profile: BUILT },
  render: (args) => (
    <StoryProviders>
      <VoiceStanding {...args} />
    </StoryProviders>
  ),
} satisfies Meta<typeof VoiceStanding>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Ready: Story = {};

export const Collecting: Story = { args: { profile: PROFILE } };

// The derived voice draws only when a build wrote one, so it always has text.
export const Derived: Story = {
  render: (args) => (
    <StoryProviders>
      <DerivedVoice {...args} />
    </StoryProviders>
  ),
};
