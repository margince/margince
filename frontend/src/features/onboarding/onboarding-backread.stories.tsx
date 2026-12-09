// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { BackreadPanel, useOnboardingBackread } from "./onboarding-backread";

// The backread step for the fe-uat render gate, one story per branch.
// They cover the window pick with its scope and a failed estimate that still
// allows the read. They also cover a run in progress with and without a
// denominator, the finished read, and the two failure states.
// Every fixture is a valid BackfillStatus/BackfillPreview.
// Nothing here renders a count the wire could not have sent.

type BackfillStatus = components["schemas"]["BackfillStatus"];

// The panel as the connect step mounts it: the choice hook and its panel. The
// start is the step footer's, storied with the connect scene.
function Backread({ initial }: Readonly<{ initial: BackfillStatus }>) {
  const choice = useOnboardingBackread({ provider: "gmail", initial });
  return <BackreadPanel choice={choice} />;
}

function backreadStory(initial: BackfillStatus, routes: RouteMap = {}) {
  return () => {
    installFetchStub(routes);
    return (
      <StoryProviders>
        <Backread initial={initial} />
      </StoryProviders>
    );
  };
}

const preview =
  (extra: Record<string, unknown> = {}) =>
  () =>
    jsonResponse({
      window: "6m",
      estimated_messages: 4820,
      after_date: "2026-01-31",
      computed_at: "2026-07-31T09:12:00Z",
      ...extra,
    });

const meta: Meta<typeof Backread> = {
  title: "Onboarding/Backread",
  component: Backread,
};
export default meta;
type Story = StoryObj<typeof Backread>;

export const Pick: Story = {
  render: backreadStory(
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": preview({
        estimated_cost_minor: 310,
        currency: "USD",
        estimate_quality: "observed",
      }),
    },
  ),
};

// A cost under one cent per 1,000 emails reads "under"; a total that rounded
// to zero shows no rate, because it could hide any real one.
export const RateUnderOneCent: Story = {
  render: backreadStory(
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": preview({
        estimated_messages: 400000,
        estimated_cost_minor: 1,
        currency: "USD",
        estimate_quality: "observed",
      }),
    },
  ),
};

export const ZeroCostShowsNoRate: Story = {
  render: backreadStory(
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": preview({
        estimated_cost_minor: 0,
        currency: "USD",
        estimate_quality: "observed",
      }),
    },
  ),
};

// The count is still running. The scope says so and the read is offered
// anyway: the window is what the reader picked and what bounds the run, so
// nothing about the start is waiting on the number.
export const Counting: Story = {
  render: backreadStory(
    { state: "none" },
    // Never settles, which is the steady state this story is about.
    { "POST /connectors/gmail/backfill/preview": () => new Promise(() => {}) },
  ),
  play: async ({ canvasElement }) => {
    // state: the count never settles, so only a pending stub reaches it
    const canvas = within(canvasElement);
    await canvas.findByText(/Counting messages/i);
  },
};

// A cold-start workspace has no priced call history, so the estimate is a
// work-shape floor and says so.
export const HeuristicEstimate: Story = {
  render: backreadStory(
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": preview({
        estimate_quality: "heuristic",
      }),
    },
  ),
};

// The estimator failed. The read is still offered: not knowing the size of a
// mailbox is a reason to say so, never a reason to refuse.
export const EstimateFailed: Story = {
  render: backreadStory(
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": () =>
        Response.json(
          {
            code: "provider_unreachable",
            detail: "The mailbox did not answer in time.",
          },
          {
            status: 502,
            headers: { "Content-Type": "application/problem+json" },
          },
        ),
    },
  ),
  play: async ({ canvasElement }) => {
    // state: the failure answers only the preview read, so no arg reaches it
    await within(canvasElement).findByText(/period could not be estimated/i);
  },
};

export const Queued: Story = {
  render: backreadStory({ state: "queued", window: "6m" }),
};

export const Running: Story = {
  render: backreadStory({
    state: "running",
    window: "6m",
    estimated_messages: 4820,
    counts: {
      messages_scanned: 1960,
      captured: 730,
      skipped: 1230,
      contacts_created: 214,
      companies_created: 58,
    },
    updated_at: "2026-07-31T09:20:00Z",
  }),
};

// No provider-side count to divide by: an open tally, and no bar that would
// imply an end nobody knows.
export const RunningWithoutDenominator: Story = {
  render: backreadStory({
    state: "running",
    window: "12m",
    estimated_messages: null,
    counts: { messages_scanned: 640, captured: 191 },
  }),
};

// Partial counts: the tallies the run reported and no others: an absent count
// is a measurement nobody took, not a zero.
export const PartialCounts: Story = {
  render: backreadStory({
    state: "running",
    counts: { messages_scanned: 88 },
  }),
};

export const Done: Story = {
  render: backreadStory({
    state: "done",
    window: "6m",
    estimated_messages: 4820,
    counts: {
      messages_scanned: 4820,
      captured: 1804,
      skipped: 3016,
      contacts_created: 512,
      companies_created: 143,
    },
    completed_at: "2026-07-31T09:41:00Z",
  }),
};

export const Failed: Story = {
  render: backreadStory({
    state: "error",
    counts: { messages_scanned: 410, captured: 120 },
    last_error_class: "auth",
  }),
};

export const Cancelled: Story = {
  render: backreadStory({
    state: "cancelled",
    counts: { messages_scanned: 300, captured: 96, contacts_created: 31 },
  }),
};

// The way back out of a stopped read: the pick returns, opened on the window
// that already ran. Without it the step ended on the stopped run with only the
// exit, and a reader who pressed stop had no second chance at their history.
export const RestartAfterCancel: Story = {
  render: backreadStory(
    {
      state: "cancelled",
      window: "12m",
      counts: { messages_scanned: 300, captured: 96 },
    },
    {
      "POST /connectors/gmail/backfill/preview": preview({ window: "12m" }),
    },
  ),
  play: async ({ canvasElement }) => {
    // state: the new estimate answers only a press of Start, so no arg reaches it
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: /Start a new import/ }),
    );
    await canvas.findByText(/About 4,820 messages/);
  },
};

// Stopping a live read: the status row answers cancelled and the outcome says
// plainly that nothing was written.
export const Stopping: Story = {
  render: backreadStory(
    { state: "running", counts: { messages_scanned: 120 } },
    {
      "DELETE /connectors/gmail/backfill": () =>
        jsonResponse({ state: "cancelled" }),
      "GET /connectors/gmail/backfill": () =>
        jsonResponse({ state: "cancelled", counts: { messages_scanned: 120 } }),
    },
  ),
  play: async ({ canvasElement }) => {
    // state: the outcome answers only a press of Stop, so no arg reaches it
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: /stop import/i }),
    );
    await canvas.findByText(/Nothing was written/i);
  },
};

export const CappedHistory: Story = {
  render: backreadStory(
    { state: "none" },
    {
      "POST /connectors/gmail/backfill/preview": () =>
        jsonResponse({
          window: "6m",
          after_date: "2026-01-31",
          computed_at: "2026-07-23T10:00:00Z",
          estimated_messages: 20000,
          estimate_is_floor: true,
          estimated_cost_minor: 300,
          currency: "USD",
        }),
    },
  ),
};

export const CappedHistoryDark: Story = {
  ...CappedHistory,
  globals: { theme: "dark" },
};
