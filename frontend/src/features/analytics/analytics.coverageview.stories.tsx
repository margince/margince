// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import type { GrantSpec } from "../../testing/mefixture";
import { REPORTING_FIXTURE_ZONE } from "../../testing/reporting.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DataCoverageView } from "./analytics.coverageview";

// Which connectors the nightly check could read. A read source shows its
// instant, and every unread state has its own words. Two more cases: no run
// has looked yet, and the seat lacks the ops grant.

type DataCoverage = components["schemas"]["DataCoverage"];

const meta: Meta = {
  title: "Records/Reports/Data coverage",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const READ_RUN: DataCoverage = {
  run_id: "00000000-0000-4000-8000-0000000000c1",
  as_of: "2026-09-05T02:00:00Z",
  sources: [
    {
      source: "mail",
      state: "checked",
      checked_through: "2026-09-05T01:30:00Z",
    },
    {
      source: "offers",
      state: "checked",
      checked_through: "2026-09-05T02:00:00Z",
    },
    { source: "calendar", state: "stale" },
    { source: "contracts", state: "permission_limited" },
    { source: "documents", state: "not_connected" },
  ],
};

const ALL_READ: DataCoverage = {
  ...READ_RUN,
  sources: READ_RUN.sources.map((source) => ({
    ...source,
    state: "checked",
    checked_through: "2026-09-05T01:30:00Z",
  })),
};

const OPS: GrantSpec = { data_coverage: ["read"] };

function coverage(answer: () => Response, allow: GrantSpec = OPS) {
  return () => {
    installFetchStub({
      "GET /me": meRoute(allow),
      "GET /analytics/coverage": answer,
    });
    return (
      <StoryProviders>
        <DataCoverageView locale="en" timezone={REPORTING_FIXTURE_ZONE} />
      </StoryProviders>
    );
  };
}

export const SomeSourcesUnread: Story = {
  render: coverage(() => jsonResponse(READ_RUN)),
};

export const EverySourceRead: Story = {
  render: coverage(() => jsonResponse(ALL_READ)),
};

// No run has completed: the server answers 204 and the view says so in words.
export const NeverRun: Story = {
  render: coverage(() => new Response(null, { status: 204 })),
};

export const WithoutTheGrant: Story = {
  render: coverage(() => jsonResponse(READ_RUN), {}),
};
