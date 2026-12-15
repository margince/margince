// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { DEAL_ID, dealFocusRoutes } from "../../../testing/recordfocuscard";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealFocusPane } from "./dealfocus.pane";

// The readings of the deal's Focus card, as Home's Worklist drawer draws them.
// The card's skeleton stands in while the reads are out.
const meta: Meta = {
  title: "Records/Deal 360/Focus card in a pane",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const me = meRoute({ deal: ["read", "update"], activity: ["read", "create"] });

function pane(routes: Parameters<typeof installFetchStub>[0]) {
  return () => {
    installFetchStub({ "GET /me": me, ...routes });
    return (
      <StoryProviders>
        <div style={{ maxInlineSize: "34rem" }}>
          <DealFocusPane id={DEAL_ID} />
        </div>
      </StoryProviders>
    );
  };
}

export const Busy: Story = { render: pane(dealFocusRoutes()) };

export const Loading: Story = {
  render: pane({
    [`GET /deals/${DEAL_ID}`]: () => new Promise(() => undefined),
  }),
};

export const ReadFailed: Story = {
  render: pane({
    [`GET /deals/${DEAL_ID}`]: () =>
      jsonResponse({ title: "Unavailable", status: 503 }, 503),
  }),
};

export const BusyPhone: Story = {
  ...Busy,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const BusyDark: Story = { ...Busy, globals: { theme: "dark" } };
