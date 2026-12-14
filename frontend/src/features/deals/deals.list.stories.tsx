// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { playOpenView } from "../../testing/listview.play";
import { WRITES_RECORDS } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealsScreen, type Pipeline } from "./deals";
import { PipelinePicker } from "./deals.pipelinepicker";

const meta: Meta = {
  title: "Records/Deals/Page",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const deal = {
  id: "d1",
  name: "Fleet retrofit",
  amount_minor: 4_800_000,
  currency: "EUR",
  pipeline_id: "pl",
  stage_id: "s1",
  status: "open",
  source: "manual",
  captured_by: "human:u1",
  created_at: "2026-06-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

// The board is the list surface's body, so the rail, count and dials stand
// above it as above the table. Without them, a reader cannot see or undo what
// narrowed the pipeline.
const boardStages = [
  {
    id: "s1",
    pipeline_id: "pl",
    name: "Qualify",
    position: 1,
    semantic: "open",
    win_probability: 20,
  },
  {
    id: "s2",
    pipeline_id: "pl",
    name: "Proposal",
    position: 2,
    semantic: "open",
    win_probability: 60,
  },
];

// Relative to the moment the story renders, so the mail chip says "10 d ago"
// on every day the canvas is opened rather than counting up from a fixed date.
function daysAgo(days: number): string {
  return new Date(Date.now() - days * 24 * 60 * 60 * 1000).toISOString();
}

const boardDeals = [
  {
    ...deal,
    id: "b1",
    name: "Fleet retrofit",
    company_id: "o1",
    expected_close_date: "2026-12-15",
    // The buyer wrote last, two days ago.
    last_email: { occurred_at: daysAgo(2), direction: "inbound" },
  },
  {
    ...deal,
    id: "b2",
    name: "Depot rollout",
    stage_id: "s2",
    amount_minor: 1_250_000,
    company_id: "o1",
    stalled: true,
    // We wrote last, and nobody answered in ten days: the stall, on the chip.
    last_email: { occurred_at: daysAgo(10), direction: "outbound" },
  },
  // The reader may not read this one's company: the wire sends no id and names
  // the field, so the card carries the mask rather than an empty slot.
  {
    ...deal,
    id: "b3",
    name: "Northgate framework",
    company_id: null,
    masked_fields: ["company_id"],
  },
];

const sales = {
  id: "pl",
  name: "Sales",
  is_default: true,
  position: 0,
  stages: boardStages,
};

// A stage belongs to one pipeline, so Renewals has its own, as the server sends.
const renewals = {
  id: "pl2",
  name: "Renewals",
  is_default: false,
  position: 1,
  stages: boardStages.map((stage) => ({
    ...stage,
    id: `r-${stage.id}`,
    pipeline_id: "pl2",
  })),
};

function installBoardStub(
  pipelines: readonly (typeof sales)[] = [sales],
  answerDeals: () => Response = () =>
    jsonResponse({
      data: boardDeals,
      page: { next_cursor: null, has_more: false },
    }),
) {
  // A story before this one may have left the table in the address.
  window.location.hash = "#/deals";
  installFetchStub({
    "GET /pipelines": () =>
      jsonResponse({ data: pipelines, page: { next_cursor: null } }),
    "GET /deals": answerDeals,
    "POST /reports/deals-by-stage": () =>
      jsonResponse({
        report: "deals-by-stage",
        plan: {},
        columns: [],
        rows: [
          {
            stage_id: "s1",
            currency: "EUR",
            deals: 7,
            raw_minor: 700_000,
            weighted_minor: 140_000,
          },
          {
            stage_id: "s2",
            currency: "EUR",
            deals: 2,
            raw_minor: 250_000,
            weighted_minor: 150_000,
          },
        ],
      }),
    "GET /views": () =>
      jsonResponse({
        data: [
          {
            id: "v1",
            resource: "deals",
            name: "Slipping this quarter",
            query: { list: { sort: "", filters: { stalled: "true" } } },
            created_at: "2026-06-01T00:00:00Z",
            updated_at: "2026-06-01T00:00:00Z",
          },
        ],
        page: { next_cursor: null },
      }),
    "GET /companies": () =>
      jsonResponse({
        data: [{ id: "o1", display_name: "Acme GmbH" }],
        page: { next_cursor: null },
      }),
    "GET /records/references": () =>
      jsonResponse({
        data: [{ id: "o1", name: "Acme GmbH", archived: false, logo: null }],
      }),
    "GET /me": meRoute(WRITES_RECORDS),
  });
}

export const BoardInListSurface: Story = {
  render: () => {
    installBoardStub();
    return (
      <StoryProviders>
        <DealsScreen />
      </StoryProviders>
    );
  },
};

/** Every column's read failed: the board says so once, with no count. */
export const BoardFailed: Story = {
  render: () => {
    installBoardStub([sales], () =>
      jsonResponse({ status: 500, code: "internal" }, 500),
    );
    return (
      <StoryProviders>
        <DealsScreen />
      </StoryProviders>
    );
  },
};

/** A role that cannot read deals: the head verbs and one sentence. */
export const BoardWithheld: Story = {
  render: () => {
    installBoardStub([sales], () =>
      jsonResponse({ status: 403, code: "permission_denied" }, 403),
    );
    return (
      <StoryProviders>
        <DealsScreen />
      </StoryProviders>
    );
  },
};

/** No deal yet: the empty sentence carries the create verb. */
export const BoardNoneYet: Story = {
  render: () => {
    installBoardStub([sales], () =>
      jsonResponse({ data: [], page: { next_cursor: null, has_more: false } }),
    );
    return (
      <StoryProviders>
        <DealsScreen />
      </StoryProviders>
    );
  },
};

/** A link to a stage this pipeline does not hold: named, with no chip. */
export const BoardStaleStage: Story = {
  render: () => {
    installBoardStub();
    window.location.hash = "#/deals?stage_id=gone";
    return (
      <StoryProviders>
        <DealsScreen />
      </StoryProviders>
    );
  },
};

/** `#/deals/new`: the board with its create form open, as `C` opens it. */
export const CreateFormOpen: Story = {
  render: () => {
    installBoardStub();
    return (
      <StoryProviders>
        <DealsScreen startCreating />
      </StoryProviders>
    );
  },
};

// The same deals as rows: the mail chip is a column here, so a reader who
// switches views reads the same fact off the same field.
export const TableInListSurface: Story = {
  render: () => {
    installBoardStub();
    window.location.hash = "#/deals?view=table";
    return (
      <StoryProviders>
        <DealsScreen />
      </StoryProviders>
    );
  },
};

// At 390px line one ends in the amount; under it the company, the stage and
// the close day. A withheld company stays withheld; a missing close day goes.
export const TablePhone: Story = {
  ...TableInListSurface,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // state: the rows arrive from the stubbed read
    await within(canvasElement).findAllByText("Acme GmbH");
  },
};

// Narrowed by the commercial dials, as a saved view restores them. Each stands
// as its own row in the filter bar, named rather than shown as its stored value.
export const TableNarrowedByCloseDateAndCountry: Story = {
  render: () => {
    installBoardStub();
    window.location.hash =
      "#/deals?view=table&close_day=this_quarter&country=DE";
    return (
      <StoryProviders>
        <DealsScreen />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the rows arrive from the stubbed read
    await within(canvasElement).findAllByText("Acme GmbH");
  },
};

function boardWithTwoPipelines() {
  installBoardStub([sales, renewals]);
  return (
    <StoryProviders>
      <DealsScreen />
    </StoryProviders>
  );
}

// The surface fades in from nothing, so the count is waited for, not read once.
// It is the stage report's 7 + 2, not the cards drawn.
async function expectCountLine(canvasElement: HTMLElement) {
  await within(canvasElement).findByText("9 deals in Sales");
}

// View opened over the board: the pipeline it counts, which the count line
// names too. Board or Table heads the panel on a phone and the toolbar wider.
async function boardPanelOpen({
  canvasElement,
}: Readonly<{ canvasElement: HTMLElement }>) {
  // state: the View panel opens on a press once the board has counted
  await expectCountLine(canvasElement);
  await playOpenView(canvasElement);
}

export const BoardViewPanel: Story = {
  render: boardWithTwoPipelines,
  play: boardPanelOpen,
};

// A phone opens on the table, so the board is asked for by the address.
export const BoardViewPanelPhone: Story = {
  tags: ["uat-phone"],
  render: () => {
    installBoardStub([sales, renewals]);
    window.location.hash = "#/deals?view=board";
    return (
      <StoryProviders>
        <DealsScreen />
      </StoryProviders>
    );
  },
  play: boardPanelOpen,
};

// The toolbar's pipeline button: every pipeline, the one counted marked.
export const PipelineStep: Story = {
  render: boardWithTwoPipelines,
  play: async ({ canvasElement }) => {
    // state: the pipeline panel opens on a press once the board has counted
    await expectCountLine(canvasElement);
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: "Pipeline: Sales" }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("group", {
      name: "Pipeline",
    });
  },
};

// One pipeline is no choice: View offers no Pipeline row, and the count line
// still names the pipeline.
export const OnePipelineViewPanel: Story = {
  render: () => {
    installBoardStub();
    return (
      <StoryProviders>
        <DealsScreen />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the View panel opens on a press once the board has counted
    await expectCountLine(canvasElement);
    await playOpenView(canvasElement);
  },
};

const PICKER_PIPELINES: Pipeline[] = [
  { id: "pl", name: "Sales", is_default: true, position: 0, stages: [] },
  { id: "pl2", name: "Renewals", is_default: false, position: 1, stages: [] },
];

// The pipeline button by itself, its panel open on the pipeline it names.
export const PipelineButtonOpen: Story = {
  render: () => (
    <StoryProviders>
      <PipelinePicker
        pipelines={PICKER_PIPELINES}
        pipelineId="pl"
        onPick={() => undefined}
      />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the panel opens on a press
    await userEvent.click(
      within(canvasElement).getByRole("button", { name: "Pipeline: Sales" }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("radio", {
      name: "Renewals",
    });
  },
};
