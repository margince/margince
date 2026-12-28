// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { DealScreen } from "./deals";
import {
  deal,
  jsonResponse,
  REP_GRANTS,
  render,
  stubBackend,
} from "./deals.testkit";

type Seat = components["schemas"]["DealCoverageSeat"];
type Grants = NonNullable<Parameters<typeof meFixture>[0]>["allow"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  localStorage.clear();
  window.location.hash = "";
});
beforeEach(() => localStorage.setItem("margince.workspaceSlug", "acme"));

const seat = (id: string, role = "champion"): Seat => ({
  contact_id: id,
  contact_name: `Contact ${id}`,
  role,
  engaged: true,
});

const colleague = (id: string) => ({
  user_id: id,
  display_name: `Colleague ${id}`,
  strength_bucket: "strong",
  interactions_90d: 3,
  last_at: "2026-08-20T09:00:00Z",
});

// A deal whose coverage is the `seats` array, so a removal changes the next
// read. `asked` is every URL the page requested.
function openDeal(
  seats: Seat[],
  opts: {
    archived?: boolean;
    allow?: Grants;
    coverage?: Partial<components["schemas"]["DealCoverage"]> | "refused";
  } = {},
) {
  const d = deal({
    id: "x",
    archived_at: opts.archived ? "2026-07-13T00:00:00Z" : null,
  });
  const backend = stubBackend([d], { single: d });
  const asked: string[] = [];
  vi.stubGlobal(
    "fetch",
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = String(request ? request.url : input);
      asked.push(url);
      if (url.endsWith("/me")) {
        return jsonResponse(meFixture({ allow: opts.allow ?? REP_GRANTS }));
      }
      if (request?.method === "POST" && url.includes("/relationships")) {
        const body = await request.clone().json();
        seats.push(seat(body.contact_id, body.role));
        return jsonResponse({ id: "rel-new", ...body }, 201);
      }
      if (url.includes("/contacts")) {
        return jsonResponse({
          data: [{ id: "new-1", full_name: "Mai Trần" }],
          page: { next_cursor: null },
        });
      }
      if (request?.method === "DELETE") {
        seats.splice(0, 1);
        return new Response(null, { status: 204 });
      }
      if (url.includes("/deals/x/coverage")) {
        if (opts.coverage === "refused") {
          return jsonResponse({ status: 500, title: "Failed" }, 500);
        }
        return jsonResponse({
          deal_id: "x",
          max_engaged_seats: 1,
          stakeholders: seats,
          our_side: [colleague("u1"), colleague("u2"), colleague("u3")],
          risks: [],
          sections_omitted: [],
          ...opts.coverage,
        });
      }
      if (url.includes("/relationships")) {
        return jsonResponse({
          data: seats.map((each, index) => ({
            id: `rel-${index}`,
            kind: "deal_stakeholder",
            deal_id: "x",
            contact_id: each.contact_id,
            role: each.role,
            can_archive: true,
            can_update: true,
            is_current_primary: false,
            source: "manual",
            captured_by: "human:u-1",
            version: 1,
            created_at: "2026-01-01T00:00:00Z",
            updated_at: "2026-01-01T00:00:00Z",
          })),
          page: { next_cursor: null },
        });
      }
      return backend(input, init);
    },
  );
  render(<DealScreen id="x" />);
  return { asked, coverageReads: () => asked.filter(isCoverage).length };
}

const isCoverage = (url: string) => url.includes("/deals/x/coverage");

const contactsTab = () =>
  screen.findByRole("button", { name: new RegExp(`^${en["tab.contacts"]}`) });

describe("DealScreen: the Contacts tab", () => {
  it("sits after History and before Deal Room", async () => {
    openDeal([seat("a")]);
    await contactsTab();
    const labels = screen
      .getAllByRole("button", { pressed: false })
      .map((button) => button.textContent ?? "");
    const at = (label: string) =>
      labels.findIndex((text) => text.startsWith(label));
    expect(at(en["tab.history"])).toBeLessThan(at(en["tab.contacts"]));
    expect(at(en["tab.contacts"])).toBeLessThan(at(en["tab.dealRoom"]));
  });

  it("counts their side only: two contacts and three colleagues give 2", async () => {
    openDeal([seat("a"), seat("b")]);
    expect((await contactsTab()).textContent).toContain("2");
  });

  it("counts a contact with two roles once", async () => {
    openDeal([seat("a", "champion"), seat("a", "economic_buyer")]);
    const tab = await contactsTab();
    await waitFor(() => expect(tab.textContent).toContain("1"));
  });

  it("shows no figure for an empty committee", async () => {
    openDeal([]);
    const tab = await contactsTab();
    await waitFor(() => expect(tab.textContent).toBe(en["tab.contacts"]));
  });

  it("shows no figure when the reader may not see the coverage", async () => {
    openDeal([seat("a")], { coverage: { sections_omitted: ["stakeholders"] } });
    const tab = await contactsTab();
    await waitFor(() => expect(tab.textContent).toBe(en["tab.contacts"]));
  });

  it("shows no figure when the coverage read fails", async () => {
    openDeal([seat("a")], { coverage: "refused" });
    const tab = await contactsTab();
    expect(tab.textContent).toBe(en["tab.contacts"]);
  });

  it("holds the Committee card, and the Overview no longer does", async () => {
    openDeal([seat("a")]);
    await contactsTab();
    expect(
      screen.queryByRole("button", { name: en["rel.addStakeholder"] }),
    ).toBeNull();
    await userEvent.click(await contactsTab());
    expect(await screen.findByText("Contact a")).toBeTruthy();
    expect(
      await screen.findByRole("button", { name: en["rel.addStakeholder"] }),
    ).toBeTruthy();
  });

  it("drops the figure when a stakeholder is removed, without a reload", async () => {
    openDeal([seat("a"), seat("b")]);
    const tab = await contactsTab();
    await waitFor(() => expect(tab.textContent).toContain("2"));
    await userEvent.click(tab);
    await userEvent.click(
      (await screen.findAllByTestId("remove-relationship"))[0],
    );
    const dialog = await screen.findByRole("dialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: en["rel.remove"] }),
    );
    await waitFor(() => expect(tab.textContent).toContain("1"));
    expect(tab.textContent).not.toContain("2");
  });

  const door = async () => {
    const region = await screen.findByRole("region", {
      name: en["focus.signals"],
    });
    return within(region).getByRole("button", { name: en["stat.open"] });
  };

  it("opens the tab from the Engaged figure by mouse", async () => {
    openDeal([seat("a"), seat("b")]);
    await userEvent.click(await door());
    const tab = await contactsTab();
    await waitFor(() => expect(tab.getAttribute("aria-pressed")).toBe("true"));
    expect(document.activeElement).toBe(tab);
  });

  it("opens the tab from Nobody named by keyboard", async () => {
    openDeal([]);
    expect(
      await screen.findByText(en["deal.standing.committee.none"]),
    ).toBeTruthy();
    (await door()).focus();
    await userEvent.keyboard("{Enter}");
    const tab = await contactsTab();
    await waitFor(() => expect(tab.getAttribute("aria-pressed")).toBe("true"));
    expect(document.activeElement).toBe(tab);
  });

  it("shows a reader who may not edit the contacts and no actions", async () => {
    openDeal([seat("a")], {
      allow: { deal: ["read"], relationship: ["read"] },
    });
    await userEvent.click(await contactsTab());
    expect(await screen.findByText("Contact a")).toBeTruthy();
    expect(
      screen.queryByRole("button", { name: en["rel.addStakeholder"] }),
    ).toBeNull();
    expect(screen.queryByTestId("remove-relationship")).toBeNull();
  });

  it("refreshes the figure, the footer and Engaged after a stakeholder is added", async () => {
    const { coverageReads } = openDeal([seat("a"), seat("b")]);
    const tab = await contactsTab();
    await waitFor(() => expect(tab.textContent).toContain("2"));
    expect(coverageReads()).toBe(1);
    await userEvent.click(tab);
    await userEvent.click(
      await screen.findByRole("button", { name: en["rel.addStakeholder"] }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await userEvent.type(
      dialog.getByRole("textbox", { name: en["rel.role"] }),
      "champion",
    );
    await userEvent.type(
      dialog.getByRole("combobox", { name: en["search.kind.contact"] }),
      "mai",
    );
    await userEvent.click(
      await dialog.findByRole("option", { name: "Mai Trần" }),
    );
    await userEvent.click(screen.getByTestId("add-relationship-submit"));

    await waitFor(() => expect(tab.textContent).toContain("3"));
    expect(
      await screen.findByText(
        en["deal.committee.foot"]
          .replace("{named}", "3")
          .replace("{named}", "3")
          .replace("{engaged}", "3"),
      ),
    ).toBeTruthy();
    expect(coverageReads()).toBe(2);
    await userEvent.click(
      screen.getByRole("button", { name: en["tab.overview"] }),
    );
    expect(
      await screen.findByText(
        en["deal.focus.engagedOf"]
          .replace("{engaged}", "3")
          .replace("{named}", "3"),
      ),
    ).toBeTruthy();
  });

  it("opens on the tab the address names", async () => {
    window.location.hash = "#/deals/x?tab=contacts";
    openDeal([seat("a")]);
    expect((await contactsTab()).getAttribute("aria-pressed")).toBe("true");
    expect(await screen.findByText("Contact a")).toBeTruthy();
  });

  it("writes the tab to the address, and Back returns to the one before", async () => {
    openDeal([seat("a")]);
    await userEvent.click(await contactsTab());
    expect(window.location.hash).toBe("#/deals/x?tab=contacts");
    await userEvent.click(
      screen.getByRole("button", { name: new RegExp(`^${en["tab.history"]}`) }),
    );
    expect(window.location.hash).toBe("#/deals/x?tab=history");
    window.history.back();
    await waitFor(async () =>
      expect((await contactsTab()).getAttribute("aria-pressed")).toBe("true"),
    );
  });

  it("opens an unknown tab on the Overview", async () => {
    window.location.hash = "#/deals/x?tab=nonsense";
    openDeal([seat("a")]);
    const tab = await contactsTab();
    expect(tab.getAttribute("aria-pressed")).toBe("false");
  });

  it("opens an archived deal on the Overview when the address names Contacts", async () => {
    window.location.hash = "#/deals/x?tab=contacts";
    openDeal([seat("a")], { archived: true });
    expect(await screen.findByText(en["deal.archivedReadOnly"])).toBeTruthy();
    expect(screen.queryByText(en["deal.committee.title"])).toBeNull();
    expect(
      screen
        .getByRole("button", { name: new RegExp(`^${en["tab.overview"]}`) })
        .getAttribute("aria-pressed"),
    ).toBe("true");
  });

  it("gives an archived deal no tab and no coverage request", async () => {
    const { asked } = openDeal([seat("a")], { archived: true });
    expect(await screen.findByText(en["deal.archivedReadOnly"])).toBeTruthy();
    expect(
      screen.queryByRole("button", {
        name: new RegExp(`^${en["tab.contacts"]}`),
      }),
    ).toBeNull();
    expect(asked.filter((url) => url.includes("/coverage"))).toEqual([]);
  });
});
