/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { meFixture, READS_RECORDS } from "../../testing/mefixture";
import {
  type Company360,
  company,
  emptyPage,
  jsonResponse,
  partnerCompany,
  render,
  renderCompany,
  stub,
  view,
} from "./company360.testkit";
import { CompanyTaskRows } from "./companytaskrows";

// useMe only asks /v1/me once a workspace slug is resolved, and useCan denies
// until it answers — so without the slug every in-place editor on this page
// renders read-only and a test cannot tell a withheld control from a missing
// one.
beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
});

// The brief and the open-task list are components of their own, mounted here
// directly rather than through the company page: the page does not render
// either, so reaching for them through it would assert nothing.
function renderNextSteps(
  three60: Company360,
  onOpenTask?: (step: { activity_id: string }) => void,
) {
  render(<CompanyTaskRows view={three60} onOpenTask={onOpenTask} />);
}

// The Focus card at the top of the Overview, once the 360 has drawn it.
function focusCard(): Promise<HTMLElement> {
  return waitFor(() => {
    const card = document.querySelector(".focus-card");
    if (!(card instanceof HTMLElement)) throw new Error("no Focus card yet");
    return card;
  });
}

describe("company view — withheld sections", () => {
  it("says a section is hidden rather than drawing it empty", async () => {
    // Deals moved to their own tab: the card is no longer inside the
    // Business grid, so the reader has to be on the Deals tab to see it.
    stub(view({ deals: undefined, sections_omitted: ["deals"] }));
    renderCompany();

    await userEvent.click(
      await screen.findByRole("button", { name: /^Deals/ }),
    );
    const heading = await screen.findByRole("heading", { name: "Deals" });
    const deals = heading.closest("section");
    if (!deals) {
      throw new Error("the deals card has no section wrapper");
    }
    expect(within(deals).getByText(englishCopy["state.withheld"])).toBeTruthy();
    // The empty state and the withheld state must never both appear: one
    // says there is nothing, the other says you may not know.
    expect(within(deals).queryByText(englishCopy["co.deals.empty"])).toBeNull();
  });

  it("draws the empty state when the section is present and empty", async () => {
    stub(view());
    renderCompany();

    await userEvent.click(
      await screen.findByRole("button", { name: /^Deals/ }),
    );
    const heading = await screen.findByRole("heading", { name: "Deals" });
    const deals = heading.closest("section");
    if (!deals) {
      throw new Error("the deals card has no section wrapper");
    }
    expect(within(deals).getByText(englishCopy["co.deals.empty"])).toBeTruthy();
    expect(within(deals).queryByText(englishCopy["state.withheld"])).toBeNull();
  });

  it("reports no committee gap when the contacts section was withheld", async () => {
    // The gap is computed from the contact list, and a withheld section
    // arrives as the same empty array an account with no contacts does.
    // Reading "nobody here is your champion" off contacts the caller was
    // never allowed to see states a fact about data the page does not have.
    stub(
      view({
        contacts: undefined,
        sections_omitted: ["contacts"],
        deals: {
          data: [
            {
              deal_id: "d-1",
              name: "Pilot",
              status: "open",
              stalled: false,
            },
          ],
          page: emptyPage,
          won_lifetime: { amount_minor: 0, currency: "EUR" },
          lost_count: 0,
        },
      }),
    );
    renderCompany();

    await screen.findByRole("complementary", { name: "Context" });
    expect(screen.queryByText(/Nobody here is your/)).toBeNull();
  });

  it("says the open pipeline is not shown when the strip is withheld", async () => {
    // A caller with no grant on the strip reads that it is not shown, never
    // an account with nothing open.
    stub(view({ sections_omitted: ["state_strip"] }));
    renderCompany();

    const signals = await screen.findByRole("region", {
      name: englishCopy["focus.signals"],
    });
    const pipeline = within(signals)
      .getByText(englishCopy["co.strip.pipeline"])
      .closest(".stat-card");
    if (!(pipeline instanceof HTMLElement)) {
      throw new Error("the open pipeline has no signal");
    }
    expect(
      within(pipeline).getByText(englishCopy["record.notShown"]),
    ).toBeTruthy();
  });

  it("says the health verdict is hidden rather than drawing no card", async () => {
    // Health drew nothing on a withheld section, on an account with nothing
    // rated yet, and on one with nothing to report alike. The first two are
    // facts about the READ; only the third is a fact about the account, and a
    // reader who meets no card at all takes it for the third.
    stub(
      view({
        health: undefined,
        sections_omitted: ["health"],
        state_strip: {
          account: { status: "prospect", relationship_types: [] },
        },
      }),
    );
    renderCompany();

    // Withheld reads as withheld on the Focus card, on the word and on each
    // dimension behind Details.
    const pane = await focusCard();
    expect(within(pane).getAllByText("Not shown").length).toBeGreaterThan(0);
    expect(
      within(pane).queryByText(englishCopy["standing.notAssessed"]),
    ).toBeNull();
  });

  it("says there is no health reading yet, distinct from hidden", async () => {
    // `health` came back as an object with nothing rated — e.g. an account
    // that has never exchanged mail — which must read as "there is none",
    // never as the withheld notice above.
    stub(
      view({
        health: {},
        // Deals the reader may read, so nothing on the card is withheld.
        state_strip: {
          account: { status: "prospect", relationship_types: [] },
          commercial: {
            open_count: 0,
            stalled_count: 0,
            priced_count: 0,
            converted_count: 0,
          },
        },
      }),
    );
    renderCompany();

    const pane = await focusCard();
    expect(
      within(pane).getAllByText(englishCopy["standing.notAssessed"]).length,
    ).toBeGreaterThan(0);
    expect(within(pane).queryByText("Not shown")).toBeNull();
  });
});

describe("company view — the verbs that change a section", () => {
  it("offers New deal on an account with no open deal", async () => {
    // The empty state is exactly where a create verb belongs: a rep who has
    // just read "no open deal on this account" is one click from opening one.
    stub(view());
    renderCompany();

    await userEvent.click(
      await screen.findByRole("button", { name: /^Deals/ }),
    );
    const heading = await screen.findByRole("heading", { name: "Deals" });
    const deals = heading.closest("section");
    if (!deals) {
      throw new Error("the deals card has no section wrapper");
    }
    expect(within(deals).getByText(englishCopy["co.deals.empty"])).toBeTruthy();
    // Awaited: the verb appears once the pipeline read resolves, because a
    // deal needs somewhere to land before the page offers to open one.
    expect(
      await within(deals).findByRole("button", { name: "New deal" }),
    ).toBeTruthy();
  });

  it("offers no New deal on a section the caller may not read", async () => {
    // A caller who cannot read the deals has no business being offered a
    // button to add one, and the refusal must not be the first they hear of it.
    const fetched = stub(
      view({ deals: undefined, sections_omitted: ["deals"] }),
    );
    renderCompany();

    // One surface reads the missing grant on this tab: the Deals tab body.
    // The details beside it carry no deals. The count is pinned to one rather
    // than "at least one". A floor would pass on a tab that rendered nothing
    // while some other surface still spoke.
    await userEvent.click(
      await screen.findByRole("button", { name: /^Deals/ }),
    );
    await waitFor(() =>
      expect(screen.queryAllByText(englishCopy["state.withheld"])).toHaveLength(
        1,
      ),
    );
    // And the empty state it did not draw: "no open deal" is a claim about
    // the account that this payload cannot support.
    expect(screen.queryByText(englishCopy["co.deals.empty"])).toBeNull();
    // The absent button alone would prove nothing: the verb also renders null
    // while its pipeline read is in flight, so the assertion could pass on
    // that transient state with the guard deleted. What pins the guard is
    // that the verb never MOUNTED — it is the only thing on this page that
    // reads /pipelines, so an unfetched /pipelines means the withheld section
    // never rendered it.
    await waitFor(() =>
      expect(fetched.some((path) => path.endsWith("/360"))).toBe(true),
    );
    expect(fetched.some((path) => path.endsWith("/pipelines"))).toBe(false);
    expect(screen.queryByRole("button", { name: "New deal" })).toBeNull();
  });
});

describe("company view — the context column belongs to the account, not to a tab", () => {
  it("keeps the relationship rail mounted when the reader switches tab", async () => {
    stub(view(), 200, partnerCompany);
    renderCompany();

    await screen.findByRole("complementary", { name: "Context" });

    await userEvent.click(screen.getByRole("button", { name: "Partner" }));

    // Partner and History used to render in a header-only frame, so the side
    // columns unmounted and every query behind them refetched on the way
    // back. The LEFT rail — the account's relationship context — is passed
    // once to RecordView and rides on the page's own mount, so it never
    // unmounts across a tab switch.
    expect(screen.getByRole("complementary", { name: "Context" })).toBeTruthy();
  });

  it("does not refetch the account when the reader switches tab and back", async () => {
    const fetched = stub(view(), 200, partnerCompany);
    renderCompany();
    await screen.findByRole("complementary", { name: "Context" });
    const before = fetched.filter((path) => path.endsWith("/360")).length;

    await userEvent.click(screen.getByRole("button", { name: "Partner" }));
    await userEvent.click(screen.getByRole("button", { name: "Overview" }));

    expect(fetched.filter((path) => path.endsWith("/360")).length).toBe(before);
  });

  it("leaves the timeline to its own tab rather than repeating it under a form", async () => {
    stub(view(), 200, partnerCompany);
    renderCompany();
    await screen.findByRole("complementary", { name: "Context" });

    // The chronology moved off the overview when the page gained its own
    // History tab, so it is not under the partner form either.
    await userEvent.click(screen.getByRole("button", { name: /^History/ }));
    expect(screen.getByRole("region", { name: "History" })).toBeTruthy();

    await userEvent.click(screen.getByRole("button", { name: "Partner" }));
    expect(screen.queryByRole("region", { name: "History" })).toBeNull();
  });
});

describe("company view — next steps", () => {
  it("marks an overdue task and names what it is linked to", async () => {
    const three60 = view({
      next_steps: {
        data: [
          {
            activity_id: "a-1",
            subject: "Send the renewal paperwork",
            due_at: "2026-05-01T09:00:00Z",
            overdue: true,
            linked_deal_id: null,
            linked_contact_id: null,
            assignee_id: null,
          },
        ],
        page: emptyPage,
      },
    });
    stub(three60);
    renderNextSteps(three60);

    await waitFor(() =>
      expect(screen.getByText("Send the renewal paperwork")).toBeTruthy(),
    );
    expect(screen.getByText(/days late/)).toBeTruthy();
  });
});

describe("company view — a section still loading is not one that failed", () => {
  // The composite read hands every section the SAME undefined `view` while
  // it is still in flight and once it has actually failed — sectionState's
  // whole job is telling those two apart, and this pins the distinction it
  // is for: a read that has not answered yet draws a skeleton, and only a
  // read that answered with an error draws "could not be loaded".
  it("draws a skeleton while the composite read is still in flight, not a failure", async () => {
    let resolve360: (() => void) | undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const pathname = new URL(request.url).pathname;
        if (pathname.endsWith("/360")) {
          // Hangs until the assertions below have looked at the still-loading
          // page, then resolves so cleanup does not leave a dangling fetch.
          await new Promise<void>((resolve) => {
            resolve360 = resolve;
          });
          return jsonResponse(view());
        }
        if (pathname.endsWith("/v1/me")) {
          return jsonResponse(
            meFixture({ allow: { ...READS_RECORDS, company: ["read"] } }),
          );
        }
        if (pathname.endsWith("/companies/o-1")) {
          return jsonResponse(company);
        }
        return jsonResponse({ data: [], page: emptyPage });
      }),
    );
    renderCompany();

    await screen.findByText("Brandt Automotive GmbH");
    // The feed holds the Focus card's skeleton, busy, while the read is out,
    // and says nothing about a failure it has not had.
    const feed = await waitFor(() => {
      const found = document.querySelector(".record-split-feed");
      if (!found?.querySelector('[role="status"][aria-busy="true"]')) {
        throw new Error("the feed draws no skeleton yet");
      }
      return found;
    });
    expect(feed.textContent).not.toMatch(/did not load/);

    resolve360?.();
    // The settled read on a quiet account: the card states how it stands,
    // and the needs list stays away rather than saying nothing is owed.
    expect((await focusCard()).textContent).not.toMatch(/did not load/);
    expect(screen.queryByText(englishCopy["today.quiet"])).toBeNull();
  });
});

describe("company view — a failed read is not an empty account", () => {
  it("says the page is partial instead of drawing a bare account", async () => {
    stub({ title: "Internal", detail: "boom" }, 500);
    renderCompany();

    await waitFor(() =>
      expect(screen.getByText(englishCopy["co.partial"])).toBeTruthy(),
    );
    // The Focus card says it could not be read. No card claims the account has
    // no contacts and no deals, which is the one thing this page does not know.
    expect(screen.getAllByText(/did not load/).length).toBeGreaterThan(0);
    expect(screen.queryByText(englishCopy["co.deals.empty"])).toBeNull();
    expect(
      screen.queryByText("No contact linked to this account yet."),
    ).toBeNull();
  });

  it("distinguishes a section that is missing from one that is empty", async () => {
    // No `deals` key at all and nothing named in sections_omitted: the
    // server did not say the caller may not read it, and did not send it —
    // so the page knows nothing, and must not claim there are none.
    stub(view({ deals: undefined }));
    renderCompany();

    await userEvent.click(
      await screen.findByRole("button", { name: /^Deals/ }),
    );
    const heading = await screen.findByRole("heading", { name: "Deals" });
    const deals = heading.closest("section");
    if (!deals) {
      throw new Error("the deals card has no section wrapper");
    }
    expect(within(deals).getByText(/did not load/)).toBeTruthy();
    expect(within(deals).queryByText(englishCopy["co.deals.empty"])).toBeNull();
    expect(within(deals).queryByText(englishCopy["state.withheld"])).toBeNull();
  });
});

describe("company view — figures that outlive the list they sit under", () => {
  it("keeps the lifetime won total on an account with no open deal", async () => {
    stub(
      view({
        deals: {
          data: [],
          page: emptyPage,
          won: [],
          won_page: emptyPage,
          won_lifetime: { amount_minor: 12_000_000, currency: "EUR" },
          lost_count: 3,
        },
      }),
    );
    renderCompany();

    await userEvent.click(
      await screen.findByRole("button", { name: /^Deals/ }),
    );
    // No OPEN deal is true and is said. The account still won €120,000 —
    // hiding that because today's pipeline is empty loses a real fact.
    expect(await screen.findByText(englishCopy["co.deals.empty"])).toBeTruthy();
    expect(screen.getByText(/120,000/)).toBeTruthy();
    const lost = screen.getByText("Lost").closest(".stat-card");
    expect(lost?.textContent).toContain("3");
    const href = lost?.querySelector("a[href]")?.getAttribute("href") ?? "";
    expect(href).toContain("status=lost");
    expect(href).toMatch(/company_id=/);
  });
});
