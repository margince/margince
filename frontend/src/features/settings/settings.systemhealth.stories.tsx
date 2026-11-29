// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import {
  type HealthSessionAccess,
  healthResolutionRoutes,
  healthSessionRoutes,
} from "../../testing/systemhealth.session-fixtures";
import { HealthSessionPage } from "../../testing/systemhealth-session";
import { SystemHealthPage } from "./settings.systemhealth";
import {
  attentionReport,
  healthReport,
  informationReport,
  overdueFinding,
} from "./systemhealth.fixtures";

function story(report: components["schemas"]["SystemHealth"]) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({
        job_health: ["read"],
        embedding_reindex: ["read"],
        data_task: ["read"],
        ai_diagnostics: ["read"],
      }),
      "GET /admin/system-health": () => jsonResponse(report),
    });
    return (
      <StoryProviders>
        <SystemHealthPage />
      </StoryProviders>
    );
  };
}
const meta = {
  id: "settings-system-health",
  title: "Settings/System/System health/Overview",
  component: SystemHealthPage,
  parameters: { layout: "fullscreen" },
} satisfies Meta<typeof SystemHealthPage>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Incomplete: Story = { render: story(healthReport) };
export const Attention: Story = { render: story(attentionReport) };
export const AttentionDark: Story = {
  render: story(attentionReport),
  globals: { theme: "dark" },
};
export const Narrow: Story = {
  render: story(attentionReport),
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
export const UnplacedChanges: Story = {
  render: story(informationReport),
};
export const SourceFailed: Story = {
  render: story({
    ...healthReport,
    assessment: "attention",
    action_count: 1,
    findings: [
      {
        ...overdueFinding,
        id: "jobs:read_failed",
        code: "read_failed",
        condition: "unknown",
        count: undefined,
        unit: undefined,
        job_kinds: undefined,
      },
    ],
    sources: healthReport.sources.map((source) =>
      source.id === "jobs"
        ? {
            ...source,
            availability: "failed",
            condition: "unknown",
            code: "read_failed",
          }
        : source,
    ),
  }),
};

function session(access: HealthSessionAccess) {
  return () => {
    installFetchStub(healthSessionRoutes(access));
    return (
      <StoryProviders>
        <HealthSessionPage />
      </StoryProviders>
    );
  };
}
export const AdminSession: Story = { render: session("configure") };
export const CSOSession: Story = { render: session("diagnose") };
export const LimitedRoleSession: Story = { render: session("denied") };

export const PartialCapture: Story = {
  render: story({
    ...healthReport,
    sources: healthReport.sources.map((source) =>
      source.id === "capture"
        ? {
            ...source,
            availability: "unknown",
            condition: "clear",
            code: "capture_checked",
          }
        : source,
    ),
  }),
};

export const MailDecisions: Story = {
  render: story({
    ...attentionReport,
    action_count: 2,
    sources: healthReport.sources.map((source) =>
      source.id === "capture"
        ? {
            ...source,
            condition: "waiting_human",
            code: "capture_uncertain",
          }
        : source,
    ),
    findings: ["capture_uncertain", "capture_thread_uncertain"].map(
      (code, index) => ({
        ...overdueFinding,
        id: `capture:${code}`,
        source: "capture",
        code,
        condition: "waiting_human",
        responsible: "mailbox_owner",
        count: index + 1,
        unit: index === 0 ? "records" : "threads",
        job_kinds: undefined,
      }),
    ),
  }),
};
export const MailDecisionsDark: Story = {
  ...MailDecisions,
  globals: { theme: "dark" },
};

export const ResolutionOverview: Story = {
  render: () => {
    installFetchStub(healthResolutionRoutes());
    return (
      <StoryProviders>
        <HealthSessionPage />
      </StoryProviders>
    );
  },
};
export const ResolutionOverviewDark: Story = {
  ...ResolutionOverview,
  globals: { theme: "dark" },
};
export const ResolutionOverviewPhone: Story = {
  ...ResolutionOverview,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const SenderDecisionJourney: Story = {
  ...ResolutionOverview,
  play: async ({ canvasElement }) => {
    // state: the decided sender vanishes only after the owner's real clicks.
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", {
        name: englishCopy["health.code.capture_owner_review"],
      }),
    );
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await body.findByRole("button", {
        name: englishCopy["health.openMyReviews"],
      }),
    );
    await canvas.findByText("Add Alex Buyer to Contacts");
    await userEvent.click(
      await canvas.findByRole("button", { name: "Decide" }),
    );
    await userEvent.click(await body.findByRole("button", { name: "Approve" }));
    await waitFor(() =>
      expect(canvas.queryByText("Add Alex Buyer to Contacts")).toBeNull(),
    );
  },
};
