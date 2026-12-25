/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../../i18n";
import { en } from "../../../i18n/en";
import { AttentionProvider, useAttention } from "../../../lib/attention";
import { CoverageExplorer } from "./coverageexplorer";

// The grid exists to answer "where are we thin" without becoming a contact ×
// every-colleague matrix, and to never let a blank cell mean two things.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function stubGraph(dropped = 0) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({
            nodes: [
              { id: "u-1", kind: "user", label: "Mira", root: false },
              { id: "p-1", kind: "contact", label: "Dana Buyer", root: false },
              // No edge names Sam: the grid must still show a contact nobody wrote to.
              { id: "p-2", kind: "contact", label: "Sam Silent", root: false },
            ],
            edges: [
              {
                from: "u-1",
                to: "p-1",
                kind: "in_contact_with",
                strength: 90,
                strength_bucket: "strong",
              },
            ],
            groups_omitted: [],
            dropped_count: dropped,
          }),
          { status: 200, headers: { "content-type": "application/json" } },
        ),
    ),
  );
}

function show(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

// Takes the test's session: userEvent.setup() runs once per test.
async function open(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    screen.getByRole("button", { name: en["acctCoverage.open"] }),
  );
}

describe("comparing the colleagues a reader chooses", () => {
  it("reads a cell with no connection as Untried, not as a blank", async () => {
    const user = userEvent.setup();
    stubGraph();
    show(<CoverageExplorer companyId="o-1" />);
    await open(user);

    // Sam Silent has no edge. A blank or a cold band would not say that.
    expect(await screen.findByText("Sam Silent")).toBeTruthy();
    expect(screen.getByText("Untried")).toBeTruthy();
  });

  // The narrow layout can only label a cell that carries its column's colleague.
  it("carries each column's colleague on the cell, so a narrow layout can label it", async () => {
    const user = userEvent.setup();
    stubGraph();
    show(<CoverageExplorer companyId="o-1" />);
    await open(user);
    await screen.findByText("Sam Silent");

    // Queried from the document: the explorer opens in a dialog, which the
    // design system renders outside the caller's container.
    const labels = Array.from(document.querySelectorAll("td[data-label]")).map(
      (cell) => cell.getAttribute("data-label"),
    );
    expect(labels.length).toBeGreaterThan(0);
    // Every cell, not merely some: one unlabelled cell is one a phone reader
    // cannot attribute to anybody.
    expect(labels.every(Boolean)).toBe(true);
    expect(labels).toContain("Mira");
  });

  it("offers only colleagues who have actually reached this account", async () => {
    const user = userEvent.setup();
    stubGraph();
    show(<CoverageExplorer companyId="o-1" />);
    await open(user);

    // A colleague with no edge to this account gets no column to rule out.
    expect(await screen.findByRole("button", { name: "Mira" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Nobody" })).toBeNull();
  });

  it("says a grid built from a capped read may be short", async () => {
    const user = userEvent.setup();
    stubGraph(7);
    show(<CoverageExplorer companyId="o-1" />);
    await open(user);

    // "No connection" and "the read stopped short" are different claims, and a
    // reader told nobody covers a contact would stop looking.
    expect(await screen.findByText(/partial read/)).toBeTruthy();
  });

  it("filters the contact rows without touching the columns", async () => {
    const user = userEvent.setup();
    stubGraph();
    show(<CoverageExplorer companyId="o-1" />);
    await open(user);
    await screen.findByText("Dana Buyer");

    await user.type(
      screen.getByRole("searchbox", { name: en["acctCoverage.findContact"] }),
      "Sam",
    );
    expect(screen.queryByText("Dana Buyer")).toBeNull();
    expect(screen.getByText("Sam Silent")).toBeTruthy();
  });

  // One column per colleague runs past the panel, so the columns past its edge
  // need a scroll box that the keyboard can reach.
  it("draws the matrix inside the shared scroll box", async () => {
    const user = userEvent.setup();
    stubGraph();
    show(<CoverageExplorer companyId="o-1" />);
    await open(user);
    await screen.findByText("Sam Silent");

    // Queried from the document: the explorer opens in a dialog, which the
    // design system renders outside the caller's container.
    const table = document.querySelector("table.coverage-table");
    expect(table).not.toBeNull();
    expect(table?.closest(".table-scroll")).not.toBeNull();
  });
});

describe("a coverage read that failed", () => {
  it("names the failure with the server's cause, and Retry reads again", async () => {
    const user = userEvent.setup();
    const read = vi.fn(
      async () =>
        new Response(
          JSON.stringify({
            title: "Unavailable",
            status: 503,
            detail: "The graph store is restarting.",
          }),
          {
            status: 503,
            headers: { "content-type": "application/problem+json" },
          },
        ),
    );
    vi.stubGlobal("fetch", read);
    show(<CoverageExplorer companyId="o-1" />);
    await open(user);

    const alert = await screen.findByRole("alert");
    expect(alert.textContent).toContain(en["acctCoverage.loadFailed"]);
    expect(alert.textContent).toContain("The graph store is restarting.");
    expect(screen.queryByText(en["acctCoverage.noneAtAll"])).toBeNull();
    const before = read.mock.calls.length;
    await user.click(screen.getByRole("button", { name: en["common.retry"] }));
    expect(read.mock.calls.length).toBeGreaterThan(before);
  });
});

type Band = "strong" | "moderate" | "weak" | "none";

const colleague = (id: string, label: string) => ({
  id,
  kind: "user",
  label,
  root: false,
});
const contact = (id: string, label: string) => ({
  id,
  kind: "contact",
  label,
  root: false,
});
const reached = (from: string, to: string, strength_bucket?: Band) => ({
  from,
  to,
  kind: "in_contact_with",
  strength_bucket,
});

function stubBody(body: unknown) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "content-type": "application/json" },
        }),
    ),
  );
}

const columns = () =>
  screen
    .getAllByRole("columnheader")
    .slice(1)
    .map((header) => header.textContent);

const toggle = (name: string) => screen.getByRole("button", { name });

async function openOn(body: unknown) {
  const user = userEvent.setup();
  stubBody(body);
  show(<CoverageExplorer companyId="o-1" />);
  await open(user);
  return user;
}

describe("a graph with nothing to compare", () => {
  it("says no colleague has reached the company", async () => {
    await openOn({ nodes: [contact("p-1", "Dana Buyer")], edges: [] });

    expect(await screen.findByText(en["acctCoverage.noneAtAll"])).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
  });

  it.each([
    ["capped", { dropped_count: 3 }],
    ["partly withheld", { groups_omitted: ["deals"] }],
  ])(
    "does not claim nobody is connected when the read was %s",
    async (_how, gap) => {
      await openOn({ nodes: [], edges: [], ...gap });

      expect(
        await screen.findByText(en["acctCoverage.noneButPartial"]),
      ).toBeTruthy();
      expect(screen.queryByText(en["acctCoverage.noneAtAll"])).toBeNull();
    },
  );

  it("says the data did not load when the answer holds no graph", async () => {
    await openOn({});

    expect(await screen.findByText(en["state.unavailable"])).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
  });
});

describe("which colleagues get a column", () => {
  it("puts the widest coverage first and breaks ties by name", async () => {
    await openOn({
      nodes: [
        colleague("u-z", "Zoe"),
        colleague("u-b", "Ben"),
        colleague("u-a", "Ada"),
        contact("p-1", "Dana Buyer"),
        contact("p-2", "Sam Silent"),
      ],
      edges: [
        reached("u-b", "p-1", "weak"),
        reached("u-a", "p-1", "weak"),
        reached("u-z", "p-1", "weak"),
        reached("u-z", "p-2", "weak"),
      ],
    });
    await screen.findByRole("table");

    expect(columns()).toEqual(["Zoe", "Ada", "Ben"]);
  });

  it("ignores links that are not contact with this account, and unnamed senders", async () => {
    await openOn({
      nodes: [
        colleague("u-1", "Mira"),
        colleague("u-2", "Owen"),
        colleague("u-3", "Elsa"),
        contact("p-1", "Dana Buyer"),
      ],
      edges: [
        reached("u-1", "p-1", "strong"),
        { from: "u-2", to: "p-1", kind: "owns" },
        reached("u-3", "p-elsewhere", "strong"),
        reached("u-unsent", "p-1", "strong"),
      ],
    });
    await screen.findByRole("table");

    expect(columns()).toEqual(["Mira"]);
    expect(screen.queryByRole("button", { name: "Owen" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Elsa" })).toBeNull();
  });

  it("words each cell by its band, and a link with no band as Untried", async () => {
    await openOn({
      nodes: [
        colleague("u-1", "Mira"),
        contact("p-1", "Dana Buyer"),
        contact("p-2", "Otto Fischer"),
        contact("p-3", "Sam Silent"),
      ],
      edges: [
        reached("u-1", "p-1", "strong"),
        reached("u-1", "p-2", "weak"),
        reached("u-1", "p-3"),
      ],
    });
    await screen.findByRole("table");

    expect(
      screen
        .getAllByRole("cell", { name: "Mira" })
        .map((cell) => cell.textContent),
    ).toEqual([
      en["co.routeIn.bandBadge.strong"],
      en["co.routeIn.bandBadge.faint"],
      en["acctCoverage.untried"],
    ]);
  });
});

const crowd = ["Ada", "Ben", "Cem", "Dee", "Eli", "Fay", "Gus", "Hal", "Ida"];
const crowded = {
  nodes: [
    ...crowd.map((name) => colleague(`u-${name}`, name)),
    contact("p-1", "Dana Buyer"),
  ],
  edges: crowd.map((name) => reached(`u-${name}`, "p-1", "weak")),
};

describe("choosing the columns", () => {
  it("opens on four colleagues and adds or removes the one pressed", async () => {
    const user = await openOn(crowded);
    await screen.findByRole("table");
    expect(columns()).toEqual(["Ada", "Ben", "Cem", "Dee"]);
    expect(toggle("Eli").getAttribute("aria-pressed")).toBe("false");

    await user.click(toggle("Eli"));
    expect(columns()).toEqual(["Ada", "Ben", "Cem", "Dee", "Eli"]);
    expect(toggle("Eli").getAttribute("aria-pressed")).toBe("true");

    await user.click(toggle("Ben"));
    expect(columns()).toEqual(["Ada", "Cem", "Dee", "Eli"]);
  });

  it("stops at eight columns, says why, and frees a place on deselect", async () => {
    const user = await openOn(crowded);
    await screen.findByRole("table");
    const capped = en["acctCoverage.columnCap"].replace("{cap}", "8");
    expect(screen.queryByText(capped)).toBeNull();

    for (const name of ["Eli", "Fay", "Gus", "Hal"]) {
      await user.click(toggle(name));
    }
    expect(columns()).toHaveLength(8);
    expect(screen.getByText(capped)).toBeTruthy();
    expect(toggle("Ida").hasAttribute("disabled")).toBe(true);
    expect(toggle("Ada").hasAttribute("disabled")).toBe(false);

    await user.click(toggle("Ada"));
    expect(screen.queryByText(capped)).toBeNull();
    expect(toggle("Ida").hasAttribute("disabled")).toBe(false);
  });

  it("tells the chrome how many colleagues the reader has chosen", async () => {
    function Chrome() {
      return <output>{useAttention()?.label}</output>;
    }
    const user = userEvent.setup();
    stubBody(crowded);
    show(
      <AttentionProvider>
        <CoverageExplorer companyId="o-1" />
        <Chrome />
      </AttentionProvider>,
    );
    await open(user);
    await screen.findByRole("table");

    await user.click(toggle("Eli"));

    expect(
      screen.getByText(en["attention.selected"].replace("{n}", "5")),
    ).toBeTruthy();
  });

  it("closes on Escape and offers the grid again on reopening", async () => {
    const user = await openOn(crowded);
    await screen.findByRole("table");

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
    await open(user);

    expect(within(screen.getByRole("dialog")).getByRole("table")).toBeTruthy();
  });
});

describe("finding a contact that is not there", () => {
  it("says nothing matches rather than leaving an empty table", async () => {
    const user = await openOn(crowded);
    await screen.findByRole("table");
    expect(screen.queryByText(en["acctCoverage.noMatch"])).toBeNull();

    await user.type(
      screen.getByRole("searchbox", { name: en["acctCoverage.findContact"] }),
      "zzz",
    );

    expect(screen.getByText(en["acctCoverage.noMatch"])).toBeTruthy();
    expect(screen.queryByText("Dana Buyer")).toBeNull();
  });
});
