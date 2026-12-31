// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import {
  SiteReadAnswer,
  SiteReadNotice,
  SiteReadVerb,
} from "./companydeepread";
import { siteRead } from "./companyfacts.fixtures";

type SiteReadReport = components["schemas"]["SiteReadReport"];

function SiteRead({
  report,
  website = "https://brandt.example",
}: Readonly<{ report: SiteReadReport | null; website?: string | null }>) {
  return (
    <>
      <p>
        <SiteReadAnswer report={report} website={website} />
      </p>
      {(report || website) && <SiteReadVerb companyId="o-1" />}
      {report && <SiteReadNotice report={report} />}
    </>
  );
}

const meta: Meta<typeof SiteRead> = {
  title: "Records/Company 360/Website read",
  component: SiteRead,
  render: (args) => {
    stubWithSession(
      {
        "GET /companies/o-1/site-reads/latest": () =>
          args.report
            ? jsonResponse(args.report)
            : new Response(null, { status: 204 }),
      },
      { company: ["read", "update"] },
    );
    return (
      <StoryProviders>
        <SiteRead {...args} />
      </StoryProviders>
    );
  },
};
export default meta;
type Story = StoryObj<typeof SiteRead>;

const reading = (over: Partial<SiteReadReport>): Story => ({
  args: { report: siteRead(over) },
});

export const NeverRead: Story = { args: { report: null } };
export const NoWebsite: Story = { args: { report: null, website: null } };
export const Reading = reading({
  status: "running",
  phase: "extracting",
  finished_at: null,
  pages: [
    { url: "https://brandt.example/", kind: "home" },
    { url: "https://brandt.example/team", kind: "team" },
  ],
});
export const WaitingForBudget = reading({
  status: "deferred",
  deferral_reason: "budget",
  next_attempt_at: "2026-08-01T06:00:00Z",
  finished_at: null,
});
export const WaitingForProvider = reading({
  status: "deferred",
  deferral_reason: "provider",
  next_attempt_at: "2026-08-01T06:00:00Z",
  finished_at: null,
});
/** A clean read says it all in its sentence, so nothing stands under it. */
export const Done = reading({});
export const DoneWithProposals = reading({ proposal_ids: ["ap-1", "ap-2"] });
/** A ceiling an operator set is no fault, so it carries no warning. */
export const ReadUpToThePageLimit = reading({
  status: "partial",
  stopped_reason: "page_cap",
});
export const StoppedEarly = reading({
  status: "partial",
  stopped_reason: "budget",
});
export const Failed = reading({ status: "failed", status_code: "internal" });
export const FailedWillRetry = reading({
  status: "failed",
  status_code: "bot_blocked",
  next_attempt_at: "2026-07-18T08:00:00Z",
});
export const FailedNoModel = reading({
  status: "failed",
  status_code: "ai_not_configured",
});
