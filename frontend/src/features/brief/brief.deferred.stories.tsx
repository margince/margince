// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { briefReady } from "../../components/meetingbrief/fixtures";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { MeetingBriefDrawer } from "./brief.deferred";

export default {
  title: "Records/Record 360/Meeting brief/Opened from a page",
  component: MeetingBriefDrawer,
} satisfies Meta<typeof MeetingBriefDrawer>;

type Story = StoryObj;

// The lazy drawer loads its code on first open, then draws the same brief the
// drawer's own stories cover.
export const LoadsOnOpen: Story = {
  render() {
    installFetchStub({
      "GET /activities/a-1/meeting-brief": () => jsonResponse(briefReady),
    });
    return (
      <StoryProviders>
        <MeetingBriefDrawer activityId="a-1" open onClose={() => {}} />
      </StoryProviders>
    );
  },
};
