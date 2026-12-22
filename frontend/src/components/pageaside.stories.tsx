// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { Panel, PanelBody } from "../design-system/panel";
import { RecordTabs } from "../design-system/recordtabs";
import { RecordView } from "../design-system/recordview";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { installFetchStub } from "../testing/story-utils";
import { PageAsideProvider } from "./pageaside";

// The record's details pane, which always stands open beside the work under
// the tab row. It is drawn inside a `RecordView` because the pane is that view's
// aside slot. The fetch stub routes nothing, as this surface asks for no data.
//
// Check it at two widths. Under 1200px `PageZones` stacks the pane under the
// work column. The capture gate's canvas is 1024px wide, so its screenshots show
// that layout. `pnpm storybook` shows the 300px column on a wider display.

const meta: Meta<typeof PageAsideProvider> = {
  title: "Shell/Page aside",
  component: PageAsideProvider,
  parameters: { layout: "fullscreen" },
};
export default meta;
type Story = StoryObj<typeof PageAsideProvider>;

// Two of the company overview's own cards, in their empty state. The copy is
// real, from the catalog, so the pane is judged against the width and rhythm it
// actually carries.
function contextCards() {
  return (
    <>
      <Panel title={en["co.overview.allContacts"]}>
        <PanelBody>{en["co.overview.noEconomicBuyer"]}</PanelBody>
      </Panel>
      <Panel title={en["co.overview.otherOpen"]}>
        <PanelBody>{en["co.next.empty"]}</PanelBody>
      </Panel>
    </>
  );
}

// A record screen's shape: the view's aside holds the pane's cards.
function Record() {
  return (
    <RecordView
      identity="r-1"
      name="Brandt Automotive GmbH"
      zone="UTC"
      overviewOpen
      tabs={
        <RecordTabs
          options={["overview", "history"]}
          value="overview"
          onChange={() => undefined}
          labels={{ overview: en["tab.overview"], history: en["tab.history"] }}
        />
      }
      aside={contextCards()}
    >
      <Panel title={en["co.commercial.title"]}>
        <PanelBody>{en["co.deals.empty"]}</PanelBody>
      </Panel>
    </RecordView>
  );
}

function page(screen: ReactNode) {
  return () => {
    installFetchStub({});
    return (
      <LocaleProvider initial="en">
        <PageAsideProvider>
          <div className="wrap">{screen}</div>
        </PageAsideProvider>
      </LocaleProvider>
    );
  };
}

/** The pane open beside the work, under the tab row, at its own 300px. */
export const Open: Story = { render: page(<Record />) };
