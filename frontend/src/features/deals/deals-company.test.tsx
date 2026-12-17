/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider, translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { showLayout } from "../../testing/listquery.testkit";
import { openViewStep } from "../../testing/listview.testkit";
import { meFixture } from "../../testing/mefixture";
import { RecordShell } from "../../testing/recordshell.testkit";
import type { CompanyNaming } from "./dealcompanymarks";
import { buildColumns, DealScreen, DealsScreen } from "./deals";

// How a deal's company reads, on the three surfaces that show one.
//
// Two facts drive every case here. The wire sends `company_id` /
// `partner_company_id` as NULL when the reader may not read that company, and
// names the field in `masked_fields` — so a null is a refusal, and a surface
// that draws nothing over it states the opposite of what the wire said. And
// the companies this screen can NAME are not a fixed first page: the picker
// reads one capped page, so a card whose company falls outside it has to
// resolve that company by id rather than lose the row.
//
// Kept out of deals.test.tsx, which is long past its size ceiling.

type Stage = components["schemas"]["Stage"];
type Deal = components["schemas"]["Deal"];
type CompanyRow = {
  id: string;
  display_name: string;
  logo_url?: string | null;
};

const MASK = "Masked value";
// What a table cell says for a value the reader's role may not see.
const WITHHELD = englishCopy["state.withheld"];

const stages: Stage[] = [
  {
    id: "s1",
    pipeline_id: "pl",
    name: "Qualify",
    position: 1,
    semantic: "open",
    win_probability: 20,
  },
];

function deal(overrides: Partial<Deal>): Deal {
  return {
    id: "d1",
    name: "Fleet retrofit",
    amount_minor: 4_800_000,
    currency: "EUR",
    pipeline_id: "pl",
    stage_id: "s1",
    status: "open",
    source: "manual",
    captured_by: "human:u1",
    // The caller's own deal: absent means NOT writable per the contract.
    writable: true,
    version: 4,
    created_at: "2026-06-01T00:00:00Z",
    updated_at: "2026-06-01T00:00:00Z",
    ...overrides,
  };
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const render = (ui: ReactNode) => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const rendered = rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <RecordShell>{ui}</RecordShell>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { ...rendered, client };
};

/**
 * The backend these screens read, with the company reads split the way the
 * product splits them: `page` is the ONE capped page the create form's picker
 * fetches, and `byId` is what a per-id read answers. A company in `byId` and
 * not in `page` is exactly the case that used to draw a card with no company.
 */
// Which companies the board asked for by id, one entry per request. A request
// the screen could not have needed is as much a defect as a name it failed to
// show.
function byIdCalls(fetchMock: { mock: { calls: unknown[][] } }): string[][] {
  return fetchMock.mock.calls.flatMap((call) => {
    const first = call[0];
    const url = new URL(
      String(first instanceof Request ? first.url : first),
      "http://localhost",
    );
    const named = url.searchParams.getAll("id");
    return url.pathname.endsWith("/records/references") &&
      url.searchParams.get("kind") === "company" &&
      named.length > 0
      ? [named]
      : [];
  });
}

function stubBackend(opts: {
  deals: Deal[];
  page?: CompanyRow[];
  byId?: Record<string, CompanyRow>;
  // Ids whose per-id read is REFUSED rather than answered or reported gone.
  refuse?: readonly string[];
  // Resolves before the companies page answers, so a test can look at what
  // the board asked for while that read was still out.
  pageGate?: Promise<void>;
  // The capped companies page answers with a server error.
  pageFails?: boolean;
  single?: Deal;
  // The project a deal names, as its own per-id read answers it.
  project?: { id: string; name: string };
}) {
  return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : null;
    const url = String(request ? request.url : input);
    const method = request ? request.method : (init?.method ?? "GET");
    if (url.includes("/pipelines")) {
      return jsonResponse({
        data: [
          { id: "pl", name: "Sales", is_default: true, position: 0, stages },
        ],
        page: { next_cursor: null },
      });
    }
    if (method === "POST" && url.includes("/reports/")) {
      return jsonResponse({
        report: "deals-by-stage",
        base_currency: "EUR",
        as_of: "2026-10-01",
        plan: {},
        columns: [],
        rows: [],
      });
    }
    const referenceURL = new URL(url, "http://localhost");
    if (referenceURL.pathname === "/v1/records/references") {
      const ids = referenceURL.searchParams.getAll("id");
      if (referenceURL.searchParams.get("kind") === "company") {
        if (ids.some((id) => opts.refuse?.includes(id))) {
          return jsonResponse(
            { code: "permission_denied", title: "permission denied" },
            403,
          );
        }
        return jsonResponse({
          data: ids.flatMap((id) => {
            const company = opts.byId?.[id];
            return company
              ? [
                  {
                    id,
                    name: company.display_name,
                    archived: false,
                    logo: company.logo_url,
                  },
                ]
              : [];
          }),
        });
      }
      return jsonResponse({
        data:
          opts.project && ids.includes(opts.project.id)
            ? [
                {
                  id: opts.project.id,
                  name: opts.project.name,
                  archived: false,
                },
              ]
            : [],
      });
    }
    const byId = /\/companies\/([^/?]+)/.exec(url);
    if (byId) {
      const company = opts.byId?.[byId[1]];
      return company
        ? jsonResponse(company)
        : jsonResponse({ code: "not_found", title: "not found" }, 404);
    }
    if (url.includes("/companies")) {
      if (opts.pageGate) {
        await opts.pageGate;
      }
      if (opts.pageFails) {
        return jsonResponse({ title: "Boom" }, 500);
      }
      return jsonResponse({
        data: opts.page ?? [],
        page: { next_cursor: null },
      });
    }
    const projectById = /\/projects\/([^/?]+)/.exec(url);
    if (projectById && opts.project?.id === projectById[1]) {
      return jsonResponse(opts.project);
    }
    if (url.includes("/me")) {
      return jsonResponse({
        user: {
          id: "u-me",
          email: "me@acme.test",
          display_name: "Me",
          timezone: "UTC",
          status: "active",
          is_agent: false,
        },
        roles: ["rep"],
        teams: [],
        authorization: meFixture({
          allow: {
            deal: ["read", "create", "update"],
            project: ["read"],
            company: ["read"],
          },
        }).authorization,
      });
    }
    if (method === "GET" && /\/deals\/[^/?]+(\?.*)?$/.test(url)) {
      return jsonResponse(opts.single ?? opts.deals[0]);
    }
    if (url.includes("/commitments")) {
      return jsonResponse({ complete: true, has_more: false, data: [] });
    }
    if (url.includes("/deals")) {
      return jsonResponse({ data: opts.deals, page: { next_cursor: null } });
    }
    return jsonResponse({ data: [], page: { next_cursor: null } });
  });
}

/** The edit form's searched company field, with the pick it names. */
function companyPicker(): HTMLElement {
  const picker = within(companyDialog())
    .getByLabelText("Company")
    .closest(".recordpicker");
  if (!(picker instanceof HTMLElement)) {
    throw new Error("no company picker on the edit form");
  }
  return picker;
}

/** The group editor the deal's company row opens. */
function companyDialog(): HTMLElement {
  return screen.getByRole("dialog", { name: "Company" });
}

/** The board card naming `name` — the whole card is one button. */
async function boardCard(name: string): Promise<HTMLElement> {
  // The card is the element AROUND both its links — the deal's and the
  // company's. Reaching for the nearest anchor lands on the deal name itself,
  // which contains neither the company slot nor the flags.
  const card = (await screen.findByText(name)).closest(".deal-card");
  if (!(card instanceof HTMLElement)) {
    throw new Error(`no board card around "${name}"`);
  }
  return card;
}

/** The cell of `rowText`'s row sitting under the column headed `header`. */
function cellUnder(header: string, rowText: string): HTMLElement {
  const headers = screen
    .getAllByRole("columnheader")
    .map((cell) => cell.textContent ?? "");
  const index = headers.findIndex((text) => text.includes(header));
  expect(index).toBeGreaterThanOrEqual(0);
  const row = screen.getByText(rowText).closest("tr");
  expect(row).toBeTruthy();
  const cells = within(row as HTMLElement).getAllByRole("cell");
  const cell = cells[index];
  expect(cell).toBeTruthy();
  return cell;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
  localStorage.clear();
});

describe("a board card's company", () => {
  const named: CompanyNaming = {
    marks: new Map([["o1", { name: "Acme Corp", logoUrl: "/acme.png" }]]),
    unreadable: new Set(),
  };

  // The withheld case, which the board could not tell from an unlinked deal.
  // The card carries the refusal as a flag rather than as a name, so the mask
  // is the design system's to draw and no words for it reach the card.
  it("marks a company as withheld rather than drawing no company", () => {
    const columns = buildColumns(
      stages,
      [deal({ company_id: null, masked_fields: ["company_id"] })],
      new Map(),
      named,
    );
    expect(columns[0].deals[0].companyWithheld).toBe(true);
    expect(columns[0].deals[0].company).toBe("");
  });

  it("names a company it has a mark for", () => {
    const columns = buildColumns(
      stages,
      [deal({ company_id: "o1" })],
      new Map(),
      named,
    );
    expect(columns[0].deals[0].company).toBe("Acme Corp");
    expect(columns[0].deals[0].companyWithheld).toBeFalsy();
  });

  it("carries a withheld amount as withheld, so the card masks it", () => {
    const columns = buildColumns(
      stages,
      [deal({ amount_minor: null, masked_fields: ["amount_minor"] })],
      new Map(),
      named,
    );
    expect(columns[0].deals[0].valueWithheld).toBe(true);
    expect(
      buildColumns(stages, [deal({})], new Map(), named)[0].deals[0]
        .valueWithheld,
    ).toBe(false);
  });

  // The one reading a blank company row is allowed to have.
  it("draws nothing for a deal that names no company at all", () => {
    const columns = buildColumns(
      stages,
      [deal({ company_id: null })],
      new Map(),
      named,
    );
    expect(columns[0].deals[0].company).toBe("");
    expect(columns[0].deals[0].companyWithheld).toBeFalsy();
  });

  // A masked field with a resolvable id would be the wire contradicting
  // itself; the mask wins, because it is the fact about this reader.
  it("keeps the withheld reading even where a mark is resolvable", () => {
    const columns = buildColumns(
      stages,
      [deal({ company_id: "o1", masked_fields: ["company_id"] })],
      new Map(),
      named,
    );
    expect(columns[0].deals[0].companyWithheld).toBe(true);
    expect(columns[0].deals[0].company).toBe("");
  });

  // The reading the board used to lose. A read that FAILED is not a deal with
  // no company: it is a company the reader could not fetch, which the table has
  // always said out loud. Collapsing it into the blank slot told the reader the
  // deal was unlinked.
  it("says a company could not be read rather than drawing none", () => {
    const unreadable: CompanyNaming = {
      marks: new Map(),
      unreadable: new Set(["o9"]),
    };
    const columns = buildColumns(
      stages,
      [deal({ company_id: "o9" })],
      new Map(),
      unreadable,
    );
    expect(columns[0].deals[0].companyUnreadable).toBe(true);
    expect(columns[0].deals[0].company).toBe("");
    expect(columns[0].deals[0].companyWithheld).toBeFalsy();
  });

  // Withheld and unreadable say opposite things about the reader — the answer
  // exists and is not theirs, against nobody got an answer — so a wire that
  // claims both must not read as the weaker one.
  it("keeps the withheld reading over an unreadable one", () => {
    const both: CompanyNaming = {
      marks: new Map(),
      unreadable: new Set(["o1"]),
    };
    const columns = buildColumns(
      stages,
      [deal({ company_id: "o1", masked_fields: ["company_id"] })],
      new Map(),
      both,
    );
    expect(columns[0].deals[0].companyWithheld).toBe(true);
    expect(columns[0].deals[0].companyUnreadable).toBeFalsy();
  });
});

describe("the board past the picker's first page", () => {
  // The bug this closes: the marks came from the create form's capped page, so
  // a deal on any other company drew its card with the deal name alone.
  it("names a company the picker's page never held", async () => {
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({ company_id: "o-offpage" })],
        page: [{ id: "o1", display_name: "Acme Corp" }],
        byId: {
          "o-offpage": { id: "o-offpage", display_name: "Northgate Systems" },
        },
      }),
    );
    render(<DealsScreen />);

    expect(await screen.findByText("Northgate Systems")).toBeTruthy();
  });

  // A failed page is settled too: the cards still get their names by id.
  it("names a company by id when the picker's page fails", async () => {
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({ company_id: "o-offpage" })],
        pageFails: true,
        byId: {
          "o-offpage": { id: "o-offpage", display_name: "Northgate Systems" },
        },
      }),
    );
    render(<DealsScreen />);

    expect(await screen.findByText("Northgate Systems")).toBeTruthy();
  });

  // The per-id read may never name a withheld company: there is no id on the
  // wire to read. The card draws the MASK for it — the same control the table's
  // company cell draws — and never words, which would be a second spelling of
  // one reading.
  it("draws the mask over a withheld company, with no id to resolve", async () => {
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({ company_id: null, masked_fields: ["company_id"] })],
        page: [{ id: "o1", display_name: "Acme Corp" }],
      }),
    );
    render(<DealsScreen />);

    const card = await boardCard("Fleet retrofit");
    expect(within(card).getByLabelText(MASK)).toBeTruthy();
    expect(screen.queryByText(englishCopy["deal.companyWithheld"])).toBeNull();
  });

  // A read that comes back GONE is settled, and it is not the same fact as
  // withheld: the company is archived or hidden, so the card has none to draw
  // — and masking it there would state a refusal nobody made.
  it("draws no company where the company read comes back gone", async () => {
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({ company_id: "o-gone" })],
        page: [{ id: "o1", display_name: "Acme Corp" }],
      }),
    );
    render(<DealsScreen />);

    const card = await boardCard("Fleet retrofit");
    expect(within(card).queryByLabelText(MASK)).toBeNull();
    expect(screen.queryByText("o-gone")).toBeNull();
  });

  // A read that was REFUSED is not a read that came back gone. The backend
  // masks the id only for a row-scope miss, so a reader holding row visibility
  // of the company without the object grant gets the id and a 403 for it —
  // and the card that dropped the error said "no company" about a deal that
  // has one.
  it("says a company could not be read when the read was refused", async () => {
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({ company_id: "o-refused" })],
        page: [{ id: "o1", display_name: "Acme Corp" }],
        refuse: ["o-refused"],
      }),
    );
    render(<DealsScreen />);

    const card = await boardCard("Fleet retrofit");
    expect(
      await within(card).findByText(englishCopy["ref.nameLoadFailed"]),
    ).toBeTruthy();
    expect(within(card).queryByLabelText(MASK)).toBeNull();
    expect(screen.queryByText("o-refused")).toBeNull();
  });

  // Earlier labels cost a targeted batch even when the picker later includes them.
  it("names companies before the picker's page answers", async () => {
    let openPage = () => {};
    const pageGate = new Promise<void>((resolve) => {
      openPage = resolve;
    });
    const company = { id: "o-north", display_name: "Northgate Systems" };
    const fetchMock = stubBackend({
      deals: [deal({ company_id: company.id })],
      page: [company],
      byId: { [company.id]: company },
      pageGate,
    });
    vi.stubGlobal("fetch", fetchMock);
    const { client } = render(<DealsScreen />);
    // The board's company page, read once /me names the reader scope.
    const boardCompaniesStatus = (held: typeof client) =>
      held
        .getQueryCache()
        .getAll()
        .find((q) => q.queryKey[0] === "companies" && q.queryKey[1] !== "")
        ?.state.status;

    const card = await boardCard("Fleet retrofit");
    expect(await within(card).findByText("Northgate Systems")).toBeTruthy();
    expect(boardCompaniesStatus(client)).toBe("pending");
    expect(byIdCalls(fetchMock)).toEqual([[company.id]]);

    openPage();
    await waitFor(() => expect(boardCompaniesStatus(client)).toBe("success"));
    expect(within(card).getByText("Northgate Systems")).toBeTruthy();
    expect(byIdCalls(fetchMock)).toEqual([[company.id]]);
  });

  // One read for every company the page did not hold, not one each: a cold
  // board waited on a request per company before its cards had names.
  it("asks for every off-page company in one read", async () => {
    const fetchMock = stubBackend({
      deals: [
        deal({ id: "d1", name: "Fleet retrofit", company_id: "o-north" }),
        deal({ id: "d2", name: "Depot rollout", company_id: "o-south" }),
        deal({ id: "d3", name: "Yard audit", company_id: "o-north" }),
      ],
      page: [{ id: "o1", display_name: "Acme Corp" }],
      byId: {
        "o-north": { id: "o-north", display_name: "Northgate Systems" },
        "o-south": { id: "o-south", display_name: "Southbay Freight" },
      },
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<DealsScreen />);

    expect(await screen.findAllByText("Northgate Systems")).toHaveLength(2);
    expect(await screen.findByText("Southbay Freight")).toBeTruthy();
    expect(byIdCalls(fetchMock)).toEqual([["o-north", "o-south"]]);
    // Archived companies still name the deals that point at them, and the
    // installation's own company is a company a deal can be on.
    const read = fetchMock.mock.calls
      .map((call) => {
        const first = call[0];
        return String(first instanceof Request ? first.url : first);
      })
      .find((url) => url.includes("id=o-north"));
    expect(read).toContain("/records/references?");
    expect(read).toContain("kind=company");
  });
});

describe("the deals table's company columns", () => {
  const toTable = async () => {
    const user = userEvent.setup();
    render(<DealsScreen />);
    await showLayout(user, "Table");
    return user;
  };

  it("reads a withheld company as withheld, not as an empty cell", async () => {
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({ company_id: null, masked_fields: ["company_id"] })],
      }),
    );
    await toTable();

    await waitFor(() =>
      expect(screen.getByText("Fleet retrofit")).toBeTruthy(),
    );
    expect(
      within(cellUnder("Company", "Fleet retrofit")).getByText(WITHHELD),
    ).toBeTruthy();
  });

  it("names a company the reader may read", async () => {
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [deal({ company_id: "o1" })],
        byId: { o1: { id: "o1", display_name: "Acme Corp" } },
      }),
    );
    await toTable();

    await waitFor(() =>
      expect(
        within(cellUnder("Company", "Fleet retrofit")).getByText("Acme Corp"),
      ).toBeTruthy(),
    );
  });

  it("draws a dash only when the deal names no company", async () => {
    vi.stubGlobal("fetch", stubBackend({ deals: [deal({})] }));
    await toTable();

    await waitFor(() =>
      expect(screen.getByText("Fleet retrofit")).toBeTruthy(),
    );
    const cell = cellUnder("Company", "Fleet retrofit");
    expect(within(cell).getByText(englishCopy["field.unset"])).toBeTruthy();
    expect(within(cell).queryByText(WITHHELD)).toBeNull();
  });

  // The partner column carries the same refusal: a commission is priced from
  // this field, so "no partner" and "not yours to see" cannot look alike.
  it("reads a withheld partner as withheld", async () => {
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [
          deal({
            partner_company_id: null,
            masked_fields: ["partner_company_id"],
          }),
        ],
      }),
    );
    const user = await toTable();
    // The partner column is offered, not drawn: the reader ticks it.
    const step = within(await openViewStep(user, "Columns"));
    await user.click(
      step.getByRole("checkbox", { name: englishCopy["deal.partnerCompany"] }),
    );

    await waitFor(() =>
      expect(screen.getByText("Fleet retrofit")).toBeTruthy(),
    );
    expect(
      within(
        cellUnder(englishCopy["deal.partnerCompany"], "Fleet retrofit"),
      ).getByText(WITHHELD),
    ).toBeTruthy();
  });
});

describe("a deal's edit form over a withheld reference", () => {
  beforeEach(() => localStorage.setItem("margince.workspaceSlug", "acme"));

  const openEdit = async (
    single: Deal,
    page: CompanyRow[],
    byId?: Record<string, CompanyRow>,
    project?: { id: string; name: string },
  ) => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      stubBackend({ deals: [single], single, page, byId, project }),
    );
    render(<DealScreen id={single.id} />);
    await screen.findByRole("heading", { name: single.name, level: 1 });
    // The fields are written in the drawer the page's More menu opens.
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["list.headActions"],
      }),
    );
    await user.click(
      await screen.findByRole("button", {
        name: translate("en", "deal.editDetails"),
      }),
    );
    if (!single.masked_fields?.length) {
      await user.click(
        await screen.findByRole("button", { name: /^Change Company/ }),
      );
      await screen.findByRole("dialog", { name: "Company" });
    }
    return user;
  };

  it("offers the company field as withheld rather than as an empty picker", async () => {
    await openEdit(deal({ company_id: null, masked_fields: ["company_id"] }), [
      { id: "o1", display_name: "Acme Corp" },
    ]);

    expect(screen.getAllByText(/Company withheld/).length).toBeGreaterThan(0);
  });

  // The reason the field is not simply hidden, and not simply blank: a picker
  // full of companies over a company nobody was shown invites a reader to
  // re-point the deal away from the one a colleague linked.
  it("offers no company to pick while the company is withheld", async () => {
    await openEdit(deal({ company_id: null, masked_fields: ["company_id"] }), [
      { id: "o1", display_name: "Acme Corp" },
      { id: "o2", display_name: "Northgate Systems" },
    ]);
    expect(
      screen.queryByRole("button", { name: /^Change Company/ }),
    ).toBeNull();
    expect(screen.queryByRole("combobox", { name: "Company" })).toBeNull();
  });

  it("offers the partner field as withheld too", async () => {
    await openEdit(
      deal({ partner_company_id: null, masked_fields: ["partner_company_id"] }),
      [{ id: "o1", display_name: "Acme Corp" }],
    );

    expect(screen.getAllByText(/Partner withheld/).length).toBeGreaterThan(0);
  });

  // The picker is searched and holds no page of companies, so the stored
  // company is named by its own read. A bare id reads as a broken record.
  it("names the deal's company in the searched picker", async () => {
    await openEdit(deal({ company_id: "o-offpage" }), [], {
      "o-offpage": { id: "o-offpage", display_name: "Northgate Systems" },
    });

    const picker = companyPicker();
    await waitFor(() =>
      expect(within(picker).getByText("Northgate Systems")).toBeTruthy(),
    );
    expect(within(picker).queryByText("o-offpage")).toBeNull();
  });

  // The third reference the wire can withhold, and the one the form used to
  // drop entirely: a missing project row says the deal is on no project, which
  // is the opposite of what `masked_fields` said.
  it("offers the project field as withheld rather than dropping it", async () => {
    await openEdit(
      deal({
        company_id: "o1",
        project_id: null,
        masked_fields: ["project_id"],
      }),
      [{ id: "o1", display_name: "Acme Corp" }],
    );

    expect(screen.getAllByText(/Project withheld/).length).toBeGreaterThan(0);
    expect(
      screen.queryByRole("button", { name: /^Change Company/ }),
    ).toBeNull();
    expect(screen.queryByRole("combobox", { name: "Project" })).toBeNull();
  });

  it("names the project a reader may see", async () => {
    await openEdit(
      deal({ company_id: "o1", project_id: "p1" }),
      [{ id: "o1", display_name: "Acme Corp" }],
      undefined,
      { id: "p1", name: "Depot rollout" },
    );

    await waitFor(() =>
      expect(
        screen.getByRole("combobox", { name: "Project" }).textContent,
      ).toContain("Depot rollout"),
    );
  });

  it("re-points the deal at a company found by searching", async () => {
    const user = await openEdit(
      deal({ company_id: "o1" }),
      [{ id: "o2", display_name: "Northgate Systems" }],
      { o1: { id: "o1", display_name: "Acme Corp" } },
    );

    await user.type(within(companyDialog()).getByLabelText("Company"), "North");
    await user.click(
      await screen.findByRole("button", { name: "Northgate Systems" }),
    );
    expect(within(companyPicker()).getByText("Northgate Systems")).toBeTruthy();
    expect(within(companyPicker()).queryByText("Acme Corp")).toBeNull();
  });
});

// The amount cell read a refused figure as a deal nobody had priced — the
// same defect one surface over.
describe("the deals table", () => {
  it("reads a withheld amount as withheld, not as an unpriced deal", async () => {
    vi.stubGlobal(
      "fetch",
      stubBackend({
        deals: [
          deal({
            amount_minor: null,
            currency: null,
            masked_fields: ["amount_minor"],
          }),
        ],
      }),
    );
    // The amount COLUMN is the table's, and the board is where the screen
    // opens — so the view dial is turned before the render rather than after.
    window.location.hash = "#/deals?view=table";
    render(<DealsScreen />);

    expect(await screen.findByText("Fleet retrofit")).toBeTruthy();
    expect(screen.getByText(WITHHELD)).toBeTruthy();
  });
});

describe("a deal's fact line", () => {
  beforeEach(() => localStorage.setItem("margince.workspaceSlug", "acme"));

  // A bare mask says only "something is hidden", so the line under the
  // deal's name names the field it withholds. The head's own line, because
  // the same masked field is also guarded in the details' edit form.
  it("names which of the facts is withheld", async () => {
    const single = deal({
      company_id: null,
      masked_fields: ["company_id"],
    });
    vi.stubGlobal("fetch", stubBackend({ deals: [single], single }));
    render(<DealScreen id="d1" />);

    const masks = await screen.findAllByRole("img", { name: MASK });
    const mask = masks.find((candidate) =>
      candidate.closest(".record-split-head"),
    );
    expect(mask?.closest(".record-split-lines")?.textContent).toContain(
      "Company",
    );
  });
});
