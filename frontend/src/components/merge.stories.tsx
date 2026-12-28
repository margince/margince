// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { takesPress } from "../design-system/pressable";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { MergeAction } from "./merge";

// MergeAction owns its own open/search/target state — a play() interaction
// opens the dialog, types a search term (past the 250ms debounce), and
// picks the returned candidate, so the capture gate screenshots the
// "target picked, confirm line showing" state the brief asks for. The
// mutation is a react-query useMutation, so this needs the shared
// QueryClient provider even though no fetch ever actually fires here.
const meta: Meta<typeof MergeAction> = {
  title: "Patterns/Merge records",
  component: MergeAction,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof MergeAction>;

const SOURCE = {
  label: "Merge into…",
  sourceId: "p-1",
  sourceName: "Anna Weber",
  requires: { object: "contact", action: "update" } as const,
  searchTargets: () =>
    Promise.resolve([
      {
        id: "p-2",
        name: "Otto Fischer",
        detail: "Fischer AG · otto@example.com",
        writable: true,
      },
    ]),
  merge: (targetId: string) => Promise.resolve({ id: targetId }),
  invalidate: "contacts",
  recordKey: "contact",
  survivorRoute: (targetId: string) => ({
    screen: "contacts" as const,
    id: targetId,
  }),
};

export const TargetPicked: Story = {
  // The merge dialog mounts record chrome that reads the session, so the probe
  // has to be routed — an unrouted one fails every grant closed and renders a
  // branch this story is not named for.
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({ contact: ["read", "update"] }) });
  },
  args: SOURCE,
  play: async ({ canvasElement }) => {
    // state: the survivor is picked in a portaled dialog after a search
    // The trigger is in the canvas. The merge Modal portals to document.body.
    // So the picker is reached through `screen`, never a canvas-scoped query.
    await userEvent.click(within(canvasElement).getByTestId("merge-record"));
    await userEvent.type(screen.getByPlaceholderText("Search…"), "otto");
    await userEvent.click(await screen.findByText("Otto Fischer"));
    await waitFor(() =>
      expect(takesPress(screen.getByTestId("merge-confirm"))).toBe(true),
    );
  },
};

// Two contacts of one name: each candidate carries its company, title and
// email under the name, so the reader can tell them apart before picking.
export const LookAlikeCandidates: Story = {
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({ contact: ["read", "update"] }) });
  },
  args: {
    ...SOURCE,
    searchTargets: () =>
      Promise.resolve([
        {
          id: "p-2",
          name: "Anna Berg",
          detail: "Company A · CFO · anna.berg@example.com",
        },
        {
          id: "p-3",
          name: "Anna Berg",
          detail: "Company B · a.berg@example.com",
        },
        { id: "p-4", name: "Anna Bergmann" },
      ]),
  },
  play: async ({ canvasElement }) => {
    // state: the candidates list only after the merge dialog opens and a search runs
    await userEvent.click(within(canvasElement).getByTestId("merge-record"));
    await userEvent.type(screen.getByPlaceholderText("Search…"), "anna");
    await screen.findByText("Anna Bergmann");
  },
};

// An archived source cannot be folded into anything — a refusal by the
// record's STATE, so the verb stays and says why (STATE-4a). The sentence
// lives on the page that owns the record, and the control points at it, which
// is the half a `title` on a disabled button cannot do.
export const RefusedByArchive: Story = {
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({ contact: ["read", "update"] }) });
  },
  args: { ...SOURCE, disabledReasonId: "merge-refusal" },
  render: (args) => (
    <>
      <MergeAction {...args} />
      <p id="merge-refusal" className="t-caption">
        This contact is archived. Restore them to change anything here.
      </p>
    </>
  ),
};

// A read seat is told about its seat, whatever its role holds.
export const RefusedBySeat: Story = {
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read", "update"] }, { seat: "read" }),
    });
  },
  args: SOURCE,
};

// A role that only reads is told to ask for another role.
export const RefusedByRole: Story = {
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({ contact: ["read"] }) });
  },
  args: SOURCE,
};
