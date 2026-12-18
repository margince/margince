// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import { expect, fn, userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  heldThreadList,
  heldThreadPresentation,
} from "../../testing/heldthreads.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { WhyCell } from "./held-threads.cells";
import type { HeldDecide } from "./held-threads.decide";
import { HeldReview } from "./held-threads.review";
import { HeldThreadTable } from "./held-threads.table";

// The parts the held drawer is built from, each on its own: the row answers,
// the review queue and the reason badge. A decision here records its call
// instead of writing, so a play can read what the press asked for.

type HeldThread = components["schemas"]["HeldThread"];

const PERSONAL: HeldThread = {
  thread_key: "p-1",
  status: "held",
  pending: false,
  attempts: 1,
  has_message: true,
  kind: "personal",
  subject: "Dinner on Friday",
  activity_id: "01a05500-0000-7000-8000-0000000000b1",
  occurred_at: "2026-08-30T09:12:00Z",
  participants: [{ address: "noor@example.com" }],
  participant_count: 1,
};

const ASKING: HeldThread = {
  thread_key: "p-2",
  status: "pending",
  pending: true,
  attempts: 1,
  has_message: true,
  subject: "Pricing for the second site",
  activity_id: "01a05500-0000-7000-8000-0000000000b2",
  occurred_at: "2026-08-29T15:40:00Z",
  participants: [{ address: "buyer@harbour-logistics.example" }],
  participant_count: 1,
};

const ROWS = [PERSONAL, ASKING];

function decision(): HeldDecide {
  return {
    run: fn(async () => new Set<string>()),
    running: null,
    error: null,
    decided: new Set(),
  };
}

function withRoutes(children: () => ReactNode) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /capture/held-threads": () => jsonResponse(heldThreadList(ROWS)),
      ...Object.fromEntries(
        ROWS.map((row) => [
          `GET /activities/${row.activity_id}/email-presentation`,
          () => jsonResponse(heldThreadPresentation(row)),
        ]),
      ),
    });
    return <StoryProviders>{children()}</StoryProviders>;
  };
}

const meta = {
  title: "Settings/You/Connections/Held thread parts",
  component: HeldThreadTable,
} satisfies Meta<typeof HeldThreadTable>;
export default meta;

type Story = StoryObj<typeof meta>;

const tableDecide = decision();

// Every row answers for itself, and the row's share asks for that row alone.
export const RowAnswers: Story = {
  args: {
    rows: ROWS,
    decide: tableDecide,
    failed: false,
    stale: false,
    onOpenMail: fn(),
  },
  render: (args) => withRoutes(() => <HeldThreadTable {...args} />)(),
  play: async ({ canvasElement }) => {
    // state: one row's share sends that row and nothing else
    const [first] = await within(canvasElement).findAllByRole("button", {
      name: englishCopy["heldThreads.share"],
    });
    if (!first) throw new Error("no row offers a share");
    await userEvent.click(first);
    await expect(tableDecide.run).toHaveBeenCalledWith([PERSONAL], true);
  },
};

const reviewDecide = decision();

// The queue's first thread, its mail read in place, and S shares it.
export const ReviewQueue: Story = {
  args: {
    rows: ROWS,
    decide: reviewDecide,
    failed: false,
    stale: false,
    onOpenMail: fn(),
  },
  render: () =>
    withRoutes(() => (
      <HeldReview
        rows={ROWS}
        decide={reviewDecide}
        loading={false}
        failed={false}
        stale={false}
        onClose={fn()}
      />
    ))(),
  play: async ({ canvasElement }) => {
    // state: the S key shares the thread on show
    await within(canvasElement).findByRole("heading", {
      name: "Dinner on Friday",
    });
    await userEvent.keyboard("s");
    await expect(reviewDecide.run).toHaveBeenCalledWith([PERSONAL], true);
  },
};

// The two reasons side by side: a judged kind and a classifier still asking.
export const WhyBadges: Story = {
  args: {
    rows: ROWS,
    decide: decision(),
    failed: false,
    stale: false,
    onOpenMail: fn(),
  },
  render: () =>
    withRoutes(() => (
      <div className="held-threads-decision">
        <WhyCell row={PERSONAL} />
        <WhyCell row={ASKING} />
      </div>
    ))(),
};
