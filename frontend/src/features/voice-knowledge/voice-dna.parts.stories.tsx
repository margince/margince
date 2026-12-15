// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { StoryProviders } from "../../testing/story-utils";
import { VoiceRules } from "./voice-dna.parts";

// The Writing voice page's rules: the owner's preferences, typed by hand.

const PROFILE: components["schemas"]["VoiceProfile"] = {
  id: "vp-1",
  owner_id: "u1",
  status: "ready",
  maturity: "building",
  quality_band: "good",
  voice_profile_md: "Short sentences. Concrete nouns. No hedging.",
  profile_version: 3,
  personality_md:
    "Warm but brief. Name the next step in the first line.\nNo exclamation marks.",
  auto_learning_enabled: false,
  active_source_hash: "h1",
  candidate_version: null,
  last_built_at: "2026-07-01T00:00:00Z",
  source: "manual",
  captured_by: "human:u1",
  version: 1,
  created_at: "2026-06-01T00:00:00Z",
  updated_at: "2026-07-01T00:00:00Z",
  archived_at: null,
};

const meta = {
  title: "Settings/You/Writing voice/Voice rules",
  component: VoiceRules,
  args: { profile: PROFILE, learned: true, canEdit: true, onSaved: () => {} },
  render: (args) => (
    <StoryProviders>
      <VoiceRules {...args} />
    </StoryProviders>
  ),
} satisfies Meta<typeof VoiceRules>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Owner: Story = {};

export const ReadOnly: Story = { args: { canEdit: false } };
