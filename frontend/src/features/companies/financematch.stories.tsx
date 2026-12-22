// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { FinanceMatchAction } from "./financematch";

type Match = components["schemas"]["FinanceCustomerMatch"];

const company = { id: "o-1", display_name: "Brightwater Logistics" };

const matches: Match[] = [
  {
    external_id: "C-1042",
    display_name: "Brightwater Logistics GmbH",
    domain: "brightwater.example",
    company,
    reason: "domain",
  },
  {
    external_id: "C-2210",
    display_name: "Brightwater Holding",
    company,
    reason: "name",
  },
];

const LIST = "GET /companies/o-1/finance-matches";

function matching(routes: RouteMap) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ integrations: ["update"] }),
      [LIST]: () => jsonResponse({ data: matches }),
      ...routes,
    });
    return (
      <StoryProviders>
        <FinanceMatchAction companyId="o-1" onLinked={() => undefined} />
      </StoryProviders>
    );
  };
}

async function openPicker(canvasElement: HTMLElement) {
  await userEvent.click(
    await within(canvasElement).findByTestId("finance-match-open"),
  );
  return within(await within(document.body).findByRole("dialog"));
}

const opened: Story["play"] = async ({ canvasElement }) => {
  // state: the picker exists only once Match is pressed
  await openPicker(canvasElement);
};

const meta: Meta<typeof FinanceMatchAction> = {
  title: "Records/Company 360/Finance match",
  component: FinanceMatchAction,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof FinanceMatchAction>;

export const Unlinked: Story = { render: matching({}) };

export const Suggestions: Story = { render: matching({}), play: opened };

export const SuggestionsDark: Story = {
  ...Suggestions,
  globals: { theme: "dark" },
};

export const NoSuggestions: Story = {
  render: matching({ [LIST]: () => jsonResponse({ data: [] }) }),
  play: opened,
};

export const Loading: Story = {
  render: matching({ [LIST]: () => new Promise<Response>(() => undefined) }),
  play: opened,
};

export const LinkedMeanwhile: Story = {
  render: matching({
    "POST /finance/source/matches": () =>
      jsonResponse({ title: "Conflict", status: 409, code: "conflict" }, 409),
  }),
  play: async ({ canvasElement }) => {
    // state: the stale-list line answers a link the reader presses
    const dialog = await openPicker(canvasElement);
    await userEvent.click(await dialog.findByTestId("finance-match-C-1042"));
    await dialog.findByRole("alert");
  },
};
