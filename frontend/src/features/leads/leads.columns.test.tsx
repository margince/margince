/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import type { CreateFieldOption } from "../../components/create.fields";
import { armHoverIntent } from "../../design-system/hoverintent-testing";
import { cellShows } from "../../design-system/listgrid.marks";
import { type ListColumn, ListTable } from "../../design-system/listtable";
import { crowdedOut } from "../../design-system/listtable.sizes";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider, translate, useT } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { useCompanyZone } from "../../lib/companyzone";
import { companyNamesAnswer } from "../../testing/companynames.testkit";
import { openViewStep } from "../../testing/listview.testkit";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { phoneRowOf, stubWindowWidth } from "../../testing/phonerow.testkit";
import { leadColumns } from "./leads.columns";

type Lead = components["schemas"]["Lead"];

const lead: Lead = {
  id: "l-1",
  full_name: "Anna Example",
  company_name: "Northwind Traders",
  tags: [{ tag_id: "t-1", name: "Product A", color: "teal" }],
  status: "new",
  score: 0,
  source: "manual",
  captured_by: "human:u1",
  version: 1,
  legal_hold: false,
  writable: true,
  open_task_count: 0,
  created_at: "2026-06-01T00:00:00Z",
  updated_at: "2026-06-01T00:00:00Z",
};

/** Renders one column's cell for `lead`, and hands the column back. */
function Cell({
  columnKey,
  onColumn,
  row = lead,
  partners,
}: Readonly<{
  columnKey: string;
  onColumn: (c: ListColumn<Lead>) => void;
  row?: Lead;
  partners?: readonly CreateFieldOption[];
}>) {
  const t = useT();
  const zone = useCompanyZone();
  const column = leadColumns(t, "en", zone, undefined, partners).find(
    (c) => c.key === columnKey,
  );
  if (!column) throw new Error(`no ${columnKey} column`);
  onColumn(column);
  return <div data-testid="cell">{cellShows(column, row, "table")}</div>;
}

// A reader who may open companies, so a linked company is named by its own name.
const COMPANY_READER: GrantSpec = { lead: ["read"], company: ["read"] };

// The cell sits in a clickable row, as the table draws it. A test can then see
// whether a click inside the cell also opened the row.
function renderCell(
  columnKey: string,
  row?: Lead,
  onRow: () => void = () => undefined,
  partners?: readonly CreateFieldOption[],
): ListColumn<Lead> {
  let found: ListColumn<Lead> | undefined;
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ allow: COMPANY_READER }));
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        {/* biome-ignore lint/a11y/useKeyWithClickEvents: a stand-in for the table row's own click */}
        {/* biome-ignore lint/a11y/noStaticElementInteractions: a stand-in for the table row's own click */}
        <div onClick={onRow}>
          <Cell
            columnKey={columnKey}
            onColumn={(c) => (found = c)}
            row={row}
            partners={partners}
          />
        </div>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  if (!found) throw new Error("column not rendered");
  return found;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the lead table's columns", () => {
  it("say an owed reply in the signal and leave it out of the status", () => {
    const owed = {
      ...lead,
      sla_state: "breached" as const,
      sla_deadline_at: "2000-01-01T00:00:00Z",
    };
    renderCell("nextTask", owed);
    expect(screen.getByTestId("cell").textContent).toMatch(/^Reply overdue/);
    cleanup();
    renderCell("status", owed);
    expect(screen.getByTestId("cell").textContent).toBe("New");
  });

  it("mark a colleague's test in the status cell and in the phone row's words", () => {
    const test = { ...lead, colleague_test_at: "2026-06-02T00:00:00Z" };
    const column = renderCell("status", test);
    expect(screen.getByTestId("cell").textContent).toBe(
      `New${englishCopy["lead.colleagueTest"]}`,
    );
    expect(column.folded?.(test)).toBe(
      `New · ${englishCopy["lead.colleagueTest"]}`,
    );
    expect(column.folded?.(lead)).toBe("New");
  });

  it("order the signal by the next step's due day, and say so", () => {
    const column = renderCell("nextTask");
    expect(column.sort).toBe("next_task_due_at");
    expect(column.sortLabel).toBe(englishCopy["lead.signalSort"]);
  });

  it("give the company a column of its own, sorted by the company the server holds", () => {
    const column = renderCell("company");
    expect(column.sort).toBe("company_name");
    expect(screen.getByTestId("cell").textContent).toBe("Northwind Traders");
  });

  it("open a linked company under its own name, without opening the row", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const url = input instanceof Request ? input.url : String(input);
        const method =
          input instanceof Request ? input.method : (init?.method ?? "GET");
        const reference =
          method === "GET"
            ? companyNamesAnswer(url, { "c-7": "Northwind Holding" })
            : null;
        if (reference) return reference;
        return new Response(
          JSON.stringify({
            data: [{ id: "c-7", display_name: "Northwind Holding" }],
            next_cursor: null,
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }),
    );
    const onRow = vi.fn();
    renderCell("company", { ...lead, company_id: "c-7" }, onRow);
    const link = await screen.findByRole("link", { name: "Northwind Holding" });
    expect(link.getAttribute("href")).toContain("c-7");
    expect(document.querySelector('[title="Northwind Traders"]')).toBeNull();
    fireEvent.click(link);
    expect(onRow).not.toHaveBeenCalled();
  });

  it("show an unlinked company as plain text, with its name on hover", () => {
    renderCell("company");
    expect(screen.queryByRole("link")).toBeNull();
    expect(screen.getByTestId("cell").textContent).toBe("Northwind Traders");
    expect(
      document.querySelector('[title="Northwind Traders"]'),
    ).not.toBeNull();
  });

  // The wire drops a linked company the reader cannot open. So an empty cell
  // may hide one, and never tells a screen reader there is none.
  it("say no company the reader can see, never Not set, for an empty company", () => {
    renderCell("company", { ...lead, company_name: null });
    const cell = screen.getByTestId("cell");
    expect(cell).toHaveTextContent(englishCopy["lead.company.noneVisible"]);
    expect(cell).not.toHaveTextContent(englishCopy["field.unset"]);
    expect(cell).not.toHaveTextContent(englishCopy["state.withheld"]);
  });

  it("name the lead beside its monogram, with no company after it", () => {
    renderCell("name");
    const cell = screen.getByTestId("cell");
    expect(cell.querySelector(".avatar")).toHaveTextContent("AE");
    expect(cell.querySelector(".avatar-row")).toHaveTextContent(
      /^AEAnna Example$/,
    );
    expect(screen.getByRole("time")).toHaveAttribute(
      "datetime",
      lead.created_at,
    );
  });

  it("draw no letters for a lead with neither name nor address", () => {
    renderCell("name", { ...lead, full_name: null, email: null });
    const cell = screen.getByTestId("cell");
    expect(cell.querySelector(".avatar-row")).toHaveTextContent(
      /^Unnamed lead$/,
    );
    expect(cell.querySelector(".avatar")).toBeEmptyDOMElement();
  });

  it("draw the monogram from the address a lead with no name shows", () => {
    renderCell("name", {
      ...lead,
      full_name: null,
      email: "ops@northwind.example",
    });
    const cell = screen.getByTestId("cell");
    expect(cell).toHaveTextContent("ops@northwind.example");
    expect(cell.querySelector(".avatar")).toHaveTextContent(/^ON$/);
  });

  it("fall back from a blank name to the trimmed address", () => {
    renderCell("name", {
      ...lead,
      full_name: " ",
      email: "  buyer@example.test  ",
    });
    expect(screen.getByText("buyer@example.test").textContent).toBe(
      "buyer@example.test",
    );
  });

  it("show the tags a lead is filed under", () => {
    renderCell("tags");
    expect(screen.getByTestId("cell").textContent).toContain("Product A");
  });

  it("print the origin's label in the origin column and sort by it", () => {
    const column = renderCell("origin", {
      ...lead,
      origin: "referral",
      origin_label: "Referral",
    });
    expect(column.sort).toBe("origin");
    expect(screen.getByTestId("cell").textContent).toBe("Referral");
  });

  it("say an unclassified lead has no origin, whatever wrote the row", () => {
    renderCell("origin", {
      ...lead,
      origin: null,
      source: "mirror:csv:pipedrive-export:lead:l-7",
    });
    expect(screen.getByTestId("cell").textContent).toBe("Not set");
  });
});

const PARTNERS: CreateFieldOption[] = [
  { value: "c-9", label: "Referrer GmbH" },
];

// The column names every key leadColumns returns, so a test can see whether
// one is offered at all.
function ColumnKeys({
  partners,
}: Readonly<{ partners?: readonly CreateFieldOption[] }>) {
  const t = useT();
  const zone = useCompanyZone();
  return (
    <div data-testid="keys">
      {leadColumns(t, "en", zone, undefined, partners)
        .map((column) => column.key)
        .join(" ")}
    </div>
  );
}

describe("the referring partner column", () => {
  const showKeys = (partners?: readonly CreateFieldOption[]) =>
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <ColumnKeys partners={partners} />
        </LocaleProvider>
      </QueryClientProvider>,
    );

  it("is offered only once the installation has a partner", () => {
    showKeys(undefined);
    expect(screen.getByTestId("keys").textContent).not.toContain("partner");
    cleanup();
    showKeys([]);
    expect(screen.getByTestId("keys").textContent).not.toContain("partner");
    cleanup();
    showKeys(PARTNERS);
    expect(screen.getByTestId("keys").textContent?.split(" ")).toContain(
      "partner",
    );
  });

  it("names the partner and says a referral still awaits acceptance", () => {
    const referred = { ...lead, partner_company_id: "c-9" };
    renderCell("partner", referred, undefined, PARTNERS);
    expect(screen.getByTestId("cell").textContent).toBe(
      "Referrer GmbHAwaiting acceptance",
    );
    cleanup();
    renderCell(
      "partner",
      { ...referred, partner_accepted_at: "2026-10-01T09:00:00Z" },
      undefined,
      PARTNERS,
    );
    expect(screen.getByTestId("cell").textContent).toBe("Referrer GmbH");
    cleanup();
    renderCell("partner", lead, undefined, PARTNERS);
    expect(screen.getByTestId("cell").textContent).toBe("No partner");
  });
});

describe("the lead score cell", () => {
  it("keeps the score on one line, its dimension and reason in the tip", () => {
    renderCell("score", {
      ...lead,
      score: 72,
      score_reason: "decision_maker_title",
    });
    const score = screen.getByText("72").closest(".readonly-value");
    if (!(score instanceof HTMLElement)) throw new Error("no score anchor");
    expect(score).toHaveAccessibleDescription(
      "Potential 72/100 · Warm · Fit · Decision-maker title",
    );
    expect(score).not.toHaveAttribute("tabindex");
    expect(
      screen.getByText("Potential 72/100 · Warm · Fit · Decision-maker title"),
    ).not.toBeVisible();
    expect(screen.getByTestId("cell").querySelector(".lt-gloss")).toBeNull();
  });

  it("raises the reason as a tip once the pointer settles on the score", async () => {
    const user = userEvent.setup();
    armHoverIntent();
    renderCell("score", {
      ...lead,
      score: 12,
      score_reason: "decision_maker_title",
    });
    await user.hover(screen.getByText("12"));
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Potential 12/100 · Fit · Decision-maker title",
    );
  });

  it("shows zero and explains the absence of signals", () => {
    renderCell("score", { ...lead, score: 0 });
    expect(
      screen.getByRole("img", { name: "Potential 0/100 · No signals" }),
    ).toHaveTextContent("0");
  });

  it("marks an unconfirmed automatic reply score as unset", () => {
    renderCell("score", {
      ...lead,
      assessment_status: "automatic_reply",
      score_reason: "reply",
    });
    expect(screen.getByTestId("cell")).toHaveTextContent(
      englishCopy["field.unset"],
    );
  });

  it("keeps a computed 0 its factors net to, and a 0 set by hand", () => {
    renderCell("score", {
      ...lead,
      score: 0,
      score_reason: "low_intent_source",
    });
    expect(
      screen.getByTestId("cell").querySelector(".lead-score-mark"),
    ).toHaveTextContent(/^0$/);
    cleanup();
    renderCell("score", {
      ...lead,
      score: 0,
      score_override_reason: "Bought from a competitor last week.",
    });
    expect(
      screen.getByTestId("cell").querySelector(".lead-score-mark"),
    ).toHaveTextContent(/^0$/);
  });
});

describe("the lead table's default columns", () => {
  function Table() {
    const t = useT();
    const zone = useCompanyZone();
    return (
      <ListTable
        rows={[lead]}
        columns={leadColumns(t, "en", zone, undefined, PARTNERS)}
        rowKey={(row) => row.id}
        unit="leads"
      />
    );
  }

  it("draws the columns a 1440px window fits and offers the rest under View", async () => {
    const user = userEvent.setup();
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <Table />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    expect(
      within(screen.getByRole("table"))
        .getAllByRole("columnheader")
        .map((cell) => cell.textContent),
    ).toEqual([
      "Name",
      "Company",
      "Potential",
      "Status",
      "Assessment",
      "Signal",
      "Owner",
      "Created",
    ]);
    const score = document.querySelectorAll(".lt-table col")[2];
    expect(score).toHaveStyle({ width: "80px" });
    const step = within(await openViewStep(user, "Columns"));
    for (const offered of [
      "Last activity",
      "Origin",
      "Referred by partner",
      "Tags",
    ]) {
      expect(step.getByRole("checkbox", { name: offered })).not.toBeChecked();
    }
  });
});

describe("a lead's row on a phone", () => {
  function LeadTable({ rows }: Readonly<{ rows: readonly Lead[] }>) {
    const t = useT();
    const zone = useCompanyZone();
    return (
      <ListTable
        rows={rows}
        columns={leadColumns(t, "en", zone, undefined)}
        rowKey={(row) => row.id}
        unit="leads"
      />
    );
  }

  function renderTable(rows: readonly Lead[]) {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    client.setQueryData(["me"], meFixture({ allow: COMPANY_READER }));
    render(
      <QueryClientProvider client={client}>
        <LocaleProvider initial="en">
          <LeadTable rows={rows} />
        </LocaleProvider>
      </QueryClientProvider>,
    );
  }

  it("ends line one in the score, then company, status and the signal", async () => {
    stubWindowWidth(390);
    renderTable([
      {
        ...lead,
        status: "engaged",
        score: 72,
        next_task_subject: "Send the price sheet",
        open_task_count: 2,
      },
    ]);
    const row = await phoneRowOf("Anna Example");
    expect(row.end[0]).toMatch(/^72/);
    expect(row.caption).toEqual([
      "Northwind Traders",
      "Engaged",
      "Send the price sheet",
    ]);
    expect(row.row).not.toHaveTextContent("2 open tasks");
  });

  it("leaves out a missing company and a signal it does not have", async () => {
    stubWindowWidth(390);
    renderTable([{ ...lead, company_name: null }]);
    const row = await phoneRowOf("Anna Example");
    expect(row.caption).toEqual(["New"]);
    expect(row.end[0]).toMatch(/^0/);
    expect(row.row).not.toHaveTextContent(englishCopy["lead.noNextTask"]);
  });

  it("reads the status and the assessment as words among the facts", async () => {
    stubWindowWidth(390);
    renderTable([
      {
        ...lead,
        assessment_status: "review",
        next_task_subject: "Follow up with the new lead",
      },
    ]);
    const row = await phoneRowOf("Anna Example");
    expect(row.caption).toEqual([
      "Northwind Traders",
      "New",
      englishCopy["lead.assessment.review"],
      "Follow up with the new lead",
    ]);
    const caption = row.row.querySelector('td[data-phone="caption"]');
    expect(caption?.querySelector(".badge, .cell-stack")).toBeNull();
  });

  it("names a linked company as words, not as a second link in the row", async () => {
    stubWindowWidth(390);
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async (input: RequestInfo | URL) =>
          companyNamesAnswer(
            input instanceof Request ? input.url : String(input),
            { "c-7": "Northwind Holding" },
          ) ?? new Response("{}", { status: 404 }),
      ),
    );
    renderTable([{ ...lead, company_id: "c-7" }]);
    await screen.findByText("Northwind Holding");
    const row = await phoneRowOf("Anna Example");
    expect(row.caption).toEqual(["Northwind Holding", "New"]);
    expect(
      screen.queryByRole("link", { name: "Northwind Holding" }),
    ).toBeNull();
  });

  it("draws no due column on a wide screen", () => {
    stubWindowWidth(1440);
    renderTable([lead]);
    expect(screen.queryByRole("columnheader", { name: "Due date" })).toBeNull();
  });
});

describe("the lead's assessment", () => {
  it("keeps an outbound prospect in its list when a first reply is due", () => {
    renderCell("assessment", {
      ...lead,
      lead_flow: "outbound",
      reply_due: true,
      assessment_status: "review",
    });
    expect(screen.getByTestId("cell")).toHaveTextContent(
      englishCopy["lead.replyDue"],
    );
  });

  it("keeps delivery failures visible despite a reply flag", () => {
    renderCell("assessment", {
      ...lead,
      reply_due: true,
      assessment_status: "delivery_failed",
    });
    expect(screen.getByTestId("cell")).toHaveTextContent(
      englishCopy["lead.assessment.failed"],
    );
  });

  it("has a column of its own, apart from the stage and the reason", () => {
    const row: Lead = {
      ...lead,
      assessment_status: "waiting",
      assessment_reason: "The team sent the requested quote.",
    };
    renderCell("status", row);
    expect(screen.getByTestId("cell").textContent).toBe("New");
    cleanup();
    renderCell("assessment", row);
    expect(screen.getByTestId("cell").textContent).toBe(
      englishCopy["lead.assessment.waiting"],
    );
    cleanup();
    renderCell("nextTask", row);
    expect(screen.getByTestId("cell").textContent).toBe(
      "The team sent the requested quote.",
    );
  });

  it("leaves the signal one line: a promised task, not the word over it", () => {
    renderCell("nextTask", {
      ...lead,
      assessment_status: "waiting",
      next_task_subject: "Send the diagram",
    });
    const cell = screen.getByTestId("cell");
    expect(cell.textContent).toBe("Send the diagram");
    expect(cell.querySelector(".cell-stack, .badge")).toBeNull();
  });

  it("marks a lead with none, and a closed lead, as not set", () => {
    renderCell("assessment");
    expect(screen.getByTestId("cell")).toHaveTextContent(
      englishCopy["field.unset"],
    );
    cleanup();
    renderCell("assessment", {
      ...lead,
      assessment_status: "review",
      archived_at: "2026-07-01T00:00:00Z",
    });
    expect(screen.getByTestId("cell")).toHaveTextContent(
      englishCopy["field.unset"],
    );
  });

  // The other default columns' minimums sum to 910px: there the table still fits unscrolled.
  it("gives way first when the default columns would not fit", () => {
    const columns = leadColumns(
      (key) => translate("en", key),
      "en",
      UTC_ZONE,
      undefined,
    );
    // The signal counts the 180px its short values take before the name grows.
    expect(crowdedOut(columns, 950)).toEqual(["assessment"]);
    expect(crowdedOut(columns, 1070)).toEqual([]);
  });
});
