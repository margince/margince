/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "@testing-library/jest-dom/vitest";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  emptyPage,
  jsonResponse,
  renderCards,
  renderRail,
  stub,
  view,
} from "./companyrail.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// The signed-in reader of every stubbed `/me`.
const ME = meFixture().user.id;

function contact(
  id: string,
  name: string,
  score: number,
  over: Record<string, unknown> = {},
) {
  return {
    contact_id: id,
    attachable: true,
    full_name: name,
    title: "Head of Fleet",
    primary_email: `${id}@brandt.example`,
    strength: { score, bucket: "moderate", factors: {} },
    deal_roles: [],
    consent: {},
    ...over,
  };
}

function deal(id: string, name: string, over: Record<string, unknown> = {}) {
  return {
    deal_id: id,
    name,
    status: "open",
    stage_name: "Proposal",
    amount: { amount_minor: 4_800_000, currency: "EUR" },
    expected_close_date: "2026-09-30",
    stalled: false,
    ...over,
  };
}

function deals(rows: unknown[]) {
  return {
    data: rows,
    page: emptyPage,
    won_lifetime: { amount_minor: 0, currency: null },
    lost_count: 0,
  };
}

// The section a card's heading opens.
function card(name: string): HTMLElement {
  const section = screen.getByRole("heading", { name }).closest("section");
  if (!section) {
    throw new Error(`no card named ${name}`);
  }
  return section;
}

describe("the Overview's Contacts card", () => {
  it("draws the two strongest contacts as cards with their seat and address", () => {
    stub();
    renderCards({
      view: view({
        contacts: {
          data: [
            contact("p-1", "Ravi Weak", 10),
            contact("p-2", "Dana Buyer", 80, {
              deal_roles: [{ deal_id: "d-1", role: "champion" }],
            }),
            contact("p-3", "Lena Middle", 40),
          ],
          page: emptyPage,
        },
      }),
    });
    const contacts = within(card("Contacts"));
    expect(
      contacts.getByRole("link", { name: /^DB\s*Dana Buyer$/ }),
    ).toHaveAttribute("href", "/#/contacts/p-2");
    expect(contacts.getByText("Lena Middle")).toBeInTheDocument();
    expect(contacts.queryByText("Ravi Weak")).toBeNull();
    expect(contacts.getByText("Champion")).toBeInTheDocument();
    expect(
      contacts.getAllByText("Head of Fleet · Brandt Automotive GmbH").length,
    ).toBe(2);
  });

  it("stacks its cards as the card list, which keeps a gap between them", () => {
    stub();
    renderCards({
      view: view({
        contacts: {
          data: [
            contact("p-1", "Ravi One", 80),
            contact("p-2", "Dana Two", 40),
          ],
          page: emptyPage,
        },
      }),
    });
    const list = within(card("Contacts")).getByRole("list");
    expect(list).toHaveClass("record-card-list");
    expect(within(list).getAllByRole("listitem")).toHaveLength(2);
  });

  it("says no economic buyer is named while a deal is open and nobody holds the seat", () => {
    stub();
    renderCards({
      view: view({
        contacts: { data: [contact("p-1", "Dana Buyer", 80)], page: emptyPage },
        deals: deals([deal("d-1", "Fleet retrofit")]),
      }),
    });
    expect(
      within(card("Contacts")).getByText(en["co.overview.noEconomicBuyer"]),
    ).toBeInTheDocument();
  });

  it("says nothing about the seat once somebody holds it", () => {
    stub();
    renderCards({
      view: view({
        contacts: {
          data: [
            contact("p-1", "Dana Buyer", 80, {
              deal_roles: [{ deal_id: "d-1", role: "economic_buyer" }],
            }),
          ],
          page: emptyPage,
        },
        deals: deals([deal("d-1", "Fleet retrofit")]),
      }),
    });
    expect(screen.queryByText(en["co.overview.noEconomicBuyer"])).toBeNull();
  });

  it("names the first known seat and draws no pill for a role it does not know", () => {
    stub();
    renderCards({
      view: view({
        contacts: {
          data: [
            contact("p-1", "Dana Buyer", 80, {
              deal_roles: [
                { deal_id: "d-1", role: "toString" },
                { deal_id: "d-2", role: "blocker" },
              ],
            }),
            contact("p-2", "Lena Middle", 40, {
              deal_roles: [
                { deal_id: "d-1", role: "constructor" },
                { deal_id: "d-2", role: "gatekeeper" },
              ],
            }),
          ],
          page: emptyPage,
        },
      }),
    });
    const contacts = card("Contacts");
    expect(within(contacts).getByText("Blocker")).toBeInTheDocument();
    // A prototype name found by a bare index would print the function's source.
    expect(contacts.textContent).not.toMatch(
      /function|toString|constructor|gatekeeper/,
    );
  });

  it("opens the Contacts tab from a link that promises no add", async () => {
    stub();
    const onTab = vi.fn();
    renderCards({ onTab });
    const contacts = within(card("Contacts"));
    expect(contacts.queryByRole("button", { name: /add/i })).toBeNull();
    await userEvent.click(
      contacts.getByRole("button", { name: en["co.overview.allContacts"] }),
    );
    expect(onTab).toHaveBeenCalledWith("contacts");
  });
});

describe("the Overview's Other open tasks card", () => {
  const step = (id: string, over: Record<string, unknown> = {}) => ({
    activity_id: id,
    subject: `Task ${id}`,
    due_at: null,
    overdue: false,
    ...over,
  });

  it("marks each open task by where it stands at the read's own day", () => {
    stub();
    renderCards({
      view: view({
        as_of: "2026-08-13T09:00:00Z",
        next_steps: {
          data: [
            step("t-1", { due_at: "2026-07-25T09:00:00Z", overdue: true }),
            step("t-2", { due_at: "2026-08-19T09:00:00Z" }),
            step("t-3"),
          ],
          page: emptyPage,
        },
      }),
    });
    const list = within(card("Other open tasks"));
    const rows = list.getAllByRole("listitem");
    expect(rows[0]).toHaveTextContent("19 days late");
    expect(rows[1]).toHaveTextContent("In 6 days");
    expect(rows[2]).toHaveTextContent("No date");
  });

  it("names who holds each task, so a colleague's work never reads as the reader's", async () => {
    stub();
    renderCards({
      view: view({
        next_steps: {
          data: [
            step("t-1", { assignee_id: ME, assignee_name: "Alex Reader" }),
            step("t-2", { assignee_id: "u-sam", assignee_name: "Sam Holder" }),
            step("t-3", { assignee_id: null, assignee_name: null }),
          ],
          page: emptyPage,
        },
      }),
    });
    const rows = within(card(en["co.overview.otherOpen"])).getAllByRole(
      "listitem",
    );
    expect(await within(rows[0]).findByText("You")).toBeInTheDocument();
    expect(rows[1]).toHaveTextContent("Sam Holder");
    expect(rows[1]).not.toHaveTextContent("You");
    expect(rows[2]).toHaveTextContent("Unassigned");
    expect(screen.queryByText(/your list/i)).toBeNull();
  });
});

describe("the details and the way in", () => {
  it("leave the strongest route to the head's line, drawing no contact card", () => {
    stub();
    renderRail({
      view: view({
        strength: {
          score: 80,
          bucket: "strong",
          contributor_contact_id: "p-2",
          contact_count: 1,
        },
        contacts: { data: [contact("p-2", "Dana Buyer", 80)], page: emptyPage },
      }),
    });
    expect(screen.queryByRole("link", { name: /Dana Buyer/ })).toBeNull();
  });
});

describe("the company's tags under More details", () => {
  it("gives an archived company no Tags row", () => {
    stub();
    const archived = view();
    renderRail({
      view: view({
        company: { ...archived.company, archived_at: "2026-05-01T00:00:00Z" },
        tags: [{ id: "t-1", name: "Champion", color: "teal" }],
      }),
    });
    expect(screen.queryByText(en["tags.panelTitle"])).toBeNull();
  });

  it("draws no Tags row for an untagged company", async () => {
    stub();
    renderRail();
    const label = await screen.findByText(en["record.details.more"]);
    const fold = label.closest("details");
    if (!fold) {
      throw new Error("More details is no fold");
    }
    // The fold remembers being opened, so it is opened only when shut.
    if (!fold.open) {
      await userEvent.setup().click(label);
    }
    expect(await screen.findByText("Added by")).toBeInTheDocument();
    // A row stands while the tags are read; an empty answer takes it away.
    await waitFor(() =>
      expect(screen.queryByText(en["tags.panelTitle"])).toBeNull(),
    );
  });

  it("shows the tags it carries and changes them through the section's Edit", async () => {
    stub({
      "/tags": () =>
        jsonResponse({
          data: [
            {
              tag_id: "t-1",
              name: "Champion",
              color: "teal",
              archived: false,
              assigned_at: "2026-03-03T10:00:00Z",
            },
          ],
          withheld: false,
        }),
    });
    renderRail({
      view: view({ tags: [{ id: "t-1", name: "Champion", color: "teal" }] }),
    });
    await userEvent.setup().click(screen.getByText(en["record.details.more"]));
    expect(await screen.findByText("Champion")).toBeInTheDocument();
    expect(screen.getByText(en["tags.panelTitle"])).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: en["tags.add"] })).toBeNull();
    expect(
      await screen.findByRole("button", {
        name: `Edit ${en["record.details.more"]}`,
      }),
    ).toBeInTheDocument();
  });
});
