/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { focusManager } from "@tanstack/react-query";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import type { StageColumnRead } from "./dealboard.queries";
import { DealsScreen } from "./deals";
import { StageColumnFoot } from "./deals.board";
import {
  backendWith,
  deal,
  jsonResponse,
  render,
  stubBackend,
} from "./deals.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
  localStorage.clear();
});

const twoDeals = [
  deal({ id: "a", name: "Fleet one", stage_id: "s1" }),
  deal({ id: "b", name: "Fleet two", stage_id: "s2" }),
];

const reportRows = [
  { stage_id: "s1", deals: 250 },
  { stage_id: "s2", deals: 10 },
];

// The surface's own count, not a column's spoken one.
const headCount = (text: string) =>
  screen.queryAllByText(text).filter((node) => !node.closest("[data-stage]"));

const column = (stageId: string) => {
  const node = document.querySelector<HTMLElement>(`[data-stage="${stageId}"]`);
  if (!node) throw new Error(`the board drew no ${stageId} column`);
  return node;
};

describe("the deals board's counts", () => {
  it.each([
    { name: "report in play", hash: "#/deals", head: "260 deals in Sales" },
    {
      name: "totals withheld",
      hash: "#/deals?q=fleet",
      head: "2 deals in Sales",
    },
    {
      name: "totals refused",
      hash: "#/deals",
      head: "2 deals in Sales",
      stageTotalsStatus: 403,
    },
  ])(
    "states the board's head count with the $name",
    async ({ hash, head, stageTotalsStatus }) => {
      window.location.hash = hash;
      vi.stubGlobal(
        "fetch",
        stubBackend(twoDeals, {
          stageTotalsRows: reportRows,
          stageTotalsStatus,
        }),
      );
      render(<DealsScreen />);

      expect(await screen.findByText("Fleet two")).toBeTruthy();
      await waitFor(() => expect(headCount(head)).toHaveLength(1));
    },
  );

  it("states no count while the pipelines fail", async () => {
    vi.stubGlobal(
      "fetch",
      backendWith(stubBackend(twoDeals), (url) =>
        url.pathname.endsWith("/pipelines")
          ? Promise.resolve(jsonResponse({ code: "internal" }, 500))
          : undefined,
      ),
    );
    render(<DealsScreen />);

    expect(await screen.findByText(englishCopy["common.error"])).toBeTruthy();
    expect(screen.queryByText(/^\d+ deals?\b/)).toBeNull();
  });

  // Counted from the cards first and the report after, the head would jump.
  it("waits for the stage report before it states the head count", async () => {
    let answerReport = () => {};
    const report = new Promise<void>((resolve) => {
      answerReport = resolve;
    });
    const base = stubBackend(twoDeals, { stageTotalsRows: reportRows });
    vi.stubGlobal(
      "fetch",
      backendWith(base, (url, method) =>
        method === "POST" && url.pathname.includes("/reports/")
          ? report.then(() => undefined)
          : undefined,
      ),
    );
    render(<DealsScreen />);

    expect(await screen.findByText("Fleet two")).toBeTruthy();
    expect(headCount("2 deals in Sales")).toEqual([]);
    answerReport();

    await waitFor(() =>
      expect(headCount("260 deals in Sales")).toHaveLength(1),
    );
  });

  it("says the head counts only the loaded cards while a column has more", async () => {
    window.location.hash = "#/deals?q=fleet";
    vi.stubGlobal(
      "fetch",
      stubBackend(twoDeals, {
        nextPage: [deal({ id: "c", name: "Fleet three", stage_id: "s1" })],
      }),
    );
    render(<DealsScreen />);

    expect(
      await screen.findByText("1-2 of 2 loaded in Sales"),
    ).toBeInTheDocument();
  });

  // A zero over a column still reading would say the stage is empty.
  it("states no count over a column whose first read has not answered", async () => {
    vi.stubGlobal(
      "fetch",
      backendWith(stubBackend(twoDeals), (url) =>
        url.searchParams.get("stage_id") === "s3"
          ? new Promise<Response>(() => {})
          : undefined,
      ),
    );
    render(<DealsScreen />);

    expect(await screen.findByText("Fleet two")).toBeTruthy();
    expect(
      column("s3").querySelector(".board-col-count:not([hidden])"),
    ).toBeNull();
    expect(
      within(column("s3")).queryByText("0 deals", { ignore: "[hidden]" }),
    ).toBeNull();
    expect(within(column("s1")).getByText("1 deal")).toBeTruthy();
  });

  // The report counts every stage, so a column still reading holds nothing up.
  it("states the head count from the report while a column still reads", async () => {
    vi.stubGlobal(
      "fetch",
      backendWith(
        stubBackend(twoDeals, { stageTotalsRows: reportRows }),
        (url) =>
          url.searchParams.get("stage_id") === "s3"
            ? new Promise<Response>(() => {})
            : undefined,
      ),
    );
    render(<DealsScreen />);

    await waitFor(() =>
      expect(headCount("260 deals in Sales")).toHaveLength(1),
    );
  });

  it("states no count over a column whose first read failed", async () => {
    vi.stubGlobal(
      "fetch",
      backendWith(stubBackend(twoDeals), (url) =>
        url.searchParams.get("stage_id") === "s3"
          ? Promise.resolve(jsonResponse({ code: "internal" }, 500))
          : undefined,
      ),
    );
    render(<DealsScreen />);

    expect(await screen.findByText("Fleet two")).toBeTruthy();
    expect(await within(column("s3")).findByRole("alert")).toBeTruthy();
    expect(
      column("s3").querySelector(".board-col-count:not([hidden])"),
    ).toBeNull();
  });

  // A failed column adds nothing to the sum, so the sum is not the whole board.
  it("says the head counts only the loaded cards while a column's read failed", async () => {
    window.location.hash = "#/deals?q=fleet";
    vi.stubGlobal(
      "fetch",
      backendWith(stubBackend(twoDeals), (url) =>
        url.searchParams.get("stage_id") === "s3"
          ? Promise.resolve(jsonResponse({ code: "internal" }, 500))
          : undefined,
      ),
    );
    render(<DealsScreen />);

    expect(
      await screen.findByText("1-2 of 2 loaded in Sales"),
    ).toBeInTheDocument();
  });

  // The cards a failed re-read left may no longer be all the column holds.
  it("says the head counts only the loaded cards while a column's re-read failed", async () => {
    window.location.hash = "#/deals?q=fleet";
    let s1Reads = 0;
    vi.stubGlobal(
      "fetch",
      backendWith(stubBackend(twoDeals), (url) => {
        if (url.searchParams.get("stage_id") !== "s1") return undefined;
        s1Reads += 1;
        return s1Reads > 1
          ? Promise.resolve(jsonResponse({ code: "internal" }, 500))
          : undefined;
      }),
    );
    render(<DealsScreen />);
    await waitFor(() => expect(headCount("2 deals in Sales")).toHaveLength(1));

    act(() => {
      focusManager.setFocused(false);
      focusManager.setFocused(true);
    });

    expect(await within(column("s1")).findByRole("alert")).toBeTruthy();
    expect(within(column("s1")).getByText("Fleet one")).toBeTruthy();
    expect(
      await screen.findByText("1-2 of 2 loaded in Sales"),
    ).toBeInTheDocument();
  });
});

describe("a board whose stages read apart", () => {
  it("shows the failed stage its alert and Retry while the next stage still offers Load more", async () => {
    vi.stubGlobal(
      "fetch",
      backendWith(
        stubBackend(twoDeals, {
          nextPage: [deal({ id: "c", name: "Fleet three", stage_id: "s2" })],
        }),
        (url) =>
          url.searchParams.get("stage_id") === "s1"
            ? Promise.resolve(jsonResponse({ code: "internal" }, 500))
            : undefined,
      ),
    );
    render(<DealsScreen />);

    expect(await screen.findByText("Fleet two")).toBeTruthy();
    const failed = within(column("s1"));
    expect(await failed.findByRole("alert")).toBeTruthy();
    expect(failed.getByRole("button", { name: "Retry" })).toBeTruthy();
    expect(failed.queryByRole("button", { name: "Load more" })).toBeNull();
    expect(
      within(column("s2")).getByRole("button", { name: "Load more" }),
    ).toBeTruthy();
  });
});

describe("a board column's foot", () => {
  const failedRefetch = (more: boolean) => ({
    deals: [],
    isPending: false,
    isError: false,
    error: null,
    refetch: vi.fn(),
    hasNextPage: more,
    isFetchingNextPage: false,
    fetchNextPage: vi.fn(),
    loadMoreError: new Error("The server could not answer."),
  });

  it("offers Retry for a failed read once the column has no page left", async () => {
    const read: StageColumnRead = failedRefetch(false);
    const user = userEvent.setup();
    render(<StageColumnFoot read={read} />);

    expect(screen.getByRole("alert")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Retry" }));
    expect(read.refetch).toHaveBeenCalledTimes(1);
  });

  it("offers Load more on a column with a page left and Retry on one whose own read failed", () => {
    const read = (over: Partial<StageColumnRead>): StageColumnRead => ({
      ...failedRefetch(false),
      loadMoreError: null,
      ...over,
    });
    const { unmount } = render(
      <StageColumnFoot read={read({ hasNextPage: true })} />,
    );
    expect(screen.getByRole("button", { name: "Load more" })).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
    unmount();

    render(
      <StageColumnFoot
        read={read({
          isError: true,
          error: new Error("The server could not answer."),
        })}
      />,
    );
    expect(screen.getByRole("alert")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Load more" })).toBeNull();
  });

  it("leaves the retry to Load more while the column has a page left", () => {
    render(<StageColumnFoot read={failedRefetch(true)} />);

    expect(screen.getByRole("button", { name: "Load more" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
  });
});
