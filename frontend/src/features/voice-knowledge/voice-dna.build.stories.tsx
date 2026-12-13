// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { SettingList } from "../../design-system/settingrow";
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
import { BuildControls } from "./voice-dna.build";

// The build row of a profile that has a version. A page opened while a build is
// queued, running or after it failed says which, in the line under the verb.

const BUILT: VoiceProfile = {
  ...PROFILE,
  status: "ready",
  maturity: "building",
  quality_band: "good",
  profile_version: 3,
};

function row(profile: VoiceProfile, canEdit = true) {
  return () => {
    installFetchStub({
      "GET /me": meRoute(VOICE_EDITOR),
      "GET /voice-profiles/vp-1/sources": () =>
        jsonResponse({ data: [SOURCE], summary: SUMMARY }),
    });
    return (
      <StoryProviders>
        <SettingList>
          <BuildControls
            profile={profile}
            canEdit={canEdit}
            onBuilt={() => {}}
          />
        </SettingList>
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof BuildControls> = {
  title: "Settings/You/Writing voice/Build row",
  component: BuildControls,
};
export default meta;
type Story = StoryObj<typeof BuildControls>;

export const Idle: Story = { render: row(BUILT) };

export const Queued: Story = {
  render: row({ ...BUILT, latest_build: latestBuild("queued") }),
};

export const Running: Story = {
  render: row({ ...BUILT, latest_build: latestBuild("running") }),
};

export const Failed: Story = {
  render: row({ ...BUILT, latest_build: latestBuild("failed") }),
};

// A seat that may not build keeps the row's name and offers no verb.
export const ReadOnly: Story = { render: row(BUILT, false) };
