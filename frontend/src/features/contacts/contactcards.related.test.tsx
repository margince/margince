// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { type Translator, translate } from "../../i18n";
import { en } from "../../i18n/en";
import { FIXTURE_TIMEZONE } from "../../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import {
  ContactCommitmentsCard,
  ContactRelatedDealsCard,
} from "./contactcards";
import { commitmentAnchor, showCommitment } from "./contactpromises";
import { contactDims } from "./contactstanding";
import { contactFigures } from "./contactstandingfigures";

// The overview's Commitments card lists what How it stands counts: the tasks
// a user filed and the promises read from conversations, each once. Related
// deals lists the open deals a seat, a meeting or a task ties to the contact.
// It names a role only where a seat records one.

type Contact360 = components["schemas"]["Contact360"];
type Activity = components["schemas"]["Activity"];
type RelatedDeal = NonNullable<
  Contact360["commercial"]
>["related_deals"][number];

const NOW = "2026-08-25T12:00:00Z";
const DAY = 86_400_000;

const CAPTURED = {
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-08-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
} as const;

function task(over: Partial<Activity> = {}): Activity {
  return {
    id: "t-offer",
    kind: "task",
    subject: "Send the offer",
    occurred_at: NOW,
    occurred_precision: "instant",
    offers_email: false,
    due_at: new Date(Date.parse(NOW) + 5 * DAY).toISOString(),
    is_done: false,
    writable: true,
    version: 2,
    ...CAPTURED,
    ...over,
  };
}

const OFFER_DEAL: RelatedDeal = {
  deal: {
    deal_id: "d-1",
    title: "Fleet offer",
    stage: "Proposal",
    amount_minor: 4_200_000,
    currency: "EUR",
  },
  basis: "meeting",
};

function view(over: Partial<Contact360> = {}): Contact360 {
  return {
    as_of: NOW,
    contact: { id: "p-1", full_name: "Dana Buyer", ...CAPTURED },
    sections_omitted: [],
    claims: [],
    next_steps: { data: [task()], page: { has_more: false } },
    commercial: {
      role: null,
      related_deals: [OFFER_DEAL],
      committee: [],
    },
    ...over,
  };
}

function renderCards(page: Contact360) {
  render(
    <StoryProviders>
      <ContactCommitmentsCard
        view={page}
        firstName="Dana"
        onAllTasks={() => undefined}
      />
      <ContactRelatedDealsCard view={page} onOpenDeals={() => undefined} />
    </StoryProviders>,
  );
}

function card(title: string): HTMLElement {
  const heading = screen.getByText(title);
  const panel = heading.closest("section") ?? heading.parentElement;
  if (!panel) throw new Error(`no card titled ${title}`);
  return panel instanceof HTMLElement ? panel : document.body;
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date(NOW));
  window.location.hash = "";
  installFetchStub({
    "GET /me": meRoute({ activity: ["read", "update"], deal: ["read"] }),
    "GET /activities/t-offer": () => jsonResponse(task()),
  });
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("an upcoming offer task filed to the contact and a deal they met on", () => {
  it("shows the one commitment How it stands counts, with its date", () => {
    const page = view();
    renderCards(page);
    const t: Translator = (key, params) => translate("en", key, params);
    const promises = contactDims(page, t, "en").find(
      (dim) => dim.key === "promises",
    );
    expect(promises?.value).toBe("1 open");
    expect(
      screen.getByRole("button", { name: "Send the offer" }),
    ).toBeInTheDocument();
    expect(screen.getByText(/Due 30 Aug/)).toBeInTheDocument();
    expect(screen.queryByText(/Due today|Overdue/)).toBeNull();
  });

  it("opens the task from its row", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderCards(view());
    await user.click(screen.getByRole("button", { name: "Send the offer" }));
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("lists the deal once, says it was a shared meeting, and asserts no role", () => {
    renderCards(view());
    expect(
      screen.getByText(en["contact.card.relatedDeals"]),
    ).toBeInTheDocument();
    expect(
      screen.getByText(new RegExp(en["contact.related.meeting"])),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(
        new RegExp(
          [
            en["contact.related.stakeholder"],
            en["co.roleLabel.economic_buyer"],
            en["co.roleLabel.champion"],
          ].join("|"),
        ),
      ),
    ).toBeNull();
    expect(screen.queryByText(en["contact.card.noEconomicBuyer"])).toBeNull();
    expect(screen.getAllByRole("button", { name: "Fleet offer" })).toHaveLength(
      1,
    );
  });

  it("opens the deal from its row", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderCards(view());
    await user.click(screen.getByRole("button", { name: "Fleet offer" }));
    expect(window.location.hash).toBe("#/deals/d-1");
  });

  it("names the same deal in the open-deal figure", () => {
    const t: Translator = (key, params) => translate("en", key, params);
    const figure = contactFigures(view(), {
      t,
      locale: "en",
      zone: FIXTURE_TIMEZONE,
    }).find((cell) => cell.key === "openDeal");
    expect(figure?.detail).toBe("Fleet offer");
    expect(figure?.opens).toEqual({ deal: "d-1" });
  });

  it("leads from the count to the row it counts", () => {
    renderCards(view());
    showCommitment("t-offer");
    expect(document.activeElement?.id).toBe(commitmentAnchor("t-offer"));
  });
});

describe("the Commitments card", () => {
  it("lists a taken-over promise once, as its task with who took it", () => {
    renderCards(
      view({
        claims: [
          {
            id: "c-1",
            kind: "commitment_ours",
            body: "Send the offer",
            source_activity_id: "a-1",
            occurred_precision: "instant",
            source_quote: "I'll send the offer next week.",
            status: "open",
            needs_review: false,
            task_activity_id: "t-offer",
            taken_by_user_id: "u-2",
            taken_by_name: "Kim Rep",
            taken_at: "2026-08-20T09:00:00Z",
          },
        ],
      }),
    );
    expect(
      screen.getAllByRole("button", { name: "Send the offer" }),
    ).toHaveLength(1);
    expect(screen.queryByText(/^Team:/)).toBeNull();
    expect(screen.getAllByText(/Kim Rep/)).toHaveLength(1);
  });

  it("leaves a system reminder to the Open tasks card", () => {
    renderCards(
      view({
        next_steps: {
          data: [
            task({
              id: "t-check",
              subject: "Check in",
              captured_by: "system:check-in",
            }),
          ],
          page: { has_more: false },
        },
      }),
    );
    expect(screen.queryByText("Check in")).toBeNull();
  });

  it("says when filed tasks run past what the read holds", () => {
    renderCards(
      view({ next_steps: { data: [task()], page: { has_more: true } } }),
    );
    expect(
      screen.getByText(en["contact.commitments.capped"]),
    ).toBeInTheDocument();
  });
});

describe("the Related deals card", () => {
  it("names a seat's role as recorded", () => {
    const seated: RelatedDeal = {
      ...OFFER_DEAL,
      basis: "stakeholder",
      role: "economic_buyer",
    };
    renderCards(
      view({
        commercial: {
          deal: seated.deal,
          role: "economic_buyer",
          related_deals: [seated],
          committee: [],
        },
      }),
    );
    expect(
      screen.getByText(
        new RegExp(
          `${en["contact.related.stakeholder"]}: ${en["co.roleLabel.economic_buyer"]}`,
        ),
      ),
    ).toBeInTheDocument();
  });

  it("offers the employer's deals when no deal is tied to the contact", async () => {
    const user = userEvent.setup({ advanceTimers: vi.advanceTimersByTime });
    renderCards(
      view({
        contact: {
          id: "p-1",
          full_name: "Dana Buyer",
          employer: { company_id: "co-1", company_name: "Kunde GmbH" },
          ...CAPTURED,
        },
        commercial: {
          role: null,
          related_deals: [],
          committee: [],
        },
      }),
    );
    const deals = card(en["contact.card.relatedDeals"]);
    expect(
      within(deals).getByText(en["contact.commercial.noDeal"]),
    ).toBeInTheDocument();
    await user.click(
      within(deals).getByRole("button", {
        name: en["contact.card.companyDeals"],
      }),
    );
    expect(window.location.hash).toBe("#/companies/co-1/deals");
  });

  it("says the deals are hidden when the section is withheld", () => {
    renderCards(
      view({ commercial: undefined, sections_omitted: ["commercial"] }),
    );
    expect(
      screen.getByText(en["contact.commercial.withheld"]),
    ).toBeInTheDocument();
  });
});
