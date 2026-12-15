// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactFocusPane } from "./contactfocus.pane";
import { populated } from "./contactpage.fixtures";

// The contact's own Focus card as Home's Worklist drawer draws it, without verbs.
// The card's skeleton stands in while the read is out.
const meta: Meta = {
  title: "Records/Contact/Focus card in a pane",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const id = populated.contact.id;

function pane(routes: Parameters<typeof installFetchStub>[0]) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read", "update"], activity: ["read"] }),
      ...routes,
    });
    return (
      <StoryProviders>
        <div style={{ maxInlineSize: "34rem" }}>
          <ContactFocusPane id={id} />
        </div>
      </StoryProviders>
    );
  };
}

export const Busy: Story = {
  render: pane({ [`GET /contacts/${id}/360`]: () => jsonResponse(populated) }),
};

export const Loading: Story = {
  render: pane({
    [`GET /contacts/${id}/360`]: () => new Promise(() => undefined),
  }),
};

export const ReadFailed: Story = {
  render: pane({
    [`GET /contacts/${id}/360`]: () =>
      jsonResponse({ title: "Unavailable", status: 503 }, 503),
  }),
};

export const BusyPhone: Story = {
  ...Busy,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
