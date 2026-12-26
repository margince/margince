// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import type { ReportingLayout } from "./reporting.layout";
import { LayoutEditor } from "./reporting.layouteditor";
import {
  reportingCatalogClient,
  reportingStoryRoutes,
} from "./reporting.story-fixtures";
import "./reporting.css";

const meta: Meta = {
  title: "Records/Reports/Analytics/Layout editor",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const PIPELINE: ReportingLayout[number] = {
  title: "Pipeline",
  cards: [
    { id: "a", kind: "stage_distribution", width: "half" },
    { id: "b", kind: "bookings_trend", metric: "bookings_won", width: "half" },
  ],
};
const TARGETS: ReportingLayout[number] = {
  title: "Targets",
  cards: [{ id: "c", kind: "target_progress", width: "full" }],
};

function Editor({ start }: Readonly<{ start: ReportingLayout }>) {
  const [layout, setLayout] = useState(start);
  return (
    <LayoutEditor
      layout={layout}
      choices={[{ kind: "bookings_trend", metric: "bookings_won" }]}
      onChange={setLayout}
    />
  );
}

const editing = (start: ReportingLayout) => () => {
  installFetchStub(reportingStoryRoutes());
  return (
    <StoryProviders client={reportingCatalogClient()}>
      <Editor start={start} />
    </StoryProviders>
  );
};

/** Sections move by their arrows, and the first and the last each lack one. */
export const TwoSections: Story = { render: editing([PIPELINE, TARGETS]) };

/** One section cannot move or go, so it offers neither. */
export const OneSection: Story = { render: editing([PIPELINE]) };
