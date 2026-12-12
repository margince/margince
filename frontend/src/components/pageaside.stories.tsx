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
import { PageAsideProvider, usePageAside } from "./pageaside";

// The record's details pane, in its two states: open beside the work under
// the tab row, and folded away.
//
// Drawn inside a `RecordView`, because the pane IS that view's aside slot: a
// story that floated the cards on their own would be reviewing a geometry the
// product never draws. The fetch stub routes nothing, because nothing on this
// surface asks the server anything and the empty stub is what says so.
//
// READ THIS AT TWO WIDTHS. Under 1200px PageZones stacks the pane under the
// work column rather than beside it; the capture gate's canvas is 1024px wide,
// so its screenshots are that layout, and the 300px column beside the work is
// what `pnpm storybook` shows on any display past 1200.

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

// A record screen's shape: it claims the pane and hands the view its content
// whether or not the pane is showing and says which.
function Record() {
  const details = usePageAside();
  return (
    <RecordView
      identity="r-1"
      name="Brandt Automotive GmbH"
      zone="UTC"
      tabs={
        <RecordTabs
          options={["overview", "history"]}
          value="overview"
          onChange={() => undefined}
          labels={{ overview: en["tab.overview"], history: en["tab.history"] }}
        />
      }
      aside={details.open ? contextCards() : undefined}
    >
      <Panel title={en["co.commercial.title"]}>
        <PanelBody>{en["co.deals.empty"]}</PanelBody>
      </Panel>
    </RecordView>
  );
}

function page(screen: ReactNode, open: boolean) {
  return () => {
    installFetchStub({});
    return (
      <LocaleProvider initial="en">
        <PageAsideProvider open={open}>
          <div className="wrap">{screen}</div>
        </PageAsideProvider>
      </LocaleProvider>
    );
  };
}

/** The pane open beside the work, under the tab row, at its own 300px. */
export const Open: Story = { render: page(<Record />, true) };

/** Folded away: the work takes the whole width and the view draws no aside. */
export const Folded: Story = { render: page(<Record />, false) };
