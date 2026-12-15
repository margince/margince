// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type HomeDeals, systemIssueCount } from "../../lib/homedeals";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealsSection } from "./home.deals";
import { OtherWorkSection } from "./home.otherwork";
import "./home.css";

// The five displays a section can be in, drawn on the Deals section and again on
// Other work. They are loading, current, last checked, partly available and
// confirmed empty. Each section carries its own display, so one stale source
// never turns the whole screen grey.
const meta: Meta = {
  title: "Shell/Home/Sections",
  parameters: { layout: "padded" },
  // The Deals section reads the session and the day to find a row a mailed
  // link selects; no story here selects one.
  beforeEach: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /home/deals": () => jsonResponse(day),
    });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
};
export default meta;

type Story = StoryObj;

const rows = [
  dealRow("a", "act_now", { name: "Pilot rollout" }),
  dealRow("b", "review", { name: "Quarterly audit", rank: 2 }),
  dealRow("c", "waiting", { name: "Framework agreement", rank: 3 }),
];
const work = [taskRow("t1", "Send the signed order form")];
const day: HomeDeals = homeDeals(rows, work);

const answered = { pending: false, refreshFailed: false, onRetry: () => {} };

function both(
  data: HomeDeals | undefined,
  read: Parameters<typeof DealsSection>[0]["read"],
) {
  return (
    <div style={{ display: "grid", gap: "var(--space-4)" }}>
      <DealsSection data={data} read={read} onOpenActivity={() => {}} />
      <OtherWorkSection
        items={data?.other_work ?? []}
        systemIssues={data ? systemIssueCount(data) : 0}
        section={data?.sections.other_work}
        read={read}
      />
    </div>
  );
}

export const Loading: Story = {
  render: () => both(undefined, { ...answered, pending: true }),
};

export const Current: Story = {
  render: () => both(day, answered),
};

export const LastChecked: Story = {
  render: () =>
    both(
      {
        ...day,
        sections: {
          ...day.sections,
          deals: {
            state: "failed",
            last_good_check_at: "2026-08-31T05:40:00Z",
          },
          other_work: {
            state: "failed",
            last_good_check_at: "2026-08-31T05:40:00Z",
          },
        },
      },
      {
        ...answered,
        refreshFailed: true,
        answeredAt: Date.parse("2026-08-31T05:40:00Z"),
      },
    ),
};

export const PartlyAvailable: Story = {
  render: () =>
    both(
      {
        ...day,
        sections: {
          ...day.sections,
          deals: { state: "partial", failed_sources: ["mail"] },
          other_work: { state: "partial", failed_sources: ["calendar"] },
        },
      },
      answered,
    ),
};

export const ConfirmedEmpty: Story = {
  render: () => both(homeDeals(), answered),
};

export const NothingDueButWorkLater: Story = {
  render: () =>
    both(
      {
        ...homeDeals(),
        sections: {
          deals: { state: "loaded" },
          leads: { state: "loaded" },
          other_work: { state: "loaded", empty_reason: "work_outside_today" },
          meetings: { state: "loaded" },
        },
      },
      answered,
    ),
};

export const SourceUnreadable: Story = {
  render: () =>
    both(
      {
        ...homeDeals(),
        sections: {
          deals: {
            state: "failed",
            failed_sources: ["mail"],
            empty_reason: "source_unreadable",
          },
          leads: { state: "loaded" },
          other_work: { state: "loaded" },
          meetings: { state: "loaded" },
        },
      },
      answered,
    ),
};

const alike = {
  text: "Has news since 11 Dec.",
  made_by: "rule",
  made_at: "2026-08-31T05:00:00Z",
} as const;

export const Glance: Story = {
  render: () =>
    both(
      homeDeals(
        [
          ...["a", "b", "c", "d", "e", "f"].map((id, rank) =>
            dealRow(id, "act_now", { name: `Rollout ${id}`, rank }),
          ),
          ...["x", "y", "z"].map((id, rank) =>
            dealRow(id, "review", {
              name: `Renewal ${id}`,
              rank: 10 + rank,
              sentence: alike,
            }),
          ),
          dealRow("w", "waiting", { name: "Framework agreement", rank: 20 }),
          dealRow("h", "scheduled", { name: "Site visit", rank: 21 }),
        ],
        work,
      ),
      answered,
    ),
};
