/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  type BoundFunctions,
  cleanup,
  type queries,
  render as rtlRender,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps, ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {
  BoardDeal,
  BoardMoneyColumn,
} from "../../design-system/pipelineboard";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  type WriteTo,
  WriteToProvider,
  type WriteToTarget,
} from "../../lib/writeto";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { DealPipelineBoard } from "./dealpipelineboard";
import { deal, stages as openThenWon, type Stage } from "./deals.testkit";

// What a card on the deals board offers without leaving the board, and that
// each verb opens what the deal page opens rather than a copy of it.

const openDeal: BoardDeal = {
  id: "d1",
  name: "Fleet retrofit",
  company: "",
  companyId: "",
  valueMinor: 4_800_000,
  currency: "EUR",
  idleSince: "2026-09-15T12:00:00Z",
  measuredAt: Date.parse("2026-09-15T12:00:00Z"),
  mainContact: { name: "Mia Brandt", role: "champion", others: 0 },
};
const archivedDeal: BoardDeal = {
  ...openDeal,
  id: "d2",
  name: "Old retrofit",
  archived: true,
};

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// The grants the verbs wait on, and nothing else: every other read the
// summary drawer makes answers 404, which its own panels already state.
function stubGrants(allow: GrantSpec) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const req =
        input instanceof Request ? input : new Request(String(input), init);
      if (req.url.endsWith("/v1/me")) {
        return jsonResponse(meFixture({ allow }));
      }
      return jsonResponse({ title: "Not found", status: 404 }, 404);
    }),
  );
}

beforeEach(() => {
  stubGrants({ activity: ["create"] });
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type BoardMenu = ComponentProps<typeof DealPipelineBoard>["menu"];

function stageColumn(stage: string, deals: BoardDeal[]): BoardMoneyColumn {
  return {
    stage,
    label: stage === "s1" ? "Proposal" : "Negotiation",
    probabilityPct: 40,
    rawMinor: 4_800_000,
    weightedMinor: 1_920_000,
    currency: "EUR",
    deals,
  };
}

function boardTree(
  client: QueryClient,
  columns: BoardMoneyColumn[],
  writeTo: WriteTo | null,
  menu?: BoardMenu,
): ReactNode {
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <WriteToProvider writeTo={writeTo}>
          <DealPipelineBoard
            columns={columns}
            cardHref={(deal) => `#/deals/${deal.id}`}
            zone="Europe/Berlin"
            menu={menu}
          />
        </WriteToProvider>
      </LocaleProvider>
    </QueryClientProvider>
  );
}

function newClient() {
  return new QueryClient({ defaultOptions: { queries: { retry: false } } });
}

function renderBoard(
  deals: BoardDeal[],
  writeTo: WriteTo | null,
  menu?: BoardMenu,
) {
  return rtlRender(
    boardTree(newClient(), [stageColumn("s1", deals)], writeTo, menu),
  );
}

function card(container: HTMLElement, dealId: string): HTMLElement {
  const found = container.querySelector<HTMLElement>(`[data-deal="${dealId}"]`);
  if (!found) {
    throw new Error(`no card for deal ${dealId}`);
  }
  return found;
}

// The summary and the task are items of each card's "…" menu.
async function pressItem(dealName: string, item: string) {
  const user = userEvent.setup();
  const trigger = screen.getByRole("button", {
    name: `More actions for ${dealName}`,
  });
  await user.click(trigger);
  const panel = document.getElementById(
    trigger.getAttribute("aria-controls") ?? "",
  );
  if (!panel) throw new Error(`no menu for ${dealName}`);
  await user.click(await within(panel).findByRole("button", { name: item }));
}

function menuOver(...records: Parameters<typeof deal>[0][]) {
  return {
    deals: records.map((fields) => deal(fields)),
    stages: openThenWon,
    onAdvance: () => Promise.resolve(false),
  };
}

describe("DealPipelineBoard", () => {
  it("opens a deal's summary beside the board, with the way into the deal", async () => {
    renderBoard([openDeal], null, menuOver({}));
    await pressItem("Fleet retrofit", englishCopy["deal.card.summaryItem"]);
    const drawer = await screen.findByRole("dialog", {
      name: "Fleet retrofit",
    });
    expect(
      within(drawer)
        .getByRole("link", { name: "Open deal" })
        .getAttribute("href"),
    ).toBe("/#/deals/d1");
  });

  it("writes to the deal through the shell's one composer", async () => {
    const user = userEvent.setup();
    const asked: WriteToTarget[] = [];
    renderBoard([openDeal], (target) => {
      asked.push(target);
    });
    await user.click(
      screen.getByRole("button", { name: "Write email: Fleet retrofit" }),
    );
    expect(asked).toEqual([{ entityType: "deal", entityId: "d1" }]);
  });

  // No mailbox the product can send from means no composer to open, and a
  // verb that opened onto a refusal would be a press that does nothing.
  it("offers no mail verb to a reader with no mailbox", () => {
    renderBoard([openDeal], null);
    expect(screen.queryByRole("button", { name: /^Write email/ })).toBeNull();
  });

  it("files a task in the deal page's own task drawer once the grant is known", async () => {
    renderBoard([openDeal], null, menuOver({}));
    await pressItem("Fleet retrofit", "Add task");
    expect(
      await screen.findByRole("dialog", { name: "Add task" }),
    ).toBeTruthy();
  });

  // An archived deal takes no new mail and no new work.
  it("offers an archived deal no verb that writes to it", () => {
    const { container } = renderBoard([openDeal, archivedDeal], () => {});
    expect(
      within(card(container, "d1")).getByRole("button", {
        name: /^Write email/,
      }),
    ).toBeTruthy();
    expect(
      within(card(container, "d2")).queryByRole("button", {
        name: /^Write email/,
      }),
    ).toBeNull();
  });

  describe("card menu", () => {
    const lost: Stage = {
      id: "s4",
      pipeline_id: "pl",
      name: "Lost",
      position: 4,
      semantic: "lost",
      win_probability: 0,
    };
    const pipeline = [...openThenWon, lost];
    const onAdvance = vi.fn(() => Promise.resolve(false));
    afterEach(() => onAdvance.mockClear());
    beforeEach(() => {
      stubGrants({ activity: ["create"], deal: ["read", "update", "delete"] });
    });

    // The panel, once the row `ready` names has drawn. The moves wait on the
    // grants, and a seat that may not write the deal sees Copy link alone.
    async function openMenu(
      name: string,
      ready: string = englishCopy["deals.bulkStage"],
    ) {
      const user = userEvent.setup();
      const trigger = screen.getByRole("button", {
        name: `More actions for ${name}`,
      });
      await user.click(trigger);
      const panel = document.getElementById(
        trigger.getAttribute("aria-controls") ?? "",
      );
      if (!panel) throw new Error(`no menu for ${name}`);
      await within(panel).findByRole("button", { name: ready });
      return { user, panel: within(panel) };
    }
    const itemNames = (panel: BoundFunctions<typeof queries>) =>
      panel.getAllByRole("button").map((item) => item.textContent);

    it("offers an open deal its moves, then the card's verbs and the record's", async () => {
      renderBoard([openDeal], null, {
        deals: [deal({ archivable: true })],
        stages: pipeline,
        onAdvance,
      });
      const { panel } = await openMenu("Fleet retrofit");
      expect(itemNames(panel)).toEqual([
        "Move to Proposal",
        englishCopy["deals.bulkStage"],
        "Mark won",
        "Mark lost",
        englishCopy["deal.card.changeCloseDate"],
        englishCopy["ownerPick.change"],
        englishCopy["deal.card.summaryItem"],
        "Add task",
        "Copy link",
        englishCopy["deal.archive"],
      ]);
    });

    it("hands the next stage to the board's one advance", async () => {
      renderBoard([openDeal], null, {
        deals: [deal({})],
        stages: pipeline,
        onAdvance,
      });
      const { user, panel } = await openMenu("Fleet retrofit");
      await user.click(panel.getByRole("button", { name: "Move to Proposal" }));
      expect(onAdvance).toHaveBeenCalledWith("d1", "s2");
    });

    // The column reads land one by one, so the card leaves its old column
    // before it shows in the new one. Focus waits for it while a read runs.
    it("moves focus to the card in its new column once the column reads finish", async () => {
      const client = newClient();
      const moving = {
        deals: [deal({})],
        stages: pipeline,
        onAdvance: () => Promise.resolve(true),
      };
      const { rerender } = rtlRender(
        boardTree(
          client,
          [stageColumn("s1", [openDeal]), stageColumn("s2", [])],
          null,
          { ...moving, reading: false },
        ),
      );
      const { user, panel } = await openMenu("Fleet retrofit");
      await user.click(panel.getByRole("button", { name: "Move to Proposal" }));
      rerender(
        boardTree(
          client,
          [stageColumn("s1", []), stageColumn("s2", [])],
          null,
          { ...moving, reading: true },
        ),
      );
      expect(document.activeElement).toBe(document.body);
      rerender(
        boardTree(
          client,
          [stageColumn("s1", []), stageColumn("s2", [openDeal])],
          null,
          { ...moving, reading: false },
        ),
      );
      expect(document.activeElement).toBe(
        screen.getByRole("link", { name: "Fleet retrofit" }),
      );
    });

    it("hands a stage picked from the list to the board's one advance", async () => {
      renderBoard([openDeal], null, {
        deals: [deal({})],
        stages: pipeline,
        onAdvance,
      });
      const { user, panel } = await openMenu("Fleet retrofit");
      await user.click(
        panel.getByRole("button", { name: englishCopy["deals.bulkStage"] }),
      );
      await user.click(await screen.findByRole("option", { name: "Won" }));
      expect(onAdvance).toHaveBeenCalledWith("d1", "s3");
    });

    // The deal page refuses to move a closed deal and offers Reopen; the card
    // points there.
    it("refuses a closed deal's moves and says where it is reopened", async () => {
      renderBoard([openDeal], null, {
        deals: [deal({ status: "won", stage_id: "s3" })],
        stages: pipeline,
        onAdvance,
      });
      const { panel } = await openMenu("Fleet retrofit");
      const reason = "This deal is closed. Reopen it on its page to move it.";
      expect(panel.getByText(reason)).toBeTruthy();
      for (const name of ["Move to stage", "Mark lost"]) {
        const item = panel.getByRole("button", { name });
        expect(item.getAttribute("aria-disabled")).toBe("true");
        expect(item.getAttribute("aria-describedby")).toBe(
          panel.getByText(reason).id,
        );
      }
      expect(panel.queryByRole("button", { name: "Mark won" })).toBeNull();
    });

    it("offers an archived deal its summary and its link alone", async () => {
      const user = userEvent.setup();
      renderBoard([archivedDeal], null, {
        deals: [deal({ id: "d2", archived_at: "2026-09-01T00:00:00Z" })],
        stages: pipeline,
        onAdvance,
      });
      const trigger = screen.getByRole("button", {
        name: "More actions for Old retrofit",
      });
      await user.click(trigger);
      const panel = within(
        document.getElementById(trigger.getAttribute("aria-controls") ?? "") ??
          document.body,
      );
      expect(itemNames(panel)).toEqual([
        englishCopy["deal.card.summaryItem"],
        "Copy link",
      ]);
    });

    // The deal page's rule: a seat that may not change the deal is offered
    // none of its writes, even where the row itself is archivable.
    it("offers no move and no archive to a seat that may not change the deal", async () => {
      renderBoard([openDeal], null, {
        deals: [deal({ writable: false, archivable: true })],
        stages: pipeline,
        onAdvance,
      });
      const { panel } = await openMenu("Fleet retrofit", "Copy link");
      expect(itemNames(panel)).toEqual([
        englishCopy["deal.card.summaryItem"],
        "Add task",
        "Copy link",
      ]);
    });

    // One item per destination: the close says more than the bare move.
    it("offers the next stage as its close when it is the won stage", async () => {
      renderBoard([openDeal], null, {
        deals: [deal({ stage_id: "s2" })],
        stages: pipeline,
        onAdvance,
      });
      const { panel } = await openMenu("Fleet retrofit");
      expect(panel.queryByRole("button", { name: "Move to Won" })).toBeNull();
      expect(itemNames(panel).slice(0, 3)).toEqual([
        englishCopy["deals.bulkStage"],
        "Mark won",
        "Mark lost",
      ]);
    });

    // With two won stages, no one stage is what "won" means.
    it("offers Mark won only where one stage means won", async () => {
      const secondWin: Stage = {
        id: "s5",
        pipeline_id: "pl",
        name: "Won with partner",
        position: 5,
        semantic: "won",
        win_probability: 100,
      };
      renderBoard([openDeal], null, {
        deals: [deal({})],
        stages: [...pipeline, secondWin],
        onAdvance,
      });
      const { panel } = await openMenu("Fleet retrofit");
      expect(panel.queryByRole("button", { name: "Mark won" })).toBeNull();
      expect(panel.getByRole("button", { name: "Mark lost" })).toBeTruthy();
    });
  });

  // The drawer's set-aside speaks as the deal page's does: the loaded deal's
  // own `writable` decides whether it hides the move for the reader alone.
  describe("summary set-aside", () => {
    const REASON = "Nobody has been contacted yet. Open with the champion.";
    // The step's title is the reason's last sentence: what to do.
    const MOVE = "Open with the champion.";
    beforeEach(() => {
      vi.stubGlobal(
        "fetch",
        vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
          const req =
            input instanceof Request ? input : new Request(String(input), init);
          if (req.url.endsWith("/v1/me")) {
            return jsonResponse(meFixture({ allow: { deal: ["update"] } }));
          }
          if (req.url.includes("/v1/deals/d1/status")) {
            return jsonResponse({
              deal_id: "d1",
              story: { sentences: [] },
              generated_at: "2026-08-24T00:00:00Z",
              generated_by: "deterministic",
              next: {
                action: "draft_email",
                reason: REASON,
                reason_by: "deterministic",
                evidence: [],
                fingerprint: "a".repeat(64),
              },
            });
          }
          return jsonResponse({ title: "Not found", status: 404 }, 404);
        }),
      );
    });

    async function openSummary(writable: boolean) {
      renderBoard([openDeal], null, {
        deals: [deal({ writable })],
        stages: openThenWon,
        onAdvance: () => Promise.resolve(false),
      });
      await pressItem("Fleet retrofit", englishCopy["deal.card.summaryItem"]);
      const drawer = await screen.findByRole("dialog", {
        name: "Fleet retrofit",
      });
      await within(drawer).findByText(MOVE);
      return within(drawer);
    }

    it("tells a reader who may not change the deal that it hides the move for them", async () => {
      const drawer = await openSummary(false);
      expect(
        await drawer.findByRole("button", {
          name: englishCopy["record.setAside.forMe"],
        }),
      ).toBeTruthy();
      expect(
        drawer.queryByRole("button", {
          name: englishCopy["record.setAside.verb"],
        }),
      ).toBeNull();
    });

    it("offers the deal's writer the plain set-aside", async () => {
      const drawer = await openSummary(true);
      expect(
        await drawer.findByRole("button", {
          name: englishCopy["record.setAside.verb"],
        }),
      ).toBeTruthy();
    });
  });
});
