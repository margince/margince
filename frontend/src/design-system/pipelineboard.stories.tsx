// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useLayoutEffect, useRef } from "react";
import { expect, within } from "storybook/test";
import { lastEmailAgo } from "../testing/dealmail";
import { AnsweredSearch } from "./answeredsearch";
import { Button, SegmentedControl } from "./atoms";
import { ColumnHead, StageChance } from "./boardcolumnhead";
import { ListSurface } from "./listsurface";
import {
  type BoardColumn,
  type BoardDeal,
  type BoardMoneyColumn,
  type BoardRecord,
  PipelineBoard,
} from "./pipelineboard";
import { Select } from "./select";

const meta: Meta<typeof PipelineBoard> = {
  title: "Components/Text and data display/Pipeline board",
  component: PipelineBoard,
};
export default meta;

type Story = StoryObj<typeof PipelineBoard>;

const DAY_MS = 24 * 60 * 60 * 1000;

function boardDeal(
  id: string,
  name: string,
  valueMinor: number | null,
  ageDays: number,
  extra?: Partial<BoardDeal>,
): BoardDeal {
  return {
    id,
    name,
    company: "Acme GmbH",
    companyId: "o-1",
    valueMinor,
    currency: "EUR",
    idleSince: new Date(
      Date.parse("2026-09-15T12:00:00Z") - ageDays * DAY_MS,
    ).toISOString(),
    measuredAt: Date.parse("2026-09-15T12:00:00Z"),
    ...extra,
  };
}

// Proposal holds no deals: the honest empty column between a lead qualifying
// and the next one reaching it.
const boardColumns: BoardMoneyColumn[] = [
  {
    stage: "discovery",
    label: "Discovery",
    probabilityPct: 10,
    rawMinor: 45_000,
    weightedMinor: 4_500,
    currency: "EUR",
    deals: [
      boardDeal("d1", "Contoso renewal", 12_000, 3, {
        probabilityPct: 10,
        singleThreaded: true,
        closeDate: "2026-10-14",
        owner: { id: "u-1", name: "Ada Lindqvist" },
        lastEmail: lastEmailAgo(2 * DAY_MS, "inbound"),
        mainContact: { name: "Lena Vogt", role: "economic_buyer", others: 0 },
      }),
      // A close date the nightly run set and nobody confirmed: marked, not
      // hidden.
      boardDeal("d2", "Fabrikam expansion", 33_000, 9, {
        probabilityPct: 25,
        probabilityReason:
          "Ada Lindqvist set this by hand. Without it, the stage Discovery gives 10%.",
        stalled: true,
        closeDate: "2026-09-30",
        closeDateProvisional: true,
        lastEmail: lastEmailAgo(10 * DAY_MS, "outbound"),
        mainContact: { name: "Jonas Meyer", role: "champion", others: 2 },
      }),
    ],
  },
  {
    stage: "qualified",
    label: "Qualified",
    probabilityPct: 30,
    rawMinor: 28_000,
    weightedMinor: 8_400,
    currency: "EUR",
    deals: [
      boardDeal("d3", "Globex onboarding", 28_000, 14, {
        probabilityPct: 30,
        owner: { id: "u-2", name: "Tim Rasche" },
        mainContact: { name: "Aylin Demir", role: null, others: 1 },
      }),
    ],
  },
  {
    stage: "proposal",
    label: "Proposal",
    probabilityPct: 60,
    rawMinor: 0,
    weightedMinor: 0,
    currency: "EUR",
    deals: [],
  },
  {
    stage: "negotiation",
    label: "Negotiation",
    probabilityPct: 80,
    rawMinor: 54_000,
    weightedMinor: 43_200,
    currency: "EUR",
    deals: [
      boardDeal("d4", "Initech upgrade", 54_000, 21, {
        probabilityPct: 80,
        singleThreaded: true,
      }),
    ],
  },
  {
    stage: "won",
    label: "Closed Won",
    closed: "won",
    probabilityPct: 100,
    rawMinor: 61_000,
    weightedMinor: 61_000,
    currency: "EUR",
    deals: [boardDeal("d5", "Umbrella Corp", 61_000, 2)],
  },
];

// Inside the same ListSurface a record table renders into, so the header,
// count and tools row read as a table's would.
export const InSurface: Story = {
  render: () => (
    <ListSurface
      count="5 deals"
      search={{ value: "", onChange: () => undefined }}
      action={<Button>New deal</Button>}
      tools={
        <>
          <SegmentedControl
            options={["board", "table"] as const}
            value="board"
            onChange={() => undefined}
            labels={{ board: "Board", table: "Table" }}
          />
          <Select
            className="input"
            aria-label="Pipeline"
            value="sales"
            onChange={() => undefined}
            options={[
              { value: "sales", label: "Sales" },
              { value: "partner", label: "Partner" },
            ]}
          />
        </>
      }
      chips={[
        {
          key: "stage_id",
          label: "Stage",
          allLabel: "All stages",
          options: [
            { value: "discovery", label: "Discovery" },
            { value: "qualified", label: "Qualified" },
          ],
        },
        {
          key: "company_id",
          label: "Company",
          allLabel: "All companies",
          options: [{ value: "acme", label: "Acme GmbH" }],
        },
      ]}
    >
      <PipelineBoard
        columns={boardColumns}
        cardHref={(d) => `#/deals/${d.id}`}
        zone="Europe/Berlin"
      />
    </ListSurface>
  ),
};

// Every absent figure draws as the em dash: a zero is a figure the server never
// sent, and a guessed EUR cannot be told from a real one.
const absentMoneyColumns: BoardMoneyColumn[] = [
  {
    stage: "unpriced",
    label: "Unpriced",
    probabilityPct: 10,
    rawMinor: null,
    weightedMinor: null,
    currency: null,
    count: 3,
    deals: [
      boardDeal("a1", "Contoso pilot", null, 4, { currency: null }),
      boardDeal("a2", "Fabrikam trial", 9_000, 11, { currency: null }),
      boardDeal("a3", "Initech scoping", null, 26, {
        stalled: true,
        currency: "EUR",
      }),
    ],
  },
  {
    stage: "mixed",
    label: "Mixed currencies",
    probabilityPct: 40,
    rawMinor: 57_000,
    weightedMinor: 22_800,
    currency: "EUR",
    asOf: "2026-10-01",
    coverage: { partial: true, noValue: 0, noRate: 1, rateCurrencies: ["USD"] },
    count: 3,
    deals: [
      boardDeal("a4", "Globex EU", 28_000, 6),
      boardDeal("a5", "Globex US", 31_000, 8, { currency: "USD" }),
    ],
  },
  {
    // Withheld for the caller's reason, which the mixed-currency sentence
    // would misstate.
    stage: "withheld",
    label: "Total withheld",
    probabilityPct: 50,
    rawMinor: null,
    weightedMinor: null,
    currency: null,
    sumHidden: true,
    sumHiddenReason: "Loaded deals only. No total while a tag filter is on.",
    count: 2,
    deals: [
      boardDeal("a6", "Northwind renewal", 12_000, 3),
      boardDeal("a7", "Tailspin expansion", 45_000, 9),
    ],
  },
  {
    stage: "loading",
    label: "Totals in flight",
    probabilityPct: 60,
    rawMinor: null,
    weightedMinor: null,
    currency: null,
    deals: [boardDeal("a6", "Umbrella renewal", 54_000, 2)],
  },
];

export const WithAbsentMoney: Story = {
  render: () => (
    <PipelineBoard
      columns={absentMoneyColumns}
      cardHref={(d) => `#/deals/${d.id}`}
      zone="Europe/Berlin"
    />
  ),
};

// Top to bottom: a company the reader may see, one the payload withheld (the
// mask, never a monogram), and a deal linked to no company.
const withheldCompanyColumns: BoardMoneyColumn[] = [
  {
    stage: "discovery",
    label: "Discovery",
    probabilityPct: 10,
    rawMinor: 99_000,
    weightedMinor: 9_900,
    currency: "EUR",
    deals: [
      boardDeal("w1", "Contoso renewal", 12_000, 3),
      boardDeal("w2", "Fabrikam expansion", 33_000, 9, {
        company: "",
        companyWithheld: true,
      }),
      boardDeal("w3", "Inbound, unlinked", 54_000, 5, { company: "" }),
    ],
  },
];

export const WithWithheldCompany: Story = {
  render: () => (
    <PipelineBoard
      columns={withheldCompanyColumns}
      cardHref={(d) => `#/deals/${d.id}`}
      zone="Europe/Berlin"
    />
  ),
};

// The name truncates and the count beside it never does: the count is the
// figure a reader compares across the board. The head shows the whole name on
// hover and on focus.
const longStageColumns: BoardMoneyColumn[] = [
  {
    stage: "negotiation",
    label: "Contract negotiation & legal review",
    probabilityPct: 75,
    rawMinor: 412_000,
    weightedMinor: 309_000,
    currency: "EUR",
    deals: [
      boardDeal("l1", "Halbach Werke retrofit", 212_000, 4),
      boardDeal("l2", "Ostmann line upgrade", 200_000, 6),
    ],
  },
  {
    stage: "won",
    label: "Won",
    probabilityPct: 100,
    rawMinor: 96_000,
    weightedMinor: 96_000,
    currency: "EUR",
    deals: [boardDeal("l3", "Riverty rollout", 96_000, 2)],
  },
];

export const WithALongStageName: Story = {
  render: () => (
    <PipelineBoard
      columns={longStageColumns}
      cardHref={(d) => `#/deals/${d.id}`}
      zone="Europe/Berlin"
    />
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a stage name cut by its width shows whole in a tooltip on focus
    const head = canvasElement.querySelector<HTMLElement>(".board-col-head");
    if (!head) throw new Error("the board drew no stage head");
    head.focus();
    await expect(
      await within(document.body).findByRole("tooltip"),
    ).toHaveTextContent("Contract negotiation & legal review");
  },
};

// Three stages, so the fold at the pipeline's terminal end stays inside the
// captured frame, beside the open stages it hands its width to.
const foldedStageColumns: BoardMoneyColumn[] = [
  {
    stage: "negotiation",
    label: "Negotiation",
    probabilityPct: 80,
    rawMinor: 54_000,
    weightedMinor: 43_200,
    currency: "EUR",
    deals: [boardDeal("f1", "Initech upgrade", 54_000, 21)],
  },
  {
    stage: "won",
    label: "Closed Won",
    probabilityPct: 100,
    rawMinor: 61_000,
    weightedMinor: 61_000,
    currency: "EUR",
    deals: [boardDeal("f2", "Umbrella Corp", 61_000, 2)],
  },
  {
    // The count comes from the stage: a folded column draws no cards to count.
    stage: "lost",
    label: "Closed Lost",
    probabilityPct: 0,
    rawMinor: 18_000,
    weightedMinor: 0,
    currency: "EUR",
    count: 8,
    collapsed: true,
    deals: [],
  },
];

export const WithAFoldedStage: Story = {
  render: () => (
    <PipelineBoard
      columns={foldedStageColumns}
      cardHref={(d) => `#/deals/${d.id}`}
      zone="Europe/Berlin"
      onToggleColumn={() => undefined}
    />
  ),
};

// A plain board's one total is its count. Withheld, the head drops the figure
// and the column says why, folded or open.
const withheldCountColumns: BoardColumn<BoardRecord>[] = [
  {
    stage: "new",
    label: "New",
    count: 1,
    deals: [{ id: "p1", name: "Jonas Petersen" }],
  },
  {
    stage: "promoted",
    label: "Qualified",
    count: 0,
    sumHidden: true,
    sumHiddenReason: "No count while a score filter is on.",
    collapsed: true,
    deals: [],
  },
  {
    stage: "disqualified",
    label: "Disqualified",
    count: 0,
    sumHidden: true,
    sumHiddenReason: "No count while a score filter is on.",
    collapsed: false,
    deals: [{ id: "p2", name: "Petra Vogel" }],
  },
];

export const WithAWithheldCount: Story = {
  render: () => (
    <PipelineBoard
      variant="plain"
      columns={withheldCountColumns}
      renderCard={(record) => <span>{record.name}</span>}
      onToggleColumn={() => undefined}
    />
  ),
};

// A column still reading its cards, with no total yet. The head states no
// figure, since a zero would read as an empty stage.
export const WithACountNotYetKnown: Story = {
  render: () => (
    <PipelineBoard
      columns={[
        {
          stage: "discovery",
          label: "Discovery",
          probabilityPct: 10,
          rawMinor: null,
          weightedMinor: null,
          currency: null,
          count: null,
          deals: [],
        },
      ]}
      cardHref={(d) => `#/deals/${d.id}`}
      zone="Europe/Berlin"
    />
  ),
};

// A card passing under the head is the only thing that shows the band seals
// the column; at rest the two share one ground. The owner chip and company link
// are raised over the card's own link, so they are what would break through.
const passing: Partial<BoardDeal> = {
  owner: { id: "u-1", name: "Ada Lindqvist" },
  companyHref: "#/companies/o-1",
};
const scrollingStageColumns: BoardMoneyColumn[] = [
  {
    stage: "discovery",
    label: "Discovery",
    probabilityPct: 10,
    rawMinor: 197_000,
    weightedMinor: 19_700,
    currency: "EUR",
    deals: [
      boardDeal("s1", "Contoso renewal", 12_000, 3, passing),
      boardDeal("s2", "Fabrikam expansion", 33_000, 9, passing),
      boardDeal("s3", "Globex onboarding", 28_000, 14, passing),
      boardDeal("s4", "Initech upgrade", 54_000, 21, passing),
      boardDeal("s5", "Umbrella Corp", 61_000, 2, passing),
      boardDeal("s6", "Northwind pilot", 9_000, 6, passing),
    ],
  },
  {
    stage: "qualified",
    label: "Qualified",
    probabilityPct: 30,
    rawMinor: 28_000,
    weightedMinor: 8_400,
    currency: "EUR",
    deals: [boardDeal("s7", "Tailspin rollout", 28_000, 11)],
  },
];

// Short enough that six deals overflow; scrolled three cards deep, so one card
// sits halfway under the band.
const FRAME_H_PX = 440;
const SCROLLED_PAST_PX = 340;

function StageMidScroll() {
  const frame = useRef<HTMLDivElement>(null);

  // The board has no prop for a stage's offset, so the story scrolls it.
  useLayoutEffect(() => {
    const stage = frame.current?.querySelector(".board-col");
    if (!(stage instanceof HTMLElement)) {
      throw new Error(
        "this frame drew no stage, so there is nothing to scroll",
      );
    }
    stage.scrollTop = SCROLLED_PAST_PX;
    if (stage.scrollTop === 0) {
      throw new Error("the stage did not scroll: the frame left it unbounded");
    }
  }, []);

  return (
    <div ref={frame} style={{ display: "flex", height: FRAME_H_PX }}>
      <ListSurface count="7 deals" action={<Button>New deal</Button>}>
        <PipelineBoard
          columns={scrollingStageColumns}
          cardHref={(d) => `#/deals/${d.id}`}
          zone="Europe/Berlin"
        />
      </ListSurface>
    </div>
  );
}

export const WithAScrolledStage: Story = {
  render: () => <StageMidScroll />,
};

// A search whose only match sits in the last stage, in a frame too narrow to
// show it. The board says where the match is and scrolls that stage in.
const offScreenMatchColumns: BoardMoneyColumn[] = boardColumns.map(
  (column) => ({
    ...column,
    deals: column.stage === "won" ? column.deals : [],
  }),
);

export const SearchMatchesOffScreen: Story = {
  render: () => (
    <div style={{ inlineSize: 640 }}>
      <AnsweredSearch.Provider value="umbrella">
        <PipelineBoard
          columns={offScreenMatchColumns}
          cardHref={(d) => `#/deals/${d.id}`}
          zone="Europe/Berlin"
        />
      </AnsweredSearch.Provider>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, a match in a stage beyond the frame is named in the status hint
    const hint = await within(canvasElement).findByRole("status");
    await expect(hint.textContent).toContain("1 result in Closed Won");
  },
};

// The same search inside the list surface that hosts the board: the note keeps
// the stages' gutter instead of meeting the surface's edge.
export const SearchMatchesOffScreenInSurface: Story = {
  render: () => (
    <div style={{ inlineSize: 640 }}>
      <ListSurface count="1 deal">
        <AnsweredSearch.Provider value="umbrella">
          <PipelineBoard
            columns={offScreenMatchColumns}
            cardHref={(d) => `#/deals/${d.id}`}
            zone="Europe/Berlin"
          />
        </AnsweredSearch.Provider>
      </ListSurface>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the hint keeps the surface inset the board stage keeps
    const hint = await within(canvasElement).findByRole("status");
    const surface = canvasElement.querySelector(".lt");
    const stage = canvasElement.querySelector(".lt > .board");
    if (!surface || !stage) {
      throw new Error("the board drew outside a list surface");
    }
    const inset =
      hint.getBoundingClientRect().left - surface.getBoundingClientRect().left;
    const stageInset = Number.parseFloat(getComputedStyle(stage).paddingLeft);
    await expect(stageInset).toBeGreaterThan(0);
    await expect(Math.round(inset)).toBeGreaterThanOrEqual(
      Math.round(stageInset),
    );
  },
};

// `uat-phone` drives the capture gate to 390px, which Storybook's own viewport
// never reaches in a bare iframe; `fullscreen` keeps the 2rem frame off it.
export const AtPhoneWidth: Story = {
  ...InSurface,
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// A stage head alone: the name, the count and the stage's usual chance.
export const StageHeadAlone: Story = {
  render: () => (
    <div className="board" style={{ width: 300 }}>
      <div className="board-col">
        <ColumnHead label="Negotiation" fold={{}}>
          <span className="stage">Negotiation</span>
          <StageChance percent={60} />
        </ColumnHead>
      </div>
    </div>
  ),
};
