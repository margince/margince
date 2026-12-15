// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { StoryProviders } from "../../testing/story-utils";
import type { AnalyticsScope } from "./analytics.context";
import { FirstRunNotice } from "./analytics.firstrun";

// What Analytics says when the population it measured holds no deal. An own
// scope points to the whole company and a team names itself. A company with no
// deal at all points to the pipeline.

const meta: Meta = {
  title: "Records/Reports/Analytics/First run",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const company: AnalyticsScope = { kind: "workspace", label: "Whole company" };
const mine: AnalyticsScope = { kind: "owner", id: "u-rep-1", label: "Riley" };
const team: AnalyticsScope = { kind: "team", id: "t-1", label: "Berlin" };

function notice(scope: AnalyticsScope) {
  return () => (
    <StoryProviders>
      <FirstRunNotice
        holdsDeals={false}
        scope={scope}
        allowedScopes={[company, team, mine]}
        onSelectScope={() => undefined}
      />
    </StoryProviders>
  );
}

export const OwnScopeEmpty: Story = { render: notice(mine) };

export const TeamEmpty: Story = { render: notice(team) };

export const CompanyEmpty: Story = { render: notice(company) };
