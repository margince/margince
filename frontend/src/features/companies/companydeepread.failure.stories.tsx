// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import { StoryProviders } from "../../testing/story-utils";
import { SiteReadFailure } from "./companydeepread.failure";

type SiteReadReport = components["schemas"]["SiteReadReport"];

function failed(over: Partial<SiteReadReport>): SiteReadReport {
  return {
    read_id: "01a04298-1971-7076-8076-8064da20fe00",
    company_id: "01a04298-1971-7076-8076-8064da20fdff",
    seed_url: "https://brandt.example",
    status: "failed",
    status_code: null,
    status_detail: null,
    next_attempt_at: null,
    pages: [],
    skipped: [],
    proposal_ids: [],
    created_at: "2026-07-17T08:00:00Z",
    ...over,
  } as SiteReadReport;
}

const meta: Meta<typeof SiteReadFailure> = {
  title: "Records/Company 360/Website deep read/Failure reason",
  component: SiteReadFailure,
  render: (args) => (
    <StoryProviders>
      <SiteReadFailure {...args} />
    </StoryProviders>
  ),
};
export default meta;
type Story = StoryObj<typeof SiteReadFailure>;

/** No AI model to read with: the one cause a reader fixes from here, linked. */
export const NoModel: Story = {
  args: {
    report: failed({
      status_code: "ai_not_configured",
      status_detail:
        "No AI model is connected, so the pages were not read. Connect one under Settings, AI.",
    }),
  },
};

/** A cause that clears on its own names when the read resumes. */
export const WillRetry: Story = {
  args: {
    report: failed({
      status_code: "bot_blocked",
      status_detail: "The site answered 403. Another attempt is scheduled.",
      next_attempt_at: "2026-07-18T08:00:00Z",
    }),
  },
};
