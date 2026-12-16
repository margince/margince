// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import {
  latestBuild,
  PROFILE,
  SOURCE,
  SUMMARY,
  VOICE_EDITOR,
} from "../../testing/voice-dna.testkit";
import type { VoiceProfile } from "./voice-dna";
import { VoiceHero } from "./voice-hero";

// The head of the writing voice page before the first build. It shows the
// steps to a voice and the voiceprint of the writing so far.

const PROVISIONAL_SUMMARY: typeof SUMMARY = {
  ...SUMMARY,
  total_words: 2400,
  maturity: "provisional",
  register_words: { general: 2400 },
};

function hero(profile: VoiceProfile, summary = SUMMARY) {
  return () => {
    installFetchStub({
      "GET /me": meRoute(VOICE_EDITOR),
      "GET /voice-profiles/vp-1/sources": () =>
        jsonResponse({ data: [SOURCE], summary }),
    });
    return (
      <StoryProviders>
        <VoiceHero
          profile={profile}
          insights={null}
          profileVersion={0}
          summary={summary}
          hasDrafts={false}
          canEdit
          intakeBusy={false}
          onBuilt={() => {}}
        />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof VoiceHero> = {
  title: "Settings/You/Writing style/Hero",
  component: VoiceHero,
};
export default meta;
type Story = StoryObj<typeof VoiceHero>;

// Below the floor: the distance to the first build, and the verb to add writing.
export const Collecting: Story = { render: hero(PROFILE) };

// Past the floor: the first build is the verb.
export const ReadyToBuild: Story = {
  render: hero({ ...PROFILE, maturity: "provisional" }, PROVISIONAL_SUMMARY),
};

// A first build that was running when the page opened says so under the verb.
export const FirstBuildRunning: Story = {
  render: hero(
    {
      ...PROFILE,
      maturity: "provisional",
      latest_build: latestBuild("running"),
    },
    PROVISIONAL_SUMMARY,
  ),
};
