/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { LeadScreen } from "./leads";
import {
  detailValue,
  jsonResponse,
  LEAD_GRANTS,
  lead,
  openLeadActions,
  render,
  stubFetch,
  stubFetchWithMe,
} from "./leads.testkit";

const TEAM_SECTION = en["record.details.team"];

const DISQUALIFY_REASON = {
  id: "r-2",
  label: "Bad timing",
  sort_order: 20,
  active: true,
  system: true,
  lead_count: 0,
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

// What the server answers for a disqualified lead: archived, so never
// writable, whatever the reader's grants.
const disqualifiedLead = {
  ...lead,
  status: "disqualified",
  archived_at: "2026-07-13T00:00:00Z",
  writable: false,
};

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
  window.location.hash = "";
});

describe("LeadScreen — archived/terminal is read-only (P-3)", () => {
  it("a disqualified lead exposes no enabled mutation anywhere on the page", async () => {
    // A header-only check misses the score override, the clear-override and
    // the owner picker, each able to fire a PATCH the server refuses. So every
    // button on the page is checked, and a control added later is covered.
    stubFetchWithMe(async (url) => {
      if (url.includes("/score")) {
        return jsonResponse({ score: 72, explained: false });
      }
      if (url.includes("/custom-fields")) {
        return jsonResponse({ data: [], page: { has_more: false } });
      }
      return jsonResponse({
        ...lead,
        status: "disqualified",
        score_override_reason: "set by hand",
        score_computed: 46,
        archived_at: "2026-07-13T00:00:00Z",
        writable: false,
      });
    });
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      // Two elements say "Disqualified" (the status badge and the terminal
      // badge), so the wait names the badge it meant.
      expect(
        screen.getAllByText(en["lead.disqualified"]).length,
      ).toBeGreaterThan(0),
    );
    // The sweep opens the menu: a census blind to half the header's buttons
    // reports PASS on a page it never read.
    await openLeadActions();
    // A control that changes what is drawn does not change the record, and a
    // terminal lead is read-only rather than unreadable. The tab strip picks
    // which body is open and the toggle puts the context column away. These are
    // named, since nothing in the DOM tells a view control from a write. So the
    // list stays short, and a mutation added later is still caught.
    // The tabs are skipped structurally below: a tab's name carries a count
    // that changes with the record.
    const viewControls = new Set([
      // The trigger discloses; the open above sweeps the verbs behind it.
      "More actions",
      // Copying the address reads it; nothing on the lead changes.
      "Copy email address",
      en["record.copyLink"],
    ]);
    // The one write a terminal lead offers, in its own set so a reader cannot
    // mistake it for a control that writes nothing. Reopening is the undo of
    // the state that makes the record read-only. Disabled, the page would say
    // "Disqualified: <reason>" with no way back. An operator then re-keys the
    // lead, losing its history and its score with it.
    const closureReversals = new Set(["Reopen"]);
    // The pane's own controls are skipped structurally rather than by label.
    // What folds a disclosure in it is a view control, and "Hide" is too
    // ordinary a word to exempt everywhere it might appear.
    const contextColumn = document.querySelector(".page-zones-aside-column");
    for (const button of screen.getAllByRole("button")) {
      // The accessible name, not the text: the panel switch is icon-only,
      // and a verb tile's text is its short word. A set keyed on text would
      // exempt every unlabelled button on the page along with it.
      const name =
        button.getAttribute("aria-label") || button.textContent?.trim() || "";
      // The call's own disclosure is skipped the same way. It opens the
      // readings a verdict rests on and writes nothing. Its name carries a
      // count that changes with the record.
      if (
        viewControls.has(name) ||
        closureReversals.has(name) ||
        contextColumn?.contains(button) ||
        button.closest(".recordtabs-strip") ||
        button.classList.contains("r360-rests-toggle") ||
        // The timeline's zoom picks how far back the line looks, and a marker
        // opens the reading of its moment.
        button.closest(".standing-timeline-head") ||
        button.closest(".standing-timeline-marks") ||
        // The status chip opens the ladder, whose rungs refuse on their own.
        button.classList.contains("stage-chip") ||
        // A reading's door, skipped structurally: every stat card says the same
        // word, so a set keyed on "Open" would exempt any control sharing it.
        // The class names a door out of the reading (another screen, a read,
        // nothing written on this record).
        button.classList.contains("stat-card-open")
      ) {
        continue;
      }
      expect(
        (button as HTMLButtonElement).disabled,
        `"${name}" is still live on a terminal lead`,
      ).toBe(true);
    }
  });

  // The way back from "Disqualified: <reason>". Nothing else in the suite
  // fails if the button stops calling the server. The read-only sweep above
  // passes with it inert, because an exempt control is exempt whether or not
  // it works.
  it("offers Reopen on a disqualified lead, and it calls the reopen endpoint", async () => {
    const calls: string[] = [];
    stubFetchWithMe(async (url, method) => {
      if (method !== "GET") {
        calls.push(`${method} ${new URL(url, "http://localhost").pathname}`);
        return jsonResponse({
          ...lead,
          status: "contacted",
          archived_at: null,
        });
      }
      if (url.includes("/score")) {
        return jsonResponse({ score: 72, explained: false });
      }
      return jsonResponse(disqualifiedLead);
    });
    render(<LeadScreen id="l-1" />);

    // A rare verb, so it waits in the head's More menu.
    await openLeadActions();
    const reopen = await screen.findByRole("button", { name: "Reopen" });
    expect((reopen as HTMLButtonElement).disabled).toBe(false);
    await userEvent.click(reopen);
    // The dialog says what reopening does before it is done: the status comes
    // back, the reason goes, the history stays.
    expect(screen.getByText(en["lead.reopenExplain"] as string)).toBeTruthy();
    await userEvent.click(
      screen.getByRole("button", { name: en["lead.reopenConfirm"] as string }),
    );

    await waitFor(() => expect(calls).toContain("POST /v1/leads/l-1/reopen"));
  });

  // Reopening restores the row and clears its archive stamp, so the server
  // asks for both grants; a reader holding update alone is refused there.
  it("offers no Reopen to a reader who may not delete leads", async () => {
    stubFetch(async (url) => {
      if (url.endsWith("/v1/me")) {
        return jsonResponse({
          user: { id: "u-9", display_name: "Me" },
          roles: ["rep"],
          teams: [],
          authorization: meFixture({
            allow: { ...LEAD_GRANTS, lead: ["read", "create", "update"] },
          }).authorization,
        });
      }
      return jsonResponse(disqualifiedLead);
    });
    render(<LeadScreen id="l-1" />);

    await openLeadActions();
    expect(screen.queryByRole("button", { name: "Reopen" })).toBeNull();
  });

  it("a disqualified lead keeps its controls DISABLED with the reason, never hidden", async () => {
    // Blocked by state rather than permission means visible and disabled
    // with the reason, since hiding the control hides the fact the reader
    // needs. A promoted lead never reaches this page; it redirects to the
    // contact it became.
    stubFetchWithMe(async () => jsonResponse(disqualifiedLead));
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      // Two elements say "Disqualified" (the status badge and the terminal
      // badge), so the wait names the badge it meant.
      expect(
        screen.getAllByText(en["lead.disqualified"]).length,
      ).toBeGreaterThan(0),
    );
    const reason = "Disqualified. This lead is read-only.";
    await openLeadActions();
    for (const testId of ["lead-disqualify"]) {
      const control = screen.getByTestId(testId) as HTMLButtonElement;
      expect(control.disabled).toBe(true);
      const describedBy = control.getAttribute("aria-describedby");
      expect(describedBy).toBeTruthy();
      expect(document.getElementById(describedBy as string)?.textContent).toBe(
        reason,
      );
    }
    // Qualify is gone rather than disabled: a disqualified lead is not a
    // qualifiable one, and the header's primary action is for live leads.
    expect(screen.queryByRole("button", { name: "Qualify" })).toBeNull();
    // The owner reads as text with no edit; the Focus card says why, in sight.
    expect(screen.getByText("Unassigned").closest("button")).toBeNull();
    expect(
      screen.queryByRole("button", { name: `Edit ${TEAM_SECTION}` }),
    ).toBeNull();
    const closure = screen.getByText(en["lead.standing.closedUnreasoned"]);
    expect(closure.closest(".focus-card")).not.toBeNull();
  });

  it("shows an 'overridden' badge when the score is human-overridden", async () => {
    stubFetchWithMe(async () =>
      jsonResponse({
        ...lead,
        score_override_reason: "Strong buying signal",
        score_computed: 50,
      }),
    );
    render(<LeadScreen id="l-1" />);
    // The score card says whose number it is and what the model said.
    expect(
      await screen.findByText("Human override: Strong buying signal"),
    ).toBeTruthy();
    expect(screen.getByText("Model score: 50")).toBeTruthy();
  });

  it("explains the score with its factors and its evidence limit", async () => {
    stubFetchWithMe(async (url) => {
      if (url.includes("/score")) {
        return jsonResponse({
          score: 49,
          explained: true,
          current: {
            score: 49,
            score_computed: 49,
            raw_sum: 49,
            rounded_sum: 49,
            computed_at: "2026-06-04T00:00:00Z",
            factors: [
              { factor: "decision_maker_title", points: 15 },
              { factor: "reply", points: 40 },
              { factor: "readiness_limit", points: -6 },
            ],
          },
        });
      }
      return jsonResponse(lead);
    });
    render(<LeadScreen id="l-1" />);

    const foot = await screen.findByText(
      "49 in total · Only the strongest milestone counts. Fit adjusts the score within its range. Scores of 60 or more require verified buyer evidence.",
    );
    // Scoped to the score card: the readings behind the Focus card name the same
    // factors as what Fit and Engagement rest on.
    const card = foot.closest("section");
    if (!(card instanceof HTMLElement)) {
      throw new Error("the foot is not inside the score card");
    }
    expect(
      within(card).getByText(en["lead.factor.decision_maker_title"]),
    ).toBeTruthy();
    expect(within(card).getByText(en["lead.factor.reply"])).toBeTruthy();
    expect(
      within(card).getByText(en["lead.factor.readiness_limit"]),
    ).toBeTruthy();
  });

  it("shows a manual signal from the breakdown, and offers the questions that add one", async () => {
    // The human half of the score reads its stored band and provenance,
    // rather than guessing them from points (ADR-0105).
    //
    // What the form sends is pinned in leadsignals.test.tsx, which drives every
    // one of its states. This test proves the panel reaches the lead page.
    // The stored signal, its reason and its author render here, with the
    // questions that add another beside them.
    stubFetchWithMe(async (url) => {
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-9", email: "lena@x.test", display_name: "Lena F." }],
          page: { next_cursor: null },
        });
      }
      if (url.includes("/manual-signals")) {
        return jsonResponse({
          data: [
            {
              factor: "budget_hint",
              band: "some",
              points: 4,
              signal_kind: "fact",
              confidence: 0.9,
              reason: "CFO named a Q4 line item",
              set_by: "u-9",
              set_at: "2026-06-04T00:00:00Z",
            },
          ],
        });
      }
      return jsonResponse(lead);
    });
    render(<LeadScreen id="l-1" />);
    // The card's row: the band and the reason under the factor, and who
    // entered it at the row's end. A factor nobody entered says so.
    expect(
      await screen.findByText("Some budget · CFO named a Q4 line item"),
    ).toBeTruthy();
    const budget = screen
      .getByText("Some budget · CFO named a Q4 line item")
      .closest("li");
    await waitFor(() =>
      expect(budget?.textContent).toContain("Set by Lena F."),
    );
    expect(screen.getAllByText(en["lead.signal.notAsked"])).toHaveLength(3);
    // The questions that add one sit behind the card's link.
    expect(screen.queryByLabelText("Budget?")).toBeNull();
    await userEvent.click(
      screen.getByRole("button", { name: en["lead.card.knowAdd"] }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    for (const question of ["Website traffic?", "Company size?", "Budget?"]) {
      expect(dialog.getByLabelText(question)).toBeTruthy();
    }
  });

  it("a closed lead shows its manual signals read-only, with the reason", async () => {
    stubFetchWithMe(async (url) => {
      if (url.includes("/manual-signals")) {
        return jsonResponse({ data: [] });
      }
      if (url.includes("/score")) {
        return jsonResponse({ score: 0, explained: false });
      }
      return jsonResponse({
        ...lead,
        status: "disqualified",
        archived_at: "2026-06-20T08:00:00Z",
      });
    });
    render(<LeadScreen id="l-1" />);
    await waitFor(() =>
      expect(
        screen.getAllByText(en["lead.terminalDisqualified"]).length,
      ).toBeGreaterThan(0),
    );
    // The link stays, refused with the page's one sentence.
    const add = screen.getByRole("button", { name: en["lead.card.knowAdd"] });
    expect(add).toBeDisabled();
    expect(
      document.getElementById(add.getAttribute("aria-describedby") ?? "")
        ?.textContent,
    ).toBeTruthy();
  });

  it.each([
    ["retention archived at an open status", {}, "lead.terminalArchived"],
    ["merged away", { merged_into_id: "l-9" }, "lead.terminalMerged"],
  ] as const)(
    "names the ending of a lead %s, never disqualified",
    async (_, ending, sentence) => {
      stubFetchWithMe(async () =>
        jsonResponse({
          ...lead,
          ...ending,
          status: "engaged",
          archived_at: "2026-06-20T08:00:00Z",
          writable: false,
        }),
      );
      render(<LeadScreen id="l-1" />);
      await waitFor(() =>
        expect(screen.getAllByText(en[sentence]).length).toBeGreaterThan(0),
      );
      expect(screen.queryByText(en["lead.terminalDisqualified"])).toBeNull();
    },
  );

  it("never prints an absent source into the sentence about it", async () => {
    // The suite let this ship: a lead with no source interpolated the missing
    // value and rendered "Came in as undefined" at a rep.
    stubFetchWithMe(async (url) => {
      if (url.includes("/score")) {
        return jsonResponse({ score: 0, explained: false });
      }
      return jsonResponse({ ...lead, score: 0, source: null, title: null });
    });
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      expect(
        screen.getAllByText(en["lead.shortfall.noSource"]).length,
      ).toBeTruthy(),
    );
    expect(screen.queryByText(/undefined/)).toBeNull();
  });

  it("never claims nothing counts when the score is not zero", async () => {
    // The render caught this: a lead scoring 72 with no retained breakdown
    // was told "Nothing counts toward this score yet", which is the opposite
    // of true. Something counted; this client cannot say what.
    stubFetchWithMe(async (url) => {
      if (url.includes("/score")) {
        return jsonResponse({ score: 72, explained: false });
      }
      return jsonResponse({ ...lead, score: 72 });
    });
    render(<LeadScreen id="l-1" />);

    // The score card states it in the open, once.
    const notStored =
      "The breakdown for this score is not stored yet. The next update shows it.";
    await waitFor(() => expect(screen.getAllByText(notStored)).toHaveLength(1));
    expect(screen.queryByText(en["lead.shortfall.lead"])).toBeNull();
    expect(screen.queryByText(en["lead.scoreNoFactors"])).toBeNull();
  });

  it("says why a lead scores nothing rather than explaining our storage history", async () => {
    stubFetchWithMe(async (url) => {
      if (url.includes("/score")) {
        return jsonResponse({ score: 0, explained: false });
      }
      return jsonResponse({ ...lead, score: 0, title: null });
    });
    render(<LeadScreen id="l-1" />);

    // The reasons a lead earns nothing are derivable from the lead itself, and
    // they are what the reader came for. "This score predates the breakdown"
    // answers a question nobody asked and leaves a 0 looking like a bad
    // prospect rather than an unassessed one (ADR-0108).
    await waitFor(() =>
      expect(screen.getByText(en["lead.shortfall.lead"])).toBeTruthy(),
    );
    // Not "no reply yet": engagement lives in linked activities this client
    // never reads. So the page states what moves the score rather than
    // asserting the prospect has done nothing.
    expect(screen.getByText(en["lead.shortfall.engagementMoves"])).toBeTruthy();
  });

  it("names the owner by their name when the lead is the current user's", async () => {
    stubFetchWithMe(async (url) => {
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-9", display_name: "Me" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      return jsonResponse({ ...lead, owner_id: "u-9" });
    }, "u-9");
    render(<LeadScreen id="l-1" />);
    const owner = await detailValue(en["lead.ownerLabel"]);
    await waitFor(() => expect(owner).toHaveTextContent("Me"));
  });

  it("names an owner who is not the viewer, rather than printing their id", async () => {
    stubFetchWithMe(async (url) => {
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-42", display_name: "Dana Fischer" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      return jsonResponse({ ...lead, owner_id: "u-42" });
    }, "u-9");
    render(<LeadScreen id="l-1" />);

    await waitFor(() => expect(screen.getByText("Dana Fischer")).toBeTruthy());
    // A bare uuid names nobody a reader can recognize. The id stays as the
    // `title` and as the fallback face until the roster lands. So the test
    // asserts that no id is left standing as the visible text.
    expect(screen.queryByText("u-42")).toBeNull();
  });

  it("assigns the lead to another user picked from the roster", async () => {
    let patchBody: Record<string, unknown> | null = null;
    stubFetchWithMe(async (url, method, request) => {
      if (url.includes("/users")) {
        return jsonResponse({
          data: [{ id: "u-42", display_name: "Dana Fischer" }],
          page: { next_cursor: null, has_more: false },
        });
      }
      if (method === "PATCH") {
        patchBody = (await request.json()) as Record<string, unknown>;
        return jsonResponse({ ...lead, owner_id: "u-42" });
      }
      return undefined;
    }, "u-9");
    render(<LeadScreen id="l-1" />);

    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", { name: `Edit ${TEAM_SECTION}` }),
    );
    await user.click(
      await screen.findByRole("option", { name: "Dana Fischer" }),
    );

    await waitFor(() => expect(patchBody).toBeTruthy());
    expect(patchBody).toMatchObject({ owner_id: "u-42" });
  });
});

describe("LeadScreen — an archived lead does not ask for what the server refuses", () => {
  function leadBackend(archivedAt: string | null) {
    return stubFetchWithMe(
      async (url) => {
        if (
          url.includes("/score") ||
          url.includes("/lists") ||
          url.includes("/tags")
        ) {
          return jsonResponse(
            { status: 404, code: "not_found", title: "Not found" },
            404,
          );
        }
        if (url.includes("/custom-fields")) {
          return jsonResponse({ data: [], page: { has_more: false } });
        }
        return jsonResponse({
          ...lead,
          status: "disqualified",
          archived_at: archivedAt,
        });
      },
      "u-9",
      { data: [] },
      { lists: true },
    );
  }

  it("never reads the score breakdown, the lists or the tags and reports no failed section", async () => {
    const { urls } = leadBackend("2026-07-13T00:00:00Z");
    render(<LeadScreen id="l-1" />);

    await waitFor(() =>
      expect(
        screen.getAllByText(en["lead.disqualified"]).length,
      ).toBeGreaterThan(0),
    );
    // The timeline is read in the same pass as the two refused reads, so it
    // has been asked by the time it is seen.
    await waitFor(() =>
      expect(urls.some((url) => url.includes("/activities"))).toBe(true),
    );

    expect(urls.filter((url) => /\/(score|lists|tags)/.test(url))).toEqual([]);
    // No section reads as failed: a refused read was never asked.
    expect(screen.queryByRole("alert")).toBeNull();
  });

  // The page still holds the live lead in the beat after a closure. The
  // writes' own refresh must not ask for the reads the closed lead refuses.
  it("closing the lead asks for neither the score breakdown nor the lists again", async () => {
    const user = userEvent.setup();
    let closed = false;
    const me = meFixture({
      allow: { ...LEAD_GRANTS, list: ["read", "update"] },
      settingsAvailability: { lists: true },
    });
    const { urls } = stubFetch(async (url, method) => {
      if (url.endsWith("/v1/me")) {
        return jsonResponse({ ...me, roles: ["rep"] });
      }
      if (method === "DELETE") {
        closed = true;
        return jsonResponse(disqualifiedLead);
      }
      if (url.endsWith("/v1/lead-disqualify-reasons")) {
        return jsonResponse({ data: [DISQUALIFY_REASON] });
      }
      if (url.includes("/score") || url.includes("/lists")) {
        return closed
          ? jsonResponse(
              { status: 404, code: "not_found", title: "Not found" },
              404,
            )
          : jsonResponse(
              url.includes("/score")
                ? { score: 72, explained: false }
                : { data: [] },
            );
      }
      return jsonResponse(closed ? disqualifiedLead : lead);
    });
    render(<LeadScreen id="l-1" />);

    await openLeadActions(user);
    // Offered on the live lead, so the refusal below is the closure's.
    const shortlist = { name: en["lists.addToShortlist"] as string };
    for (const add of screen.getAllByRole("button", shortlist)) {
      expect(add).toBeEnabled();
    }
    await user.click(screen.getByTestId("lead-disqualify"));
    await pickOption(user, screen.getByLabelText("Reason *"), "Bad timing");
    const asked = urls.length;
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Disqualify",
      }),
    );

    await waitFor(() =>
      expect(
        screen.getAllByText(en["lead.disqualified"]).length,
      ).toBeGreaterThan(0),
    );
    expect(
      urls.slice(asked).filter((url) => /\/(score|lists)/.test(url)),
    ).toEqual([]);
    // A closed lead keeps its figure and draws no breakdown it cannot read.
    expect(screen.queryByText(en["lead.dims.notRead"] as string)).toBeNull();
    await openLeadActions(user);
    const offered = screen.getAllByRole("button", shortlist);
    expect(offered.length).toBeGreaterThan(0);
    for (const add of offered) {
      expect(add).toBeDisabled();
    }
  });

  it("reads all three for a live lead", async () => {
    const { urls } = leadBackend(null);
    render(<LeadScreen id="l-1" />);

    await waitFor(() => {
      expect(urls.some((url) => url.includes("/score"))).toBe(true);
      expect(urls.some((url) => url.includes("/lists"))).toBe(true);
      expect(urls.some((url) => url.includes("/tags"))).toBe(true);
    });
  });
});
