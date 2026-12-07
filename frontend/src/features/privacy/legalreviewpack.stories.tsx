// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { CompanyZoneProvider } from "../../lib/companyzone";
import { ViewerZoneProvider } from "../../lib/viewerzone";
import { review } from "../../testing/legalreviews.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { LegalReviewPack } from "./legalreviewpack";

// The end of 3 Dec in Berlin is already 4 Dec in Ho Chi Minh City.
const meta: Meta<typeof LegalReviewPack> = {
  title: "Records/Legal review pack",
  component: LegalReviewPack,
  parameters: { layout: "padded" },
  args: { review: review() },
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute({ legal_review: ["read"] }) });
      return (
        <StoryProviders>
          <ViewerZoneProvider zone="Asia/Ho_Chi_Minh">
            <CompanyZoneProvider zone="Europe/Berlin">
              <div style={{ maxWidth: "48rem" }}>
                <Story />
              </div>
            </CompanyZoneProvider>
          </ViewerZoneProvider>
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof LegalReviewPack>;

export const Pack: Story = {};

const base = review();

/** A date-only task prints the company's day; one picked on another clock names its zone. */
export const TaskDays: Story = {
  args: {
    review: {
      ...base,
      packet: {
        ...base.packet,
        tasks: [
          {
            activity_id: "019f7e65-0000-7000-8000-0000000000b2",
            subject: "Send the redlines",
            due_at: "2026-12-03T22:59:59Z",
            due_has_time: false,
          },
          {
            activity_id: "019f7e65-0000-7000-8000-0000000000b1",
            subject: "Sign off the data processing terms",
            due_at: "2026-12-06T07:59:59Z",
            due_has_time: false,
            due_intent: {
              wall_clock: "2026-12-05T23:59:59",
              timezone: "America/Los_Angeles",
            },
          },
        ],
      },
    },
  },
};

export const PackDark: Story = { ...Pack, globals: { theme: "dark" } };
