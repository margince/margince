/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  type Company,
  type Company360,
  company,
  emptyPage,
  jsonResponse,
  renderCompany,
  renderSuggestions,
  stub,
  view,
} from "./company360.testkit";

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
});

// The sections these tests build fixtures for, named once. A standalone fixture
// gets no contextual type from `view()`, so its enums widen to `string` and go
// unchecked. That lets a shape drift off the contract while every test passes.
type StateStrip360 = NonNullable<Company360["state_strip"]>;

// The About reading of the stage, the one place it is edited from: the header
// draws no lifecycle control. An unassessed stage draws no row.
async function lifecycleRowAbsent() {
  const about = await screen.findByRole("region", { name: "About" });
  expect(within(about).queryByText("Lifecycle", { selector: "dt" })).toBeNull();
}

// The measures the Focus card's status is read from, behind its Breakdown.
async function breakdown(): Promise<HTMLElement> {
  await userEvent.click(
    await screen.findByRole("button", { name: englishCopy["focus.measures"] }),
  );
  const panel = document.querySelector(".focus-card-measures");
  if (!(panel instanceof HTMLElement)) {
    throw new Error("the Focus card opened no Breakdown");
  }
  return panel;
}

async function lifecycleReading(): Promise<HTMLElement> {
  const about = await screen.findByRole("region", { name: "About" });
  const row = within(about).getByText("Lifecycle", { selector: "dt" });
  expect(screen.queryByRole("combobox", { name: "Lifecycle" })).toBeNull();
  if (!(row.nextElementSibling instanceof HTMLElement)) {
    throw new Error("the About section draws no Lifecycle value");
  }
  return row.nextElementSibling;
}

describe("company view — where the account stands, and what it is to us", () => {
  it("shows where the account stands, and draws no relationship type beside it", async () => {
    // Not "partner". That type also raises the Partner tab, so the type and
    // the tab would share a label and tell the test nothing.
    //
    // The same override goes into both reads: the 360's own `company` (read by
    // the rail's grid) and the standalone GET (read by the header). Two real
    // reads of one row never disagree, so the fixture must not either.
    const withLifecycle: Company = {
      ...company,
      status: "former_customer",
      relationship_types: ["customer", "supplier"],
    };
    stub(view({ company: withLifecycle }), 200, withLifecycle);
    renderCompany();
    await screen.findByRole("complementary", { name: "Context" });

    // A classification with one value let an account whose contract had ended
    // read as "Prospect" while it was also a partner. Lifecycle is the editable
    // field, in the details; the types stay read-only badges.
    expect((await lifecycleReading()).textContent).toContain(
      englishCopy["company.lifecycle.former_customer"],
    );
    // The design draws no relationship badge beside the name and no type row
    // in the details: the types are a Profile tab field. This account is a
    // former customer and still carries the `customer` type. Printing both
    // would read "Former customer" and "Customer" as one fact and its own
    // contradiction.
    expect(screen.queryByText("Customer")).toBeNull();
    expect(screen.queryByText("Supplier")).toBeNull();
  });

  it("draws no row for an account nobody has assessed, and offers Unknown in its edit", async () => {
    stub(view(), 200, {
      ...company,
      status: "unknown",
      relationship_types: [],
    });
    renderCompany();
    await screen.findByRole("complementary", { name: "Context" });

    // At 'unknown' a row would be noise, but the control must still be there:
    // About's edit offers it, reading "Unknown", the stage's own word.
    await lifecycleRowAbsent();
    await userEvent.click(
      await screen.findByRole("button", { name: "Edit About" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "About" });
    expect(
      within(dialog).getByRole("combobox", { name: "Lifecycle" }).textContent,
    ).toContain("Unknown");
  });

  it("writes lifecycle once, from the details dialog, and shows the new value", async () => {
    // What "one write path, two mount points" promises: a save through either
    // control reaches the server once. The other control shows the new value
    // once the record refetches, with no second write and no stale value left.
    let currentCompany: Company = { ...company, status: "unknown" };
    let patchCount = 0;
    let lastIfMatch: string | null = null;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const pathname = new URL(request.url).pathname;
        if (pathname.endsWith("/360")) {
          return jsonResponse(view({ company: currentCompany }));
        }
        if (pathname.endsWith("/v1/me")) {
          return jsonResponse(
            meFixture({ allow: { company: ["read", "update"] } }),
          );
        }
        if (pathname.endsWith("/companies/o-1")) {
          if (request.method === "PATCH") {
            patchCount += 1;
            lastIfMatch = request.headers.get("if-match");
            // Read as unknown and checked, not asserted. An assertion would let
            // a screen that sent the wrong shape, or nothing, pass as a write
            // of `undefined`. The case below would then assert against a value
            // this stub invented.
            const sent: unknown = await request.json();
            if (sent === null || typeof sent !== "object") {
              throw new Error(`the PATCH body is not an object: ${sent}`);
            }
            const body: { status?: Company["status"] } = sent;
            if (currentCompany.version === undefined) {
              // What this case asserts is the If-Match the second write sends,
              // so a fixture with no version to increment would be measuring
              // nothing.
              throw new Error("the account fixture carries no version");
            }
            currentCompany = {
              ...currentCompany,
              status: body.status ?? currentCompany.status,
              version: currentCompany.version + 1,
            };
          }
          return jsonResponse(currentCompany);
        }
        return jsonResponse({ data: [], page: emptyPage });
      }),
    );
    renderCompany();
    await screen.findByRole("complementary", { name: "Context" });

    await lifecycleRowAbsent();
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Edit About" }));
    const dialog = await screen.findByRole("dialog", { name: "About" });
    await pickOption(
      user,
      within(dialog).getByRole("combobox", { name: "Lifecycle" }),
      "Prospect",
    );
    await user.click(within(dialog).getByRole("button", { name: "Save" }));

    await waitFor(() => expect(patchCount).toBe(1));
    expect(lastIfMatch).toBe("1");
    // Both read "Prospect": the single write invalidates the one query both
    // read from, and nothing wrote a second time.
    await waitFor(async () => {
      expect((await lifecycleReading()).textContent).toContain("Prospect");
    });
  });
});

// The KPI row's "never render" list is its hard half, and each case below is
// one item of it. They are about what the page must not claim, which a refactor
// loses without a sign.
describe("company view — the KPI row never invents a figure", () => {
  const commercial = (
    over: Partial<NonNullable<StateStrip360["commercial"]>>,
  ): StateStrip360 => ({
    account: { status: "prospect", relationship_types: [] },
    commercial: {
      open_count: 2,
      stalled_count: 0,
      priced_count: 0,
      converted_count: 0,
      ...over,
    },
  });

  it("shows no money at all when no open deal carries a convertible amount", async () => {
    stub(view({ state_strip: commercial({}) }));
    renderCompany();
    const strip = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });

    // A zero here would claim a priced pipeline worth nothing. The truth is
    // that the page cannot price this one, so it reports the count instead.
    // No currency figure at all, not merely no zero. A stray non-zero total
    // would be the worse failure, and a looser check would have passed it.
    expect(strip.textContent).not.toMatch(/[€$£]/);
    // The count takes the money's place as the reading, because the count is
    // the fact this account has.
    expect(within(strip).getByText("2")).toBeTruthy();
    expect(within(strip).getByText("No amount")).toBeTruthy();
  });

  it("says an empty pipeline is empty, not unpriced", async () => {
    stub(view({ state_strip: commercial({ open_count: 0 }) }));
    renderCompany();
    const strip = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });

    // "No amount" on an account with nothing open reports a data problem
    // where the truth is that nothing is running.
    expect(
      within(strip).getByText("Open deals").closest(".stat-card")?.textContent,
    ).toContain("None");
    expect(strip.textContent).not.toContain("No amount");
  });

  it("names the conversion behind a cross-currency total", async () => {
    stub(
      view({
        state_strip: commercial({
          open_pipeline_minor_base: 4500000,
          base_currency: "EUR",
          priced_count: 2,
          converted_count: 1,
          fx_as_of: "2026-02-14",
        }),
      }),
    );
    renderCompany();
    const strip = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });

    // The KPI rules bar a cross-currency sum with no conversion source and
    // as-of date. The date is the oldest rate behind the figure, which is how
    // far back any part of it reaches. The date itself is checked, not only the
    // prefix: a dropped or wrong interpolation is the failure this
    // qualification exists to prevent.
    expect(
      within(strip).getByText(/1 converted, exchange rates .*2026/),
    ).toBeTruthy();
  });

  it("keeps saying the pipeline is unpriced even when a deal has stalled", async () => {
    stub(view({ state_strip: commercial({ stalled_count: 1 }) }));
    renderCompany();
    const strip = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });

    // A reader told only "1 stalled" has no way to know the deals carry no
    // figure at all. Both qualifications are true, so both are shown.
    expect(strip.textContent).toContain("No amount");
    expect(strip.textContent).toContain("1 stalled");
  });

  it("says how much of the pipeline a partial total covers", async () => {
    stub(
      view({
        state_strip: commercial({
          open_pipeline_minor_base: 4500000,
          base_currency: "EUR",
          priced_count: 1,
        }),
      }),
    );
    renderCompany();
    const strip = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });

    // A sum covering one of two deals, shown bare, reads as the whole of the
    // open work. That is the unlabelled cross-currency total the KPI rules
    // forbid.
    expect(within(strip).getByText("1 of 2 priced")).toBeTruthy();
  });

  it("labels the sum of open deals Open deals, never revenue or potential", async () => {
    stub(
      view({
        state_strip: commercial({
          open_pipeline_minor_base: 4500000,
          base_currency: "EUR",
          priced_count: 2,
        }),
      }),
    );
    renderCompany();
    const strip = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });

    // Scoped to the card that holds the sum: the money slot beside it is a
    // revenue reading and is entitled to the word.
    const deals = within(strip).getByText("Open deals").closest(".stat-card");
    expect(deals?.textContent).not.toMatch(/revenue|potential/i);
  });

  // Customers and prospects get different questions. A customer's page is asked
  // how it is going with them. A prospect's money card says it has never been
  // billed rather than borrowing a customer's figure. Both rows still carry the
  // account's own standing (relationship and health), which the lifecycle does
  // not get to withhold.
  it("reads never billed on a prospect, and the money itself on a customer", async () => {
    stub(
      view({
        state_strip: {
          account: { status: "prospect", relationship_types: [] },
          commercial: {
            open_count: 1,
            stalled_count: 0,
            priced_count: 1,
            converted_count: 0,
            open_pipeline_minor_base: 100000,
            base_currency: "EUR",
          },
        },
      }),
    );
    renderCompany();
    let strip = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });
    expect(
      within(strip).getByText(englishCopy["co.strip.fin.neverInvoiced"]),
    ).toBeTruthy();
    expect(within(strip).getByText("Prospect")).toBeTruthy();
    // The strip never carries an overdue cell: what is owed past due is the
    // Payment row's reading and the Finance tab's.
    expect(within(strip).queryByText("Overdue")).toBeNull();
    // A prospect still learns how the relationship stands, in the Focus card's
    // Breakdown.
    expect(
      within(await breakdown()).getByText(
        englishCopy["co.health.dim.relationship"],
      ),
    ).toBeTruthy();

    cleanup();
    stub(
      view({
        health: { days_since_last_inbound: 90 },
        state_strip: {
          account: { status: "customer", relationship_types: [] },
          commercial: {
            open_count: 1,
            stalled_count: 0,
            priced_count: 1,
            converted_count: 0,
            open_pipeline_minor_base: 100000,
            base_currency: "EUR",
          },
        },
      }),
    );
    renderCompany();
    strip = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });
    expect(
      within(await breakdown()).getByText(
        englishCopy["co.health.dim.relationship"],
      ),
    ).toBeTruthy();
    expect(within(strip).queryByText("Overdue")).toBeNull();
    expect(
      within(strip).queryByText(englishCopy["co.strip.fin.neverInvoiced"]),
    ).toBeNull();
  });
});

describe("company view — the state strip", () => {
  it("leads with where the account stands and what is open, not whose move it is", async () => {
    stub(
      view({
        state_strip: {
          account: {
            status: "former_customer",
            relationship_types: ["partner"],
          },
          engagement: {
            state: "waiting_on_them",
            last_inbound_at: "2026-04-30T09:00:00Z",
            last_outbound_at: "2026-07-17T09:00:00Z",
          },
          // The full wire shape, so this case fails if the contract moves
          // under it rather than passing against a loose stub.
          commercial: {
            open_count: 2,
            stalled_count: 1,
            priced_count: 0,
            converted_count: 0,
          },
        },
      }),
    );
    renderCompany();
    await screen.findByRole("region", { name: englishCopy["focus.signals"] });
    const strip = screen.getByRole("region", {
      name: englishCopy["focus.signals"],
    });
    expect(within(strip).getByText("2")).toBeTruthy();
    expect(strip.textContent).toContain("1 stalled");
    // Whose move it is reads the same `engagement` field, in the daily brief
    // rather than a second copy in the strip.
    expect(
      within(strip).queryByText(englishCopy["email.move.waitingForThem"]),
    ).toBeNull();
  });

  it("does not draw the worst open signal a second time", async () => {
    stub(
      view({
        state_strip: {
          account: { status: "prospect", relationship_types: [] },
          engagement: null,
          commercial: null,
          signal: {
            kind: "contract_ended",
            severity: "warn",
            summary: "They wrote that the contract ends on 31 July.",
          },
        },
      }),
    );
    renderCompany();
    const strip = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });
    expect(
      within(strip).queryByText(englishCopy["signal.kind.contract_ended"]),
    ).toBeNull();
    expect(
      within(strip).queryByText(
        "They wrote that the contract ends on 31 July.",
      ),
    ).toBeNull();
  });
});

describe("company view — advice you can act on", () => {
  it("offers the action the server named, and none where it named none", async () => {
    const three60 = view({
      suggestions: [
        {
          kind: "no_reply",
          fingerprint: "f1",
          reason: "You reached out 15 days ago and nobody has come back.",
          evidence: [],
          action: { kind: "draft_reply", activity_id: "a-1" },
        },
        {
          kind: "no_next_step",
          fingerprint: "f2",
          reason: "2 open deal(s) here and no task saying what happens next.",
          evidence: [],
          action: null,
        },
        // An add_task with no prepared body. The contract promises one on every
        // add_task, so this server broke its word. The answer is still no
        // button, because pressing it would post nothing.
        {
          kind: "no_next_step",
          fingerprint: "f3",
          reason: "3 open deal(s) here and no task saying what happens next.",
          evidence: [],
          action: { kind: "add_task" },
        },
      ],
      suggestions_dropped: 0,
    });
    stub(three60);
    renderSuggestions(three60);
    await screen.findByText(/nobody has come back/);

    expect(
      screen.getByRole("button", {
        name: englishCopy["co.suggest.act.draftReply"],
      }),
    ).toBeTruthy();
    // The second rule named no action, so it advises without a control. A
    // button that does nothing teaches the reader to stop pressing them.
    expect(
      screen.queryByRole("button", {
        name: englishCopy["co.suggest.act.addTask"],
      }),
    ).toBeNull();
  });
});
