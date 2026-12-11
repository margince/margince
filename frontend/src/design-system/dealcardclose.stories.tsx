// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type CSSProperties, useRef } from "react";
import { FIXTURE_TIMEZONE } from "../testing/mefixture";
import { DealCardClose } from "./dealcardclose";
import type { BoardDeal } from "./pipelineboard";

const MEASURED_AT = Date.parse("2026-09-15T12:00:00Z");

const grid: CSSProperties = {
  display: "grid",
  gridTemplateColumns: "max-content max-content",
  gap: "var(--space-2) var(--space-4)",
  alignItems: "baseline",
  font: "var(--fontBodySmall)",
};

function deal(extra: Partial<BoardDeal>): BoardDeal {
  return {
    id: "d-1",
    name: "Fabrikam expansion",
    company: "Acme GmbH",
    companyId: "o-1",
    valueMinor: 33_000,
    currency: "EUR",
    idleSince: "2026-09-10T12:00:00Z",
    measuredAt: MEASURED_AT,
    ...extra,
  };
}

type Case = Readonly<{
  label: string;
  deal: BoardDeal;
  closed?: string | null;
}>;

const CASES: readonly Case[] = [
  { label: "Open, closes this year", deal: deal({ closeDate: "2026-10-02" }) },
  {
    label: "Open, closes in another year",
    deal: deal({ closeDate: "2027-03-31" }),
  },
  {
    label: "Open, a day nobody confirmed",
    deal: deal({ closeDate: "2026-11-20", closeDateProvisional: true }),
  },
  { label: "Open, no close date (draws nothing)", deal: deal({}) },
  { label: "Won or lost, on a day", deal: deal({ closedAt: "2026-08-20" }) },
  { label: "Won or lost, no day", deal: deal({ closedAt: null }) },
  {
    label: "The caller's own words",
    deal: deal({}),
    closed: "Won with the renewal",
  },
  { label: "The caller has no words", deal: deal({}), closed: null },
];

// The line sits in a `deal-card`, because its type and ink are the card's.
function Lines() {
  const dealLink = useRef<HTMLAnchorElement>(null);
  return (
    <div className="deal-card">
      <a ref={dealLink} href="#/deals/d-1" className="sr-only">
        Fabrikam expansion
      </a>
      <div style={grid}>
        {CASES.map((c) => (
          <div key={c.label} style={{ display: "contents" }}>
            <span>{c.label}</span>
            <span>
              <DealCardClose
                deal={c.deal}
                closed={c.closed}
                zone={FIXTURE_TIMEZONE}
                dealLink={dealLink}
              />
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

// A deal card's close line in each state. An open deal shows its expected day,
// with the year only when it is not this one. A decided deal shows the day it
// closed, and an open deal with no day draws nothing.
const meta: Meta<typeof DealCardClose> = {
  title: "Components/Text and data display/Deal card close line",
  component: DealCardClose,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof DealCardClose>;

export const EveryState: Story = { render: () => <Lines /> };

export const EveryStateDark: Story = {
  render: () => <Lines />,
  globals: { theme: "dark" },
};
