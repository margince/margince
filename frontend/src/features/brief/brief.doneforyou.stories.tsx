// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { userEvent, within } from "storybook/test";
import type { Receipt } from "../../lib/handled";
import type { HomeDoneDeal } from "../../lib/homedone";
import { OpenSourceProvider } from "../../lib/opensource";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { automaticStageReceipt } from "../../testing/worklist.receiptreview.fixtures";
import { DoneForYou } from "./brief.doneforyou";
import { ChangeRow } from "./brief.doneforyou.change";
import { DealCard } from "./brief.doneforyou.deal";
import "./brief.css";
import "./daily.css";

const meta: Meta<typeof DoneForYou> = {
  title: "Shell/Home/Done for you",
  component: DoneForYou,
};
export default meta;
type Story = StoryObj<typeof DoneForYou>;

const deal = (n: number) => `01a00000-0000-7000-8000-0000000003${10 + n}`;
const audit = (n: number, c = 0) =>
  `01a00000-0000-7000-8000-00000000${400 + n}${c}`;

function change(
  n: number,
  name: string,
  headline: string,
  patch: Partial<Receipt> = {},
  c = 0,
): Receipt {
  const id = audit(n, c);
  return {
    ...automaticStageReceipt,
    id,
    headline,
    summary: headline,
    subject: { type: "deal", id: deal(n), label: name },
    undo: { audit_log_id: id, version: 7, reversed: false },
    ...patch,
  };
}

const REVIEW = {
  kind: "stage" as const,
  accepted: false,
  reversed: false,
  version: 7,
  can_undo: true,
  can_accept: true,
  writable: true,
};

// Win probability moved three times in four days: the newest two wait, and
// the oldest was replaced by them before anyone looked.
const probability = (before: number | null, after: number) => [
  { field: "probability", type: "number" as const, before, after },
];
const FLIP_FLOP: Receipt[] = [
  change(
    4,
    "Straight X platform rollout",
    'Changed the win probability on "Straight X platform rollout": 50% → 0%',
    {
      kind: "deal_probability",
      reason:
        "The customer confirmed the board rejected the project and they are closing the deal on their side.",
      changes: probability(50, 0),
      review: { ...REVIEW, kind: "probability" },
    },
    0,
  ),
  change(
    4,
    "Straight X platform rollout",
    'Changed the win probability on "Straight X platform rollout": 0% → 50%',
    {
      kind: "deal_probability",
      reason:
        "The customer is actively using the tool and working on improvements with us.",
      occurred_at: "2026-09-12T09:05:00Z",
      changes: probability(0, 50),
      review: { ...REVIEW, kind: "probability" },
    },
    1,
  ),
  change(
    4,
    "Straight X platform rollout",
    'Changed the win probability on "Straight X platform rollout": the stage\'s → 0%',
    {
      kind: "deal_probability",
      reason: "The client's board rejected the implementation.",
      occurred_at: "2026-09-09T06:40:00Z",
      changes: probability(null, 0),
      review: {
        ...REVIEW,
        kind: "probability",
        can_accept: false,
        can_undo: false,
      },
    },
    2,
  ),
];

const RECEIPTS: Receipt[] = [
  change(
    1,
    "Acme — ERP implementation",
    'Closed "Acme — ERP implementation" as lost',
    {
      reason:
        "The buyer confirmed the project was cancelled after the budget was withdrawn.",
      customer_quote:
        "We have to cancel the ERP project; the budget was withdrawn last week.",
      source_record: {
        type: "activity",
        id: deal(9),
        label: "Re: ERP rollout timeline",
      },
    },
  ),
  change(
    2,
    "Nordlicht Logistik und Lagerhaltung — Warehouse management system, phase two of three, Hamburg and Bremen sites",
    'Moved "Nordlicht" from Proposal to Negotiation. Probability now 60%',
    {
      reason: "Procurement asked for contract terms and named a signing date.",
      occurred_at: "2026-09-10T09:00:00Z",
    },
  ),
  change(
    3,
    "PIM Rollout",
    'Changed the amount on "PIM Rollout": 40,000.00 EUR → 45,000.00 EUR',
    {
      reason: "The latest quote names a higher total.",
      kind: "deal_amount",
      review: { ...REVIEW, kind: "amount" },
    },
  ),
  change(
    3,
    "PIM Rollout",
    'Changed the win probability on "PIM Rollout": 40% → 55%',
    {
      kind: "deal_probability",
      reason: undefined,
      review: { ...REVIEW, kind: "probability", accepted: true },
    },
    1,
  ),
];

function done(receipts: readonly Receipt[], maintenance = 0) {
  const ids = [...new Set(receipts.map((r) => r.subject?.id ?? ""))];
  const deals = ids.map((id) => ({
    deal_id: id,
    deal_name: receipts.find((r) => r.subject?.id === id)?.subject?.label ?? "",
    version: 7,
    audit_log_ids: receipts
      .filter((r) => r.subject?.id === id && !r.review?.accepted)
      .map((r) => r.id),
    kinds: ["close_lost" as const],
    latest_at: "2026-09-13T07:15:00Z",
    receipts: receipts.filter((r) => r.subject?.id === id),
    unloaded: 0,
  }));
  return {
    as_of: "2026-09-13T08:00:00Z",
    since: "2026-09-12T08:00:00Z",
    base_currency: "EUR",
    deals_total: deals.length,
    truncated: false,
    deals,
    maintenance: { count: maintenance, is_floor: maintenance >= 200 },
    sources_unavailable: [],
  };
}

function stub(receipts: readonly Receipt[], maintenance = 0) {
  stubWithSession(
    { "GET /home/done": () => jsonResponse(done(receipts, maintenance)) },
    { deal: ["read", "update"] },
  );
}

/**
 * Four deals. One probability moved back and forth, with one change
 * replaced. Then a quote, a long name, and a deal with one change accepted
 * before Margince stopped asking. A short preview stands under the section heading.
 */
export const ChangedDeals: Story = {
  render: () => {
    stub([...FLIP_FLOP, ...RECEIPTS]);
    return (
      <StoryProviders>
        <OpenSourceProvider openSource={() => undefined}>
          <div className="daily">
            <DoneForYou />
          </div>
        </OpenSourceProvider>
      </StoryProviders>
    );
  },
};

/** The same deals on a phone: steps take the width, verbs go full width. */
export const ChangedDealsPhone: Story = {
  render: () => {
    stub([...FLIP_FLOP, ...RECEIPTS]);
    return (
      <StoryProviders>
        <DoneForYou />
      </StoryProviders>
    );
  },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** More than five deals: the preview stops at five and the drawer holds all. */
export const AllChangesDrawer: Story = {
  render: () => {
    stub(
      Array.from({ length: 7 }, (_, i) =>
        change(i + 1, `Deal ${i + 1}`, `Closed "Deal ${i + 1}" as lost`, {
          reason: `The customer stopped answering after the call on day ${i + 1}.`,
        }),
      ),
    );
    return (
      <StoryProviders>
        <DoneForYou />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the drawer opens from the preview's "See all" button, which no arg presses
    const canvas = within(canvasElement);
    await userEvent.click(
      await canvas.findByRole("button", { name: "See all 7 deals" }),
    );
    await within(document.body).findByRole("dialog", {
      name: "7 deals Margince changed",
    });
  },
};

/** A change with no reason a current server could send says so. */
export const NoReasonRecorded: Story = {
  render: () => {
    stub([
      change(1, "PIM Rollout", 'Closed "PIM Rollout" as lost', {
        reason: undefined,
      }),
    ]);
    return (
      <StoryProviders>
        <DoneForYou />
      </StoryProviders>
    );
  },
};

export const ChangesOutsideOpenDeals: Story = {
  render: () => {
    stubWithSession(
      {
        "GET /home/done": () =>
          jsonResponse({
            ...done([], RECEIPTS.length),
            other_deal_changes: RECEIPTS,
          }),
      },
      { deal: ["read", "update"] },
    );
    return (
      <StoryProviders>
        <DoneForYou />
      </StoryProviders>
    );
  },
};

export const ChangesOutsideOpenDealsPhone: Story = {
  ...ChangesOutsideOpenDeals,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** The first deal the read lists, as Home's card draws it. */
function firstDeal(receipts: readonly Receipt[]): HomeDoneDeal {
  const deal = done(receipts).deals[0];
  if (!deal) throw new Error("the story's read lists no deal");
  return deal;
}

function OneDeal({
  receipts,
  startOpen,
}: Readonly<{ receipts: readonly Receipt[]; startOpen: boolean }>) {
  const [open, onOpen] = useState(startOpen);
  return (
    <StoryProviders>
      <ul className="brief-done-deals">
        <DealCard
          deal={firstDeal(receipts)}
          currency="EUR"
          open={open}
          onOpen={onOpen}
          asOf="2026-09-13T08:00:00Z"
        />
      </ul>
    </StoryProviders>
  );
}

export const ClosedDeal: Story = {
  render: () => {
    stub([]);
    return <OneDeal receipts={RECEIPTS.slice(0, 1)} startOpen={false} />;
  },
};

/** An open card: its steps run under the deal's name, across the whole card. */
export const OpenDeal: Story = {
  render: () => {
    stub([]);
    return <OneDeal receipts={FLIP_FLOP} startOpen />;
  },
};

export const OpenDealPhone: Story = {
  ...OpenDeal,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

/** Margince read this reason from the customer's words, so it stands in the voice. */
export const ReasonByAModel: Story = {
  render: () => {
    stub([]);
    return (
      <StoryProviders>
        <ol className="brief-done-changes">
          <ChangeRow
            receipt={{
              ...automaticStageReceipt,
              reason: "The customer confirmed the scope and requested a quote.",
              reason_kind: "inference",
            }}
            asOf="2026-09-13T08:00:00Z"
          />
        </ol>
      </StoryProviders>
    );
  },
};

export const ChangeStep: Story = {
  render: () => {
    stub([]);
    return (
      <StoryProviders>
        <ol className="brief-done-changes">
          <ChangeRow
            receipt={automaticStageReceipt}
            asOf="2026-09-13T08:00:00Z"
          />
        </ol>
      </StoryProviders>
    );
  },
};
