// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { Field } from "../../design-system/atoms";
import { ViewTabs } from "../../design-system/listsurface";
import { Select } from "../../design-system/select";
import { StoryProviders } from "../../testing/story-utils";
import { AnalyticsViewsSlot, PageHeadVerbs } from "./analytics.headverbs";
import { OverviewHead } from "./analytics.overview.head";
import { OverviewViewMenu } from "./analytics.overview.viewmenu";
import "./analytics.css";

const meta: Meta = {
  title: "Records/Reports/Analytics/Overview head",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const VIEWS = [
  { id: "sales", label: "Sales review" },
  { id: "prospecting", label: "My prospecting" },
  { id: "team", label: "Team prospecting" },
];

function Dial({ label, value }: Readonly<{ label: string; value: string }>) {
  const [picked, setPicked] = useState(value);
  return (
    <Field label={label}>
      {(field) => (
        <Select
          {...field}
          value={picked}
          options={[{ value, label: value }]}
          onChange={setPicked}
        />
      )}
    </Field>
  );
}

// The page's head and an Overview view's head, as the shell lays them out.
// Views and verbs stand beside the name; the dials stand above the figures.
function Head({ withViews }: Readonly<{ withViews: boolean }>) {
  const [slot, setSlot] = useState<HTMLElement | null>(null);
  const [view, setView] = useState(0);
  return (
    <StoryProviders>
      <PageHeadVerbs
        library="reports"
        setup={["targets", "definitions"]}
        section="overview"
        viewsSlot={setSlot}
      />
      <AnalyticsViewsSlot.Provider value={slot}>
        <OverviewHead
          switcher={
            withViews ? (
              <ViewTabs
                views={VIEWS}
                activeView={view}
                onViewChange={setView}
                label="Overview view"
              />
            ) : null
          }
          dials={
            <>
              <Dial label="Record scope" value="Whole company" />
              <Dial label="Date range" value="This fiscal quarter" />
            </>
          }
          view={<OverviewViewMenu footer={null} />}
          caption="1 October – 31 December · Actuals through 8 Dec, 06:01"
        />
      </AnalyticsViewsSlot.Provider>
    </StoryProviders>
  );
}

/** A manager's head: three views beside the name, Reports and Setup at the end. */
export const SalesReview: Story = { render: () => <Head withViews /> };

/** A seller offered one view: no tabs, the dials and View alone. */
export const OneView: Story = { render: () => <Head withViews={false} /> };

/** At phone width the views wrap onto their own row above Reports and Setup. */
export const Phone: Story = {
  render: () => <Head withViews />,
  globals: { viewport: { value: "phone" } },
};
