// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { WorklistView } from "../../lib/worklistviews";
import { jsonResponse, StoryProviders } from "../../testing/story-utils";
import { DrawerTypeBar, DrawerViewTabs } from "./worklist.drawerhead";
import type { Worklist, WorklistScope } from "./worklist.queries";
import "./worklist.embedded.css";

// The Worklist's head in Home's drawer. A seat with one scope gets no
// whose-work button, so `OneScope` shows the tab row without it.

const roster = {
  data: [
    {
      id: "00000000-0000-4000-8000-000000000001",
      display_name: "Lena Fischer",
    },
  ],
  page: { next_cursor: null, has_more: false },
};

function day(scopes: readonly WorklistScope[]): Worklist {
  return {
    as_of: "2026-09-02T09:00:00Z",
    scope: "mine",
    scope_options: [...scopes],
    queue: [],
    summary: { urgent: 2, due: 3, in_play: 1, lower_priority: 4, total: 10 },
    sources_unavailable: [],
    reach: [],
    // Counts per kind, so the type menu shows its figures.
    counts: [
      { category: "decisions", considered: 8, shown: 8, more_available: false },
      { category: "tasks", considered: 30, shown: 2, more_available: true },
    ],
    readings: {
      changed_since_brief: 0,
      revenue_at_risk_minor: 0,
      revenue_currency: "EUR",
      buyer_replies: 0,
      prospecting: 0,
      review: 0,
      more_available: false,
    },
  };
}

function DrawerHead({
  scopes,
  view = "today",
}: Readonly<{ scopes: readonly WorklistScope[]; view?: WorklistView }>) {
  globalThis.fetch = (async (): Promise<Response> =>
    jsonResponse(roster)) as typeof fetch;
  const props = {
    day: day(scopes),
    loaded: [],
    scope: "mine" as const,
    view,
    filter: "all" as const,
    owner: "",
    onScope: () => {},
    onView: () => {},
    onFilter: () => {},
    onOwner: () => {},
  };
  return (
    <StoryProviders>
      <div className="wrap worklist worklist-embedded">
        <div className="worklist-drawerhead">
          <DrawerViewTabs {...props} />
          <DrawerTypeBar {...props} />
        </div>
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof DrawerHead> = {
  title: "Records/Worklist/Drawer head",
  component: DrawerHead,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof DrawerHead>;

/** A manager's seat: every scope, so whose work sits at the tab row's end. */
export const EveryScope: Story = {
  args: { scopes: ["mine", "unassigned", "team", "all"] },
};
export const EveryScopeDark: Story = {
  ...EveryScope,
  globals: { theme: "dark" },
};
/** A rep's seat: one scope, so the tabs stand alone. */
export const OneScope: Story = { args: { scopes: ["mine"] } };
/** The Decisions tab, with its own kinds in the type menu. */
export const TheDecisionsView: Story = {
  args: { scopes: ["mine", "team"], view: "decisions" },
};
