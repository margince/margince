// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent } from "storybook/test";
import type { components } from "../../../api/schema";
import { CompanyZoneProvider } from "../../../lib/companyzone";
import { ViewerZoneProvider } from "../../../lib/viewerzone";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealTimeline } from "./dealfigures";
import type { DealStandingInputs } from "./dealstanding";

const meta = {
  title: "Records/Deal 360/Figures",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;
type Activity = components["schemas"]["Activity"];
type Stage = components["schemas"]["Stage"];

const DEAL_ID = "01a03000-0000-7000-8000-000000000002";

const STAGES: Stage[] = ["Qualification", "Proposal sent", "Negotiation"].map(
  (name, index) => ({
    id: `s${index + 1}`,
    pipeline_id: "pl",
    name,
    position: index + 1,
    semantic: "open",
    win_probability: 20 + index * 20,
  }),
);

function activity(
  row: Pick<Activity, "id" | "kind" | "occurred_at"> & Partial<Activity>,
): Activity {
  return {
    occurred_precision: "instant",
    offers_email: false,
    is_done: false,
    source: "manual",
    captured_by: "human:u1",
    created_at: row.occurred_at,
    updated_at: row.occurred_at,
    ...row,
  };
}

// Read in the afternoon, so a day-only row's stored noon is already past.
const AS_OF = "2026-08-13T15:00:00Z";

function inputs(activities: Activity[]): DealStandingInputs {
  return {
    deal: {
      id: DEAL_ID,
      name: "Fleet retrofit",
      amount_minor: 4_800_000,
      currency: "EUR",
      pipeline_id: "pl",
      stage_id: "s2",
      status: "open",
      stalled: false,
      expected_close_date: "2026-09-30",
      source: "manual",
      captured_by: "human:u1",
      created_at: "2026-06-02T09:00:00Z",
      updated_at: "2026-08-01T10:00:00Z",
    },
    stages: STAGES,
    asOf: AS_OF,
    activities,
    offers: [],
    coverage: { withheld: false, pending: false },
    ladder: { advancing: false, advanceRefused: false, onAdvance: () => {} },
  };
}

function render(read: DealStandingInputs) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"] }),
      "GET /field-history": () =>
        jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <DealTimeline inputs={read} onOpenHistory={() => undefined} />
      </StoryProviders>
    );
  };
}

export const Booked: Story = {
  render: render(
    inputs([
      activity({
        id: "a-walk",
        kind: "meeting",
        meeting_status: "booked",
        subject: "Walkthrough",
        occurred_at: "2026-08-20T09:00:00Z",
      }),
    ]),
  ),
};

// A meeting booked for today by its day alone stays the next step all day.
// A visit logged the same way is on the line, named by its day.
export const DayOnlyToday: Story = {
  render: render(
    inputs([
      activity({
        id: "a-walk",
        kind: "meeting",
        meeting_status: "booked",
        subject: "Walkthrough",
        occurred_at: "2026-08-13T12:00:00Z",
        occurred_precision: "day",
      }),
      activity({
        id: "a-visit",
        kind: "note",
        subject: "Site visit",
        occurred_at: "2026-08-13T12:00:00Z",
        occurred_precision: "day",
        is_done: true,
      }),
    ]),
  ),
  play: async () => {
    // state: the mark's note opens on a press
    await userEvent.click(
      await screen.findByRole("button", { name: "Note, 13 Aug" }),
    );
    await screen.findByText("Site visit");
  },
};

// A meeting booked by its day alone, seen by a reader seven hours ahead of the
// company: the stop keeps the day the company's axis names.
export const DayOnlyAcrossZones: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"] }),
      "GET /field-history": () =>
        jsonResponse({
          data: [],
          page: { next_cursor: null, has_more: false },
        }),
    });
    return (
      <StoryProviders>
        <ViewerZoneProvider zone="Asia/Ho_Chi_Minh">
          <CompanyZoneProvider zone="Europe/Berlin">
            <DealTimeline
              inputs={inputs([
                activity({
                  id: "a-day",
                  kind: "meeting",
                  meeting_status: "held",
                  subject: "Walkthrough",
                  occurred_at: "2026-08-03T12:00:00Z",
                  occurred_precision: "day",
                  is_done: true,
                }),
              ])}
              onOpenHistory={() => undefined}
            />
          </CompanyZoneProvider>
        </ViewerZoneProvider>
      </StoryProviders>
    );
  },
  play: async () => {
    // state: the stop sits on 3 Aug, the company's day, not the reader's
    await expect(await screen.findByText(/3 Aug|Aug 3/)).toBeVisible();
  },
};
