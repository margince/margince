// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn } from "storybook/test";
import {
  INQUIRY_FIRST_SOURCE,
  INQUIRY_GRANTS,
} from "../../components/websiteinquiry.fixtures";
import { OpenSourceProvider } from "../../lib/opensource";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WebsiteInquiryFacts } from "./websiteinquiryfacts";

const meta: Meta<typeof WebsiteInquiryFacts> = {
  title: "Records/Worklist/Website inquiry facts",
  component: WebsiteInquiryFacts,
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute(INQUIRY_GRANTS) });
      return (
        <StoryProviders>
          <ViewerZoneProvider zone="Europe/Berlin">
            <OpenSourceProvider openSource={fn()}>
              <Story />
            </OpenSourceProvider>
          </ViewerZoneProvider>
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof WebsiteInquiryFacts>;

export const AcceptedSubmission: Story = {
  args: {
    facts: {
      received_at: INQUIRY_FIRST_SOURCE.created_at,
      source_activity_id: INQUIRY_FIRST_SOURCE.id,
      source_label: "Website contact",
      request_type: "Quote",
      assignment_reason: "coordinator_review",
    },
  },
};
export const SourceUnavailable: Story = {
  args: { facts: {} },
};
