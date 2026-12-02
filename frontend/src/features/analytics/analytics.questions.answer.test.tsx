// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { ProblemError } from "../../lib/problem";
import { meFixture } from "../../testing/mefixture";
import { AnswerTable, type ExplainSource } from "./analytics.questions.answer";
import { QuestionFailure } from "./analytics.questions.failure";
import {
  ANSWER,
  EXPLANATION,
  QUERY,
  refusal,
  SCHEMA,
  STAGES,
  USERS,
  WITHHELD_ANSWER,
} from "./analytics.questions.testkit";
import type {
  AnalyticsAnswer,
  AnalyticsQuery,
} from "./analytics.questions.vocab";
import { render } from "./analytics.testkit";

function jsonResponse(body: unknown) {
  return new Response(JSON.stringify(body), {
    headers: { "Content-Type": "application/json" },
  });
}

type Asked = { url: string; body: unknown };

function stubServer(
  explanation: unknown = EXPLANATION,
  schema: unknown = SCHEMA,
): Asked[] {
  const asked: Asked[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = String(request ? request.url : input);
      if (url.includes("/explain")) {
        const body = request
          ? await request.json()
          : JSON.parse(String(init?.body));
        asked.push({ url, body });
        return jsonResponse(explanation);
      }
      if (url.includes("/analytics/schema")) return jsonResponse(schema);
      if (url.endsWith("/me"))
        return jsonResponse(meFixture({ rowScope: "all" }));
      if (url.includes("/stages")) return jsonResponse(STAGES);
      if (url.includes("/users")) return jsonResponse(USERS);
      return jsonResponse({ data: [], page: { next_cursor: null } });
    }),
  );
  return asked;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function renderAnswer(
  answer: AnalyticsAnswer = ANSWER,
  query: AnalyticsQuery = QUERY,
  source: ExplainSource = { kind: "query", query },
) {
  render(
    <AnswerTable
      query={query}
      answer={answer}
      baseCurrency="EUR"
      source={source}
    />,
  );
}

const bodyRows = () => screen.getAllByRole("row").slice(1);

describe("the answer table", () => {
  it("names stages, formats money in the row's currency and says an unset group is unset", async () => {
    stubServer();
    renderAnswer();
    expect(await screen.findByText("Qualified")).toBeTruthy();
    expect(screen.getByText("€862,000")).toBeTruthy();
    expect(within(bodyRows()[2]).getByText("US$125,000")).toBeTruthy();
    expect(within(bodyRows()[2]).getByText("Not set")).toBeTruthy();
  });

  // The server withholds a total past 2^53 and names it. The cell says so
  // rather than drawing a blank or a wrong figure.
  it("says a total past the exact range is too large to show", async () => {
    stubServer();
    const [first, ...rest] = ANSWER.rows;
    renderAnswer({
      ...ANSWER,
      rows: [
        {
          ...first,
          sum_amount_minor: null,
          _out_of_range: ["sum_amount_minor"],
        },
        ...rest,
      ],
    });
    await screen.findByText("Qualified");
    expect(
      within(bodyRows()[0]).getByText(englishCopy["format.tooLargeExact"]),
    ).toBeTruthy();
    expect(within(bodyRows()[2]).getByText("US$125,000")).toBeTruthy();
  });

  it("counts every withheld group in one closing row, never as zeros", async () => {
    stubServer();
    renderAnswer(WITHHELD_ANSWER);
    await screen.findByText("Qualified");
    const rows = bodyRows();
    expect(rows).toHaveLength(3);
    expect(rows[0].textContent).toContain("Qualified");
    expect(rows[1].textContent).toContain("Proposal");
    const withheld = rows[2];
    expect(withheld.textContent).toBe("3 groups withheld");
    expect(
      screen.getByText(englishCopy["analytics.q.withheldTitle"]),
    ).toBeTruthy();
    expect(
      within(withheld).queryByRole("button", { name: /Explain/ }),
    ).toBeNull();
  });

  it("says how many records a group needs, from the floor that judged the answer", async () => {
    stubServer();
    renderAnswer({ ...WITHHELD_ANSWER, floor: 7 });
    expect(
      await screen.findByText("A group shows from 7 records."),
    ).toBeTruthy();
  });

  it("names no number for an answer that carries no floor", async () => {
    stubServer();
    renderAnswer(WITHHELD_ANSWER);
    await screen.findByText(englishCopy["analytics.q.withheldTitle"]);
    expect(screen.queryByText(/A group shows from/)).toBeNull();
  });

  it("says a group value in the words the product already uses", async () => {
    stubServer();
    renderAnswer(
      {
        ...ANSWER,
        columns: ["status", "count"],
        rows: [
          { status: "won", count: 4, _withheld: false },
          { status: "open", count: 9, _withheld: false },
        ],
      },
      { ...QUERY, group_by: ["status"], measures: [{ fn: "count" }] },
    );
    expect(await screen.findByText("Won")).toBeTruthy();
    expect(screen.getByText("Open")).toBeTruthy();
  });

  it("marks a converted sum that leaves deals out and says why", async () => {
    stubServer();
    const coverage = (partial: boolean) => ({
      aggregates: ["base"],
      partial,
      no_value_deals: partial ? 2 : 0,
      no_rate_deals: partial ? 1 : 0,
      missing_currencies: partial ? ["JPY"] : [],
    });
    renderAnswer(
      {
        ...ANSWER,
        columns: ["stage_id", "base"],
        rows: [
          { stage_id: null, base: 528_000, _coverage: coverage(true) },
          { stage_id: "s-2", base: null, _coverage: coverage(true) },
          { stage_id: "s-3", base: 1_000, _coverage: coverage(false) },
        ],
      },
      {
        ...QUERY,
        group_by: ["stage_id"],
        measures: [{ fn: "sum", field: "amount_base_minor", as: "base" }],
      },
    );
    await screen.findByRole("table");
    const rows = bodyRows();
    expect(rows[0].textContent).toContain("Partial");
    expect(rows[0].textContent).toContain("1 deal has no exchange rate (JPY)");
    expect(rows[0].textContent).toContain("2 deals have no value");
    expect(rows[1].textContent).toContain("Partial");
    expect(rows[2].textContent).not.toContain("Partial");
  });

  it("gives no figure for native amounts summed across currencies", async () => {
    stubServer();
    renderAnswer(
      {
        ...ANSWER,
        columns: ["stage_id", "count", "sum_amount_minor"],
        rows: ANSWER.rows.map(({ currency: _dropped, ...row }) => row),
      },
      { ...QUERY, group_by: ["stage_id"] },
    );
    await screen.findByText("Qualified");
    expect(
      screen.getAllByText(englishCopy["analytics.q.mixedCurrencies"]),
    ).toHaveLength(3);
    expect(
      screen.getByText(englishCopy["analytics.q.mixedTitle"]),
    ).toBeTruthy();
  });

  it("says only the first groups are shown when the answer reaches the limit", async () => {
    stubServer();
    renderAnswer(ANSWER, { ...QUERY, limit: 3 });
    expect(
      await screen.findByText(
        "Only the first 3 groups are shown. Add a filter to narrow the question.",
      ),
    ).toBeTruthy();
  });

  it("says there is nothing when no record matches", async () => {
    stubServer();
    renderAnswer({ ...ANSWER, rows: [] });
    expect(
      await screen.findByText(englishCopy["analytics.q.empty"]),
    ).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
  });
});

describe("a company named by the answer", () => {
  it("reads its name off the answer's labels, with no request per id", async () => {
    stubServer();
    const fetched = vi.mocked(fetch);
    renderAnswer(
      {
        ...ANSWER,
        columns: ["company_id", "count"],
        rows: [
          { company_id: "c-1", count: 4, _withheld: false },
          { company_id: "c-2", count: 2, _withheld: false },
        ],
        labels: { company_id: { "c-1": "Brandt Maschinenbau" } },
      },
      { ...QUERY, group_by: ["company_id"], measures: [{ fn: "count" }] },
    );
    expect(await screen.findByText("Brandt Maschinenbau")).toBeTruthy();
    // Unnamed for this reader: the id stands, shortened.
    expect(screen.getByText("c-2…")).toBeTruthy();
    const companyReads = fetched.mock.calls.filter(([input]) =>
      String(input instanceof Request ? input.url : input).includes(
        "/companies/",
      ),
    );
    expect(companyReads).toEqual([]);
  });
});

describe("a row's drill-down", () => {
  it("asks for the cell by its group keys in the question's order, null included", async () => {
    const user = userEvent.setup();
    const asked = stubServer();
    renderAnswer();
    await user.click(
      await screen.findByRole("button", { name: "Explain Not set, USD" }),
    );
    const dialog = await screen.findByRole("dialog");
    await within(dialog).findByText("€42,000");
    expect(asked).toEqual([
      {
        url: expect.stringContaining("/analytics/explain"),
        body: { query: QUERY, group: [null, "USD"] },
      },
    ]);
  });

  it("names records from the answer itself, reading nothing per row", async () => {
    const user = userEvent.setup();
    stubServer();
    const fetched = vi.mocked(fetch);
    renderAnswer();
    await user.click(
      await screen.findByRole("button", { name: "Explain Qualified, EUR" }),
    );
    const dialog = await screen.findByRole("dialog");
    await within(dialog).findByText("Fleet retrofit");
    const headers = within(dialog)
      .getAllByRole("columnheader")
      .map((cell) => cell.textContent);
    expect(headers[0]).toBe("Record");
    expect(headers).not.toContain("ID");
    const recordReads = fetched.mock.calls.filter(([input]) =>
      /\/(deals|leads|projects)\//.test(
        String(input instanceof Request ? input.url : input),
      ),
    );
    expect(recordReads).toEqual([]);
  });

  it("keeps a short id for a record the reader may not name", async () => {
    const user = userEvent.setup();
    stubServer({
      ...EXPLANATION,
      rows: [
        EXPLANATION.rows[0],
        { ...EXPLANATION.rows[1], id: "0199aa11-2222", label: undefined },
      ],
    });
    renderAnswer();
    await user.click(
      await screen.findByRole("button", { name: "Explain Qualified, EUR" }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByText("0199aa11…")).toBeTruthy();
    expect(
      within(dialog).getByRole("columnheader", { name: "ID" }),
    ).toBeTruthy();
  });

  it("reads a saved run's cell through the run, never the question", async () => {
    const user = userEvent.setup();
    const asked = stubServer();
    renderAnswer(ANSWER, QUERY, { kind: "run", runId: "run-1" });
    await user.click(
      await screen.findByRole("button", { name: "Explain Qualified, EUR" }),
    );
    await screen.findByRole("dialog");
    expect(asked[0]).toEqual({
      url: expect.stringContaining("/analytics/runs/run-1/cells/explain"),
      body: { group: ["s-qual", "EUR"] },
    });
  });

  it("says a withheld cell is withheld and a capped one is capped", async () => {
    const user = userEvent.setup();
    stubServer({ ...EXPLANATION, withheld: true, rows: [] });
    renderAnswer();
    await user.click(
      await screen.findByRole("button", { name: "Explain Qualified, EUR" }),
    );
    expect(
      await screen.findByText(englishCopy["analytics.q.explainWithheld"]),
    ).toBeTruthy();
    cleanup();

    stubServer({ ...EXPLANATION, truncated: true });
    renderAnswer();
    await user.click(
      await screen.findByRole("button", { name: "Explain Qualified, EUR" }),
    );
    expect(
      await screen.findByText(
        "Showing the first 2 records. The group holds more.",
      ),
    ).toBeTruthy();
  });

  it("closes on Escape and hands focus back to the row", async () => {
    const user = userEvent.setup();
    stubServer();
    renderAnswer();
    const trigger = await screen.findByRole("button", {
      name: "Explain Qualified, EUR",
    });
    await user.click(trigger);
    await screen.findByRole("dialog");
    await user.keyboard("{Escape}");
    await vi.waitFor(() => expect(document.activeElement).toBe(trigger));
  });
});

describe("a question that was not answered", () => {
  it("leads a refusal with the suggestion, as guidance rather than an error", () => {
    render(
      <QuestionFailure
        error={
          new ProblemError(
            refusal(
              "privacy",
              "every group would describe fewer than five records",
              "group by stage_id alone",
            ),
          )
        }
      />,
    );
    const note = screen.getByRole("status");
    expect(note.textContent).toContain("group by stage_id alone");
    expect(note.textContent).toContain(
      englishCopy["analytics.q.refusal.privacy"],
    );
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("heads the refusal in the reader's language, never the engine's English", () => {
    render(
      <QuestionFailure
        error={
          new ProblemError(
            refusal("privacy", "too few records", "group by stage_id alone"),
          )
        }
      />,
    );
    const heading = document.querySelector(".callout-title");
    expect(heading?.textContent).toBe(
      englishCopy["analytics.q.refusal.privacy"],
    );
  });

  it("words a measure across currencies with the builder's field names", () => {
    const problem = refusal(
      "invalid",
      'sum of "amount_minor" would add amounts in different currencies into one number with no unit',
      "group by currency or filter currency to one currency, or measure amount_base_minor, which is converted to the base currency",
    );
    render(
      <QuestionFailure
        error={
          new ProblemError({
            ...problem,
            details: {
              ...problem.details,
              reason: "mixed_currency",
              params: {
                fn: "sum",
                field: "amount_minor",
                by: "currency",
                base: "amount_base_minor",
              },
            },
          })
        }
      />,
    );
    const note = screen.getByRole("status").textContent ?? "";
    expect(note).toContain(
      "Sum (Amount) would add amounts in different currencies into one number.",
    );
    expect(note).toContain(
      "Group by “Currency”, filter “Currency” to one currency, or choose “Converted amount”, which is converted to the base currency.",
    );
    expect(note).not.toMatch(/amount_minor|amount_base_minor/);
  });

  it("reads each refusal kind in its own words", () => {
    for (const [kind, words] of [
      ["invalid", "This question cannot be answered as asked."],
      [
        "unsupported",
        "This question cannot be answered with what is available to you.",
      ],
    ]) {
      render(
        <QuestionFailure
          error={new ProblemError(refusal(kind, "message", "try this"))}
        />,
      );
      expect(screen.getByRole("status").textContent).toContain(words);
      cleanup();
    }
  });

  it("falls back to the permission line for a 403", () => {
    render(
      <QuestionFailure
        error={
          new ProblemError({
            status: 403,
            code: "permission_denied",
            detail: "scope outside your lens",
          })
        }
      />,
    );
    expect(screen.getByRole("alert").textContent).not.toContain("lens");
  });
});

describe("a converted amount with no base currency", () => {
  it("reads as no amount and says why, not as mixed currencies", async () => {
    stubServer();
    render(
      <AnswerTable
        query={{
          ...QUERY,
          group_by: ["stage_id"],
          measures: [{ fn: "sum", field: "amount_base_minor" }],
        }}
        answer={{
          ...ANSWER,
          columns: ["stage_id", "sum_amount_base_minor"],
          rows: [
            { stage_id: "s-qual", sum_amount_base_minor: 5, _withheld: false },
          ],
        }}
        baseCurrency={null}
        source={{ kind: "query", query: QUERY }}
      />,
    );
    expect(await screen.findByText("No amount")).toBeTruthy();
    expect(
      screen.getByText(englishCopy["analytics.noBaseCurrencyWhy"]),
    ).toBeTruthy();
    expect(
      screen.queryByText(englishCopy["analytics.q.mixedCurrencies"]),
    ).toBeNull();
  });
});

it("keeps the answer’s conversion frame when the page currency differs", async () => {
  stubServer();
  renderAnswer(
    {
      ...ANSWER,
      columns: ["stage_id", "sum_amount_base_minor"],
      rows: [
        { stage_id: "s-qual", sum_amount_base_minor: 100000, _withheld: false },
      ],
      base_currency: "USD",
      rate_date: "2026-08-12T10:00:00Z",
      excluded_by_permission: 7,
    },
    {
      ...QUERY,
      group_by: ["stage_id"],
      measures: [{ fn: "sum", field: "amount_base_minor" }],
    },
  );
  expect(await screen.findByText(/USD.*12/)).toBeTruthy();
  expect(screen.getByText("US$1,000")).toBeTruthy();
  expect(screen.getByText(/7 records are left out/)).toBeTruthy();
});

// Which measure is money is the schema's to say. An amount under a name with
// no `_minor` reads as money, and a `_minor` name the server does not mark
// reads as a number.
it("reads money from the schema's mark, never from a field's name", async () => {
  const entity = {
    name: QUERY.entity,
    group_by: ["stage_id"],
    measures: ["deal_value", "legacy_minor"],
    money: { deal_value: "row_currency" },
  };
  stubServer(EXPLANATION, { version: "v1", entities: [entity] });
  renderAnswer(
    {
      ...ANSWER,
      columns: ["stage_id", "currency", "sum_deal_value", "sum_legacy_minor"],
      rows: [
        {
          stage_id: "s-qual",
          currency: "USD",
          sum_deal_value: 100000,
          sum_legacy_minor: 250000,
          _withheld: false,
        },
      ],
    },
    {
      ...QUERY,
      group_by: ["stage_id", "currency"],
      measures: [
        { fn: "sum", field: "deal_value" },
        { fn: "sum", field: "legacy_minor" },
      ],
    },
  );
  const row = (await screen.findAllByRole("row"))[1];
  expect(await within(row).findByText("US$1,000")).toBeTruthy();
  expect(within(row).getByText("250,000")).toBeTruthy();
});
