/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { takesPress } from "../../design-system/pressable";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealScreen } from "./deals";

// WHY THE DEAL'S STAGE LADDER REFUSES, on the reader's screen.
//
// It was the one refused control on the deal page that said nothing: every rung
// disabled, none of them naming a reason. A reader could not tell "you may not
// change this deal" from a page that failed to load, and a screen reader —
// which cannot focus a disabled button and is told nothing by a `title` —
// heard a disabled button and no more. Every other refused control on the same
// page already carried its sentence.
//
// Three causes reach the ladder as one `advanceRefused`, and they do not share
// an answer, so each is asked here for the sentence it actually gives.

type Deal = components["schemas"]["Deal"];

const STAGES = [
  {
    id: "s1",
    pipeline_id: "p1",
    name: "Qualify",
    position: 1,
    semantic: "open",
  },
  {
    id: "s2",
    pipeline_id: "p1",
    name: "Proposal",
    position: 2,
    semantic: "open",
  },
  { id: "s3", pipeline_id: "p1", name: "Won", position: 3, semantic: "won" },
];

const RETIRED = {
  id: "p2",
  name: "Partner sales",
  is_default: false,
  position: 1,
  archived_at: "2026-07-01T00:00:00Z",
  stages: [
    {
      id: "r1",
      pipeline_id: "p2",
      name: "Intro",
      position: 1,
      semantic: "open",
    },
    {
      id: "r2",
      pipeline_id: "p2",
      name: "Pilot",
      position: 2,
      semantic: "open",
    },
  ],
};

function deal(over: Partial<Deal> = {}): Deal {
  return {
    id: "d1",
    name: "Fleet retrofit",
    status: "open",
    writable: true,
    version: 4,
    pipeline_id: "p1",
    stage_id: "s1",
    currency: "EUR",
    source: "manual",
    captured_by: "human:u",
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    ...over,
  } as Deal;
}

function mount(current: Deal) {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read", "update"] }, { seat: "full" }),
    "GET /deals/d1": () => jsonResponse(current),
    "GET /pipelines": (_body, url) =>
      jsonResponse({
        data: [
          {
            id: "p1",
            name: "Sales",
            is_default: true,
            position: 0,
            stages: STAGES,
          },
          ...(url.searchParams.get("include_archived") === "true"
            ? [RETIRED]
            : []),
        ],
        page: { next_cursor: null },
      }),
  });
  return render(
    <StoryProviders>
      <DealScreen id="d1" />
    </StoryProviders>,
  );
}

// The ladder opens from the stage chip in the deal's head.
async function openLadder(current = "Qualify") {
  fireEvent.click(
    await screen.findByRole("button", { name: `Stage: ${current}` }),
  );
}

// The step a reader would press: never the current stage, which is a marker.
async function proposalStep(current?: string) {
  await openLadder(current);
  return screen.findByRole("button", { name: "Proposal" });
}

function reasonOf(step: HTMLElement): string | undefined {
  // FROM THE CONTROL, which is the whole point: a sentence the control does not
  // point at reaches no screen reader.
  return (
    document.getElementById(step.getAttribute("aria-describedby") ?? "")
      ?.textContent ?? undefined
  );
}

beforeEach(() => localStorage.setItem("margince.workspaceSlug", "acme"));
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// The page already prints this sentence in its header band, so the rungs point
// at THAT one rather than drawing a second copy under each of themselves.
it("names the page's own sentence on an archived deal", async () => {
  mount(deal({ archived_at: "2026-07-01T00:00:00Z" }));

  const step = await proposalStep();
  expect(step.getAttribute("aria-disabled")).toBe("true");
  const reason = reasonOf(step);
  expect(reason).toBeTruthy();
  // The SAME element the page's band draws, not a copy of its words: a second
  // copy would drift, and a ladder of five rungs would print it five times. The
  // focused rung's tip is that one's echo.
  expect(
    screen.getAllByText(reason ?? "", { ignore: "[role=tooltip]" }),
  ).toHaveLength(1);
});

// The server refuses every move to a reader who may not write the deal, so
// the ladder reads where the deal stands and offers none.
it("draws a colleague's deal as stage names, with no move and no way out", async () => {
  mount(deal({ owner_id: "u-else", writable: false }));

  await openLadder();
  expect(await screen.findByText("Proposal")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Proposal" })).toBeNull();
  expect(screen.queryByText("Won")).toBeNull();
});

// Nothing on the page says this one, so the ladder draws it — once, under the
// ladder, with every rung naming it. It points at the door that DOES take the
// move, which is what makes a refusal usable rather than merely honest.
it("draws its own sentence on a closed deal, and points at the way back", async () => {
  mount(
    deal({ status: "won", stage_id: "s3", closed_at: "2026-07-01T00:00:00Z" }),
  );

  const step = await proposalStep("Won");
  expect(step.getAttribute("aria-disabled")).toBe("true");
  expect(reasonOf(step)).toBe(englishCopy["deal.closedTakesNoStage"]);
});

// And a live deal this caller may move says nothing at all. Without this the
// cases above are satisfied by a ladder that refuses everybody, and the
// sentence would be drawn over a reader who has nothing to be told.
it("offers the move, unexplained, on a live deal the viewer may change", async () => {
  mount(deal());

  const step = await proposalStep();
  expect(takesPress(step)).toBe(true);
  expect(step.getAttribute("aria-describedby")).toBeNull();
  expect(screen.queryByText(/This deal is closed/)).toBeNull();
});

// A retired pipeline keeps its deals. The page draws that pipeline's own
// stages, so the deal's stage is named, and offers no move to any of them.
it("draws a deal on a retired pipeline with its own stages and no move", async () => {
  mount(deal({ pipeline_id: "p2", stage_id: "r1" }));

  await openLadder("Intro");
  const pilot = await screen.findByRole("button", { name: "Pilot" });
  expect(pilot.getAttribute("aria-disabled")).toBe("true");
  expect(reasonOf(pilot)).toBe(englishCopy["deal.pipelineRetired"]);
  expect(screen.queryByText("Proposal")).toBeNull();
});
