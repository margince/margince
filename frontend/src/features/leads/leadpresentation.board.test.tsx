/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import type { ListQuery } from "../../components/listquery";
import { formatNumber } from "../../format/format";
import { LocaleProvider, translate, translatePlural } from "../../i18n";
import { en } from "../../i18n/en";
import { LEAD_LIST_KEY } from "../../lib/leadkeys";
import { UNNARROWED_LIST_QUERY } from "../../testing/listquery.fixture";
import { meFixture } from "../../testing/mefixture";
import { LeadBoard } from "./leadpresentation.board";

type Lead = components["schemas"]["Lead"];

const lead: Lead = {
  id: "00000000-0000-0000-0000-000000000001",
  full_name: "Jonas Petersen",
  status: "new",
  score: 72,
  source: "webform",
  captured_by: "human:user-1",
  version: 1,
  created_at: "2026-08-18T08:00:00Z",
  updated_at: "2026-08-18T08:00:00Z",
};

function mine(filters: Record<string, string> = {}): ListQuery {
  return {
    ...UNNARROWED_LIST_QUERY,
    filters: { owner_id: "u-me", ...filters },
  };
}

type Served = { method: string; url: URL; body: unknown };

// Every request the board sends, and the answer each gets.
function serve(answer: (request: Served) => Response): Served[] {
  const served: Served[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const text = await request.clone().text();
      const sent = {
        method: request.method,
        url: new URL(request.url),
        body: text ? JSON.parse(text) : undefined,
      };
      served.push(sent);
      return answer(sent);
    }),
  );
  return served;
}

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

// Draws the board, and redraws it under other dials with the same cache.
function drawBoard(query: ListQuery, rows: Lead[] = [lead]) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ rowScope: "all" }));
  const board = (dials: ListQuery) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <LeadBoard
          query={dials}
          rows={rows}
          onMoved={() => undefined}
          hasMore={false}
          loadMore={() => undefined}
        />
      </LocaleProvider>
    </QueryClientProvider>
  );
  const { rerender } = render(board(query));
  return { client, redraw: (dials: ListQuery) => rerender(board(dials)) };
}

const eventOrigin = {
  id: "00000000-0000-4000-8000-0000000000e1",
  key: "event",
  label: "Event",
  label_key: "leadOrigins.builtin.event",
  intent: "inbound",
  sort_order: 1,
  active: true,
  system: true,
  lead_count: 3,
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

// The figure a column states, to the eye or to a screen reader.
const STATED_COUNT =
  ".board-col-count:not([hidden]), .board-col-sub > .sr-only:not([hidden])";

function column(stage: string): HTMLElement {
  const found = document.querySelector<HTMLElement>(
    `.board-col[data-stage="${stage}"]`,
  );
  if (found === null) throw new Error(`no board column for ${stage}`);
  return found;
}

function headOf(stage: string): HTMLElement {
  const head = column(stage).querySelector<HTMLElement>(".board-col-head");
  if (head === null) throw new Error(`no head for ${stage}`);
  return head;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the lead board's terminal columns under the queue's dials", () => {
  it("count only the reader's own leads under Mine", async () => {
    const served = serve(() =>
      json({ rows: [{ status: "promoted", leads: 3 }] }),
    );
    drawBoard(mine());

    await waitFor(() =>
      expect(column("promoted").textContent).toContain("3 leads"),
    );
    // Both stated figures match, so the absent checks below cannot pass vacuously.
    expect(column("promoted").querySelectorAll(STATED_COUNT)).toHaveLength(2);
    const report = served.find((sent) =>
      sent.url.pathname.endsWith("/reports/leads-by-status"),
    );
    expect(report?.body).toMatchObject({ filters: { owner_id: "u-me" } });
  });

  it("withhold the count under a dial the report cannot apply, and name it", async () => {
    const served = serve(() =>
      json({
        data: [{ ...lead, id: "l-q", status: "promoted" }],
        page: { has_more: false, next_cursor: null },
      }),
    );
    drawBoard(mine({ min_score: "80" }));

    const qualified = column("promoted");
    expect(qualified.textContent).toContain(
      en["lead.boardCountsNoScoreFilter"],
    );
    expect(qualified.querySelector(STATED_COUNT)).toBeNull();

    // Opened, it still draws its cards, read under the same dials.
    const head = qualified.querySelector(".board-col-head");
    if (head === null) throw new Error("no Qualified head");
    fireEvent.click(head);
    await waitFor(() =>
      expect(qualified.querySelector('.deal-card[data-lead="l-q"]')).not.toBe(
        null,
      ),
    );
    const read = served.find((sent) => sent.url.pathname.endsWith("/leads"));
    expect(Object.fromEntries(read?.url.searchParams ?? [])).toMatchObject({
      owner_id: "u-me",
      min_score: "80",
      status: "promoted",
      include_archived: "true",
    });
    expect(served.some((sent) => sent.url.pathname.includes("/reports/"))).toBe(
      false,
    );
  });

  it("read the owner gate's 403 from the report as refused, not as a failure", async () => {
    serve(() =>
      json(
        {
          type: "about:blank",
          title: "Forbidden",
          status: 403,
          code: "owner_not_measurable",
        },
        403,
      ),
    );
    drawBoard(mine());

    await waitFor(() =>
      expect(column("disqualified").textContent).toContain(
        en["lead.boardCountsOwnerNotMeasurable"],
      ),
    );
    expect(column("disqualified").querySelector(STATED_COUNT)).toBeNull();
    expect(document.body.textContent).not.toContain(
      en["lead.boardCountsUnavailable"],
    );
  });

  it("state no count while the report has not answered, or failed", async () => {
    serve(() =>
      json(
        { title: "Unavailable", status: 503, code: "service_unavailable" },
        503,
      ),
    );
    drawBoard(mine());

    expect(column("promoted").querySelector(STATED_COUNT)).toBeNull();
    expect(
      await screen.findByText(en["lead.boardCountsUnavailable"]),
    ).toBeTruthy();
    expect(column("promoted").querySelector(STATED_COUNT)).toBeNull();
    expect(column("disqualified").querySelector(STATED_COUNT)).toBeNull();
  });

  it("read a refused report as a failure, not an owner refusal, even under an owner dial", async () => {
    serve(() =>
      json(
        {
          type: "about:blank",
          title: "Forbidden",
          status: 403,
          code: "permission_denied",
        },
        403,
      ),
    );
    drawBoard(mine());

    expect(
      await screen.findByText(en["lead.boardCountsUnavailable"]),
    ).toBeTruthy();
    expect(document.body.textContent).not.toContain(
      en["lead.boardCountsOwnerNotMeasurable"],
    );
  });

  it("keep the report's count above leads that did not load", async () => {
    serve((sent) =>
      sent.url.pathname.endsWith("/leads")
        ? json(
            { title: "Unavailable", status: 503, code: "service_unavailable" },
            503,
          )
        : json({ rows: [{ status: "promoted", leads: 5 }] }),
    );
    drawBoard(UNNARROWED_LIST_QUERY);
    await waitFor(() =>
      expect(column("promoted").textContent).toContain("5 leads"),
    );
    fireEvent.click(headOf("promoted"));

    expect(
      await screen.findByText(en["lead.boardTerminalRowsUnavailable"]),
    ).toBeTruthy();
    expect(column("promoted").textContent).toContain("5 leads");
  });

  it("claim no count above a withheld column whose leads did not load, and retry them", async () => {
    let leadReads = 0;
    const served = serve((sent) => {
      if (!sent.url.pathname.endsWith("/leads")) return json({ rows: [] });
      leadReads++;
      return leadReads === 1
        ? json(
            { title: "Unavailable", status: 503, code: "service_unavailable" },
            503,
          )
        : json({
            data: [{ ...lead, id: "l-q", status: "promoted" }],
            page: { has_more: false, next_cursor: null },
          });
    });
    drawBoard(mine({ min_score: "80" }));
    fireEvent.click(headOf("promoted"));

    expect(
      await screen.findByText(en["lead.boardTerminalRowsUnavailableNoCount"]),
    ).toBeTruthy();
    expect(document.body.textContent).not.toContain(
      en["lead.boardTerminalRowsUnavailable"],
    );

    fireEvent.click(screen.getByRole("button", { name: en["common.retry"] }));
    await waitFor(() =>
      expect(column("promoted").querySelector('[data-lead="l-q"]')).not.toBe(
        null,
      ),
    );
    expect(leadReads).toBe(2);
    const retried = served.filter((sent) =>
      sent.url.pathname.endsWith("/leads"),
    )[1];
    expect(Object.fromEntries(retried?.url.searchParams ?? [])).toMatchObject({
      owner_id: "u-me",
      min_score: "80",
      status: "promoted",
      include_archived: "true",
    });
    expect(headOf("promoted").getAttribute("aria-expanded")).toBe("true");
    expect(
      screen.queryByText(en["lead.boardTerminalRowsUnavailableNoCount"]),
    ).toBeNull();
  });

  it("fold a column, and its row failure goes with it", async () => {
    serve(() =>
      json(
        { title: "Unavailable", status: 503, code: "service_unavailable" },
        503,
      ),
    );
    drawBoard(mine({ min_score: "80" }));
    fireEvent.click(headOf("promoted"));
    await screen.findByText(en["lead.boardTerminalRowsUnavailableNoCount"]);

    fireEvent.click(headOf("promoted"));
    expect(
      screen.queryByText(en["lead.boardTerminalRowsUnavailableNoCount"]),
    ).toBeNull();
  });

  it("retry the counts after a failure", async () => {
    let reports = 0;
    serve((sent) => {
      if (!sent.url.pathname.includes("/reports/")) return json({ data: [] });
      reports++;
      return reports === 1
        ? json(
            { title: "Unavailable", status: 503, code: "service_unavailable" },
            503,
          )
        : json({ rows: [{ status: "promoted", leads: 4 }] });
    });
    drawBoard(mine());
    await screen.findByText(en["lead.boardCountsUnavailable"]);

    fireEvent.click(screen.getByRole("button", { name: en["common.retry"] }));
    await waitFor(() =>
      expect(column("promoted").textContent).toContain("4 leads"),
    );
    expect(screen.queryByText(en["lead.boardCountsUnavailable"])).toBeNull();
  });

  it("state no count after a refetch of the counts fails", async () => {
    let failing = false;
    serve(() =>
      failing
        ? json(
            { title: "Unavailable", status: 503, code: "service_unavailable" },
            503,
          )
        : json({ rows: [{ status: "promoted", leads: 3 }] }),
    );
    const board = drawBoard(mine());
    await waitFor(() =>
      expect(column("promoted").textContent).toContain("3 leads"),
    );

    failing = true;
    await board.client.invalidateQueries({ queryKey: LEAD_LIST_KEY });
    await screen.findByText(en["lead.boardCountsUnavailable"]);
    expect(column("promoted").querySelector(STATED_COUNT)).toBeNull();
    expect(column("promoted").textContent).not.toContain("3");
  });

  it("keep a cached total out of a column a search withholds", async () => {
    serve(() => json({ rows: [{ status: "promoted", leads: 3 }] }));
    const board = drawBoard(mine());
    await waitFor(() =>
      expect(column("promoted").textContent).toContain("3 leads"),
    );

    board.redraw({ ...mine(), q: "nordwind" });
    expect(column("promoted").textContent).toContain(
      en["lead.boardCountsNoSearch"],
    );
    expect(column("promoted").textContent).not.toContain("3");
  });

  it("claim no count above leads that did not load while the counts failed too", async () => {
    serve(() =>
      json(
        { title: "Unavailable", status: 503, code: "service_unavailable" },
        503,
      ),
    );
    drawBoard(mine());
    await screen.findByText(en["lead.boardCountsUnavailable"]);
    fireEvent.click(headOf("promoted"));

    expect(
      await screen.findByText(en["lead.boardTerminalRowsUnavailableNoCount"]),
    ).toBeTruthy();
    expect(document.body.textContent).not.toContain(
      en["lead.boardTerminalRowsUnavailable"],
    );
  });

  it("drop a counts failure once a dial withholds the counts", async () => {
    serve(() =>
      json(
        { title: "Unavailable", status: 503, code: "service_unavailable" },
        503,
      ),
    );
    const board = drawBoard(mine());
    await screen.findByText(en["lead.boardCountsUnavailable"]);

    board.redraw({ ...mine(), q: "nordwind" });
    expect(column("promoted").textContent).toContain(
      en["lead.boardCountsNoSearch"],
    );
    expect(screen.queryByText(en["lead.boardCountsUnavailable"])).toBeNull();
  });

  it("show no cached cards or count in a column a status dial excludes", async () => {
    const served = serve((sent) => {
      if (!sent.url.pathname.endsWith("/reports/leads-by-status")) {
        return json({
          data: [{ ...lead, id: "l-q", status: "promoted" }],
          page: { has_more: false, next_cursor: null },
        });
      }
      const status = (sent.body as { filters?: { status?: string } }).filters
        ?.status;
      return json({
        rows:
          status === "new"
            ? [{ status: "new", leads: 4 }]
            : [{ status: "promoted", leads: 1 }],
      });
    });
    const board = drawBoard(mine());
    fireEvent.click(headOf("promoted"));
    await waitFor(() =>
      expect(column("promoted").querySelector('[data-lead="l-q"]')).not.toBe(
        null,
      ),
    );
    expect(column("promoted").textContent).toContain("1 lead");

    board.redraw(mine({ status: "new" }));
    await waitFor(() =>
      expect(
        served.some(
          (sent) =>
            sent.url.pathname.endsWith("/reports/leads-by-status") &&
            JSON.stringify(sent.body).includes('"status":"new"'),
        ),
      ).toBe(true),
    );
    expect(column("promoted").querySelector('[data-lead="l-q"]')).toBeNull();
    const stated = [...column("promoted").querySelectorAll(STATED_COUNT)];
    expect(stated.map((count) => count.textContent).join(" ")).not.toMatch(
      /\b1\b/,
    );
  });
});

describe("a lead's card on the board", () => {
  it("sets the origin and the next step apart, and names no origin it lacks", async () => {
    serve(() => json({ data: [] }));
    drawBoard(UNNARROWED_LIST_QUERY, [
      {
        ...lead,
        origin: "partner",
        origin_label: "Partner",
        next_task_subject: "Follow up with the new lead",
      },
      { ...lead, id: "l-bare", full_name: "Mia Bare" },
    ]);

    const referred = (await screen.findByText("Jonas Petersen")).closest(
      ".deal-card",
    ) as HTMLElement;
    const origin = within(referred).getByText("Partner");
    const step = within(referred).getByText("Follow up with the new lead");
    expect(origin.closest(".deal-flags")).not.toBeNull();
    expect(origin.closest(".deal-flags")).toBe(step.closest(".deal-flags"));
    expect(origin).not.toBe(step);

    const bare = screen
      .getByText("Mia Bare")
      .closest(".deal-card") as HTMLElement;
    expect(within(bare).queryByText(en["lead.originUnset"])).toBeNull();
    expect(within(bare).getByText(en["lead.noNextTask"])).toBeTruthy();
  });
});

describe("the lead board in German", () => {
  const counted = (count: number) =>
    translatePlural("de", "lead.boardCount", count, {
      count: formatNumber(count, "de"),
    });

  it("reads a built-in origin in German and counts a single lead in the singular", async () => {
    serve((request) =>
      request.url.pathname.endsWith("/lead-origins")
        ? json({ data: [eventOrigin] })
        : json({ rows: [{ status: "promoted", leads: 2 }] }),
    );
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    client.setQueryData(["me"], meFixture({ rowScope: "all" }));
    const first = { ...lead, origin: "event", origin_label: "Event" };
    const contacted = (id: string) => ({
      ...first,
      id,
      status: "contacted" as const,
    });
    render(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="de">
          <LeadBoard
            query={UNNARROWED_LIST_QUERY}
            rows={[first, contacted("l-2"), contacted("l-3")]}
            onMoved={() => undefined}
            hasMore={false}
            loadMore={() => undefined}
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    const fresh = await screen.findByRole("region", {
      name: translate("de", "lead.statusNew"),
    });
    const card = (
      await within(fresh).findByRole("button", { name: "Jonas Petersen" })
    ).closest<HTMLElement>(".deal-card");
    if (card === null) throw new Error("the opener sits outside a lead card");
    expect(
      await within(card).findByText(
        translate("de", "leadOrigins.builtin.event"),
      ),
    ).toBeTruthy();
    expect(within(card).queryByText("Event")).toBeNull();
    expect(within(fresh).getByText(counted(1))).toBeTruthy();
    const second = screen.getByRole("region", {
      name: translate("de", "lead.statusContacted"),
    });
    expect(within(second).getByText(counted(2))).toBeTruthy();
  });
});
