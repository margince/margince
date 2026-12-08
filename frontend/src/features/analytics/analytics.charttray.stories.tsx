// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { ChartTray } from "./analytics.charttray";
import { pageCharts, useChartTabs } from "./reporting.charts";
import { forecastEvaluation } from "./reporting.scenarios";
import { reportingStoryRoutes } from "./reporting.story-fixtures";
import "./analytics.board.css";
import "./analytics.css";

// A tab's charts as one tray over a single chart panel, built the way every
// reporting tab builds it. The first tab shows until another is pressed.
const meta: Meta = {
  title: "Records/Reports/Analytics/Chart tray",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <div className="analytics-body">
        <Story />
      </div>
    ),
  ],
};
export default meta;
type Story = StoryObj;

function Tray({ only }: Readonly<{ only?: number }>) {
  const tabs = useChartTabs(
    forecastEvaluation,
    pageCharts(forecastEvaluation),
    () => undefined,
  );
  return <ChartTray items={only == null ? tabs : tabs.slice(0, only)} />;
}

function Example({ only }: Readonly<{ only?: number }>) {
  installFetchStub(reportingStoryRoutes(forecastEvaluation));
  return (
    <StoryProviders>
      <Tray only={only} />
    </StoryProviders>
  );
}

export const Tabs: Story = { render: () => <Example /> };

export const TabsDark: Story = {
  render: () => <Example />,
  globals: { theme: "dark" },
};

// On a phone the tabs fold to one column; each keeps its whole switch.
export const TabsPhone: Story = {
  render: () => <Example />,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// One chart alone draws no row of tabs.
export const OneChart: Story = { render: () => <Example only={1} /> };
