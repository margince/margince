// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { CoverageExplorer } from "./coverageexplorer";

// Who on our side knows whom on theirs. The explorer is a dialog behind a link,
// so a `play` opens it — a closed one screenshots the trigger and nothing else.
const GRAPH = {
  as_of: "2026-08-13T09:00:00Z",
  root_id: "o-brandt",
  dropped_count: 0,
  groups_omitted: [],
  nodes: [
    {
      id: "o-brandt",
      kind: "company",
      label: "Brandt Automotive",
      root: true,
    },
    { id: "u-1", kind: "user", label: "Lars Brandt", root: false },
    { id: "u-2", kind: "user", label: "Dana Kessler", root: false },
    { id: "p-1", kind: "contact", label: "Anna Weber", root: false },
    { id: "p-2", kind: "contact", label: "Otto Fischer", root: false },
  ],
  edges: [
    {
      from: "u-1",
      to: "p-1",
      kind: "in_contact_with",
      strength_bucket: "strong",
    },
    {
      from: "u-2",
      to: "p-2",
      kind: "in_contact_with",
      strength_bucket: "weak",
    },
  ],
};

function story(graph: Record<string, unknown>) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ company: ["read"], contact: ["read"] }),
      "GET /companies/o-brandt/graph": () => jsonResponse(graph),
    });
    return (
      <StoryProviders>
        <CoverageExplorer companyId="o-brandt" />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof CoverageExplorer> = {
  title: "Records/Company 360/Contacts/Coverage explorer",
  component: CoverageExplorer,
};
export default meta;
type Story = StoryObj<typeof CoverageExplorer>;

export const Closed: Story = { render: story(GRAPH) };

// The grid a reader came for: one column per colleague, one row per contact, and
// the strength where they meet.
export const Opened: Story = {
  render: story(GRAPH),
  play: async ({ canvasElement }) => {
    // state: the explorer opens from its button, which no prop presses
    await userEvent.setup().click(within(canvasElement).getByRole("button"));
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

// Truncated or partly withheld: the answer below it is a subset, and both the
// found-somebody and the found-nobody reading have to say so.
export const IncompleteGraph: Story = {
  render: story({ ...GRAPH, dropped_count: 12 }),
  play: async ({ canvasElement }) => {
    // state: the explorer opens from its button, which no prop presses
    await userEvent.setup().click(within(canvasElement).getByRole("button"));
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};
