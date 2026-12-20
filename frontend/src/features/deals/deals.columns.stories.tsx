// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { ListTable } from "../../design-system/listtable";
import { PipelineBoard } from "../../design-system/pipelineboard";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider, translate, useT } from "../../i18n";
import { buildStageTotals } from "../../lib/deals.queries";
import { StoryProviders } from "../../testing/story-utils";
import type { Deal, Stage } from "./deals";
import { buildColumns, dealColumns, type StageLabel } from "./deals.columns";

const meta: Meta = {
  title: "Records/Deals/Converted board",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const stage: Stage = {
  id: "qualified",
  pipeline_id: "sales",
  name: "Qualified",
  position: 0,
  semantic: "open",
  win_probability: 50,
};

const deals: Deal[] = [
  {
    id: "priced",
    name: "Fleet retrofit",
    currency: "USD",
    amount_minor: 100_000,
  },
  {
    id: "unpriced",
    name: "Solar pilot",
    currency: "JPY",
    amount_minor: 200_000,
  },
].map<Deal>((deal) => ({
  ...deal,
  pipeline_id: stage.pipeline_id,
  stage_id: stage.id,
  status: "open",
  source: "manual",
  captured_by: "human:demo",
  created_at: "2026-10-01T00:00:00Z",
  updated_at: "2026-10-01T00:00:00Z",
}));

export const PartialCoverage: Story = {
  render: () => (
    <LocaleProvider initial="en">
      <PipelineBoard
        columns={buildColumns(
          [stage],
          deals,
          buildStageTotals(
            [
              {
                stage_id: stage.id,
                deals: 2,
                base_minor: 90_000,
                weighted_base_minor: 45_000,
                coverage: {
                  aggregates: ["raw_minor"],
                  partial: true,
                  no_value_deals: 0,
                  no_rate_deals: 1,
                  missing_currencies: ["JPY"],
                },
              },
            ],
            "EUR",
            "2026-10-01T23:30:00Z",
            UTC_ZONE,
          ),
          { marks: new Map(), unreadable: new Set() },
        )}
        cardHref={(deal) => `#/deals/${deal.id}`}
        zone={UTC_ZONE}
      />
    </LocaleProvider>
  ),
};

const withStatus = (status: Deal["status"]): Deal => ({
  id: `status-${status}`,
  name: "Fleet retrofit",
  pipeline_id: stage.pipeline_id,
  stage_id: stage.id,
  status,
  source: "manual",
  captured_by: "human:demo",
  created_at: "2026-10-01T00:00:00Z",
  updated_at: "2026-10-01T00:00:00Z",
});

// The table's status cell reads in the reader's language.
export const StatusInVietnamese: Story = {
  render: () => {
    const status = dealColumns(
      (key) => translate("vi", key),
      "vi",
      UTC_ZONE,
      new Map(),
    ).find((column) => column.key === "status");
    return (
      <LocaleProvider initial="vi">
        <span style={{ display: "flex", gap: "var(--space-2)" }}>
          {status?.cell(withStatus("open"))}
          {status?.cell(withStatus("lost"))}
        </span>
      </LocaleProvider>
    );
  },
};

// A row whose company and amount the reader's role may not see, beside one
// that names neither, while the pipeline's stage names are still loading.
function MarkedDealTable() {
  const t = useT();
  const marked: Deal[] = [
    {
      ...withStatus("open"),
      id: "withheld",
      company_id: null,
      amount_minor: null,
      masked_fields: ["company_id", "amount_minor"],
    },
    { ...withStatus("open"), id: "bare", name: "Solar pilot" },
  ];
  return (
    <ListTable
      rows={marked}
      columns={dealColumns(t, "en", UTC_ZONE, undefined, [])}
      rowKey={(deal) => deal.id}
      unit="deals"
    />
  );
}

export const TableMarks: Story = {
  render: () => (
    <StoryProviders>
      <MarkedDealTable />
    </StoryProviders>
  ),
};

// A closing stage is a badge, so a won or lost deal does not read as one more
// step of the funnel. An open stage stays plain words.
const STAGE_LABELS = new Map<string, StageLabel>([
  ["proposal", { name: "Proposal", semantic: "open" }],
  ["won", { name: "Won", semantic: "won" }],
  ["lost", { name: "Lost", semantic: "lost" }],
]);

function StagedDealTable() {
  const t = useT();
  const staged: Deal[] = [
    { ...withStatus("open"), id: "open", stage_id: "proposal" },
    { ...withStatus("won"), id: "won", name: "Cobalt Mining", stage_id: "won" },
    { ...withStatus("lost"), id: "lost", name: "Westfalen", stage_id: "lost" },
  ];
  return (
    <ListTable
      rows={staged}
      columns={dealColumns(t, "en", UTC_ZONE, STAGE_LABELS, [])}
      rowKey={(deal) => deal.id}
      unit="deals"
    />
  );
}

export const ClosingStages: Story = {
  render: () => (
    <StoryProviders>
      <StagedDealTable />
    </StoryProviders>
  ),
};
