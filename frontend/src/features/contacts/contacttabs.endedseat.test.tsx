/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { scopeQueryKey } from "../../components/relationships.edges";
import { UTC_ZONE } from "../../format/timezone";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { pretendReaderZone } from "../../testing/readerzone.testkit";
import { jsonResponse, stubWithSession } from "../../testing/story-utils";
import { ContactDealsTab } from "./contactdeals";

type Contact360 = components["schemas"]["Contact360"];
type Deal = components["schemas"]["Deal"];
type Relationship = components["schemas"]["Relationship"];

const DEAL: Deal = {
  id: "d-1",
  name: "Fleet renewal 2026",
  pipeline_id: "pl-1",
  stage_id: "s-1",
  status: "open",
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
};

const EDGE: Relationship = {
  id: "r-1",
  kind: "deal_stakeholder",
  contact_id: "p-1",
  deal_id: "d-1",
  role: "economic_buyer",
  ended_at: "2026-07-31",
  is_current_primary: false,
  can_update: true,
  source: "manual",
  captured_by: "human:u-1",
  version: 3,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-08-01T08:00:00Z",
};

beforeEach(() => {
  pretendReaderZone(UTC_ZONE);
  stubWithSession({ "GET /deals/d-1": () => jsonResponse(DEAL) }, {});
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

// One seat on the deal above, current or ended as the case says.
function viewWithSeat(seatCurrent?: boolean): Contact360 {
  return {
    as_of: "2026-08-13T09:00:00Z",
    contact: {
      id: "p-1",
      full_name: "Dana Buyer",
      source: "manual",
      captured_by: "human:u-1",
      created_at: "2026-06-01T08:00:00Z",
      updated_at: "2026-08-01T08:00:00Z",
    },
    sections_omitted: [],
    deal_roles: {
      data: [
        {
          relationship_id: "r-1",
          deal_id: "d-1",
          deal_title: "Fleet renewal 2026",
          role: "economic_buyer",
          seat_current: seatCurrent,
        },
      ],
      page: { has_more: false },
    },
  };
}

function drawTab(
  view: Contact360,
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } }),
) {
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ContactDealsTab view={view} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("an ended seat on the deals tab", () => {
  // A seat whose End day has passed stays listed as history. Both the card and
  // the row drawn before the deal is read say so.
  it("marks a seat that has ended, on the card and on the row", async () => {
    drawTab(viewWithSeat(false));
    expect(screen.getByText(/No longer on this deal/)).toBeTruthy();
    expect(
      await screen.findByText(englishCopy["contact.deals.seatEnded"]),
    ).toBeTruthy();
  });

  it("marks nothing on a current seat", () => {
    drawTab(viewWithSeat(true));
    expect(screen.queryByText(/No longer on this deal/)).toBeNull();
  });

  // The deal's Committee card lists only current seats, so this tab is where
  // a wrong End date on an ended seat is put right.
  it("offers the seat's Edit to a reader who may change it", async () => {
    stubWithSession(
      {
        "GET /deals/d-1": () => jsonResponse(DEAL),
        "GET /relationships": () => jsonResponse({ data: [EDGE], page: {} }),
      },
      { relationship: ["read", "update"] },
    );
    drawTab(viewWithSeat(false));
    expect(
      await screen.findByRole("button", {
        name: "Edit role on Fleet renewal 2026",
      }),
    ).toBeTruthy();
  });

  it("finds the seat's edge on a later page of the contact's edges", async () => {
    stubWithSession(
      {
        "GET /deals/d-1": () => jsonResponse(DEAL),
        "GET /relationships": (_body, url) =>
          url.searchParams.get("cursor") === "next"
            ? jsonResponse({ data: [EDGE], page: { has_more: false } })
            : jsonResponse({
                data: [{ ...EDGE, id: "r-other", deal_id: "d-2" }],
                page: { has_more: true, next_cursor: "next" },
              }),
      },
      { relationship: ["read", "update"] },
    );
    drawTab(viewWithSeat(false));
    expect(
      await screen.findByRole("button", {
        name: "Edit role on Fleet renewal 2026",
      }),
    ).toBeTruthy();
  });

  // A deal this reader may not open settles on the seat's row, which keeps Edit.
  it("offers Edit on the row of a deal the reader may not open", async () => {
    stubWithSession(
      {
        "GET /deals/d-1": () => jsonResponse({ status: 404 }, 404),
        "GET /relationships": () => jsonResponse({ data: [EDGE], page: {} }),
      },
      { relationship: ["read", "update"] },
    );
    drawTab(viewWithSeat(false));
    expect(
      await screen.findByRole("button", {
        name: "Edit role on Fleet renewal 2026",
      }),
    ).toBeTruthy();
  });

  // The seat hangs on the deal, so a colleague's deal withholds its Edit.
  it("offers no Edit on a seat the server says the reader may not change", async () => {
    stubWithSession(
      {
        "GET /deals/d-1": () =>
          jsonResponse({ ...DEAL, name: "Their renewal" }),
        "GET /deals/d-2": () =>
          jsonResponse({ ...DEAL, id: "d-2", name: "Own expansion" }),
        "GET /relationships": () =>
          jsonResponse({
            data: [
              { ...EDGE, can_update: false },
              { ...EDGE, id: "r-2", deal_id: "d-2" },
            ],
            page: {},
          }),
      },
      { relationship: ["read", "update"] },
    );
    const view = viewWithSeat(false);
    const theirs = view.deal_roles?.data ?? [];
    drawTab({
      ...view,
      deal_roles: {
        data: [
          ...theirs,
          {
            relationship_id: "r-2",
            deal_id: "d-2",
            deal_title: "Own expansion",
            role: "user",
            seat_current: false,
          },
        ],
        page: { has_more: false },
      },
    });
    // A card holds its Edit back until its deal is read, and only a read deal
    // shows this name. Both seats share one read, so the reader's own Edit
    // shows that the answers have landed too.
    await screen.findByRole("link", { name: /Their renewal/ });
    await screen.findByRole("button", { name: "Edit role on Own expansion" });
    expect(
      screen.queryByRole("button", { name: "Edit role on Fleet renewal 2026" }),
    ).toBeNull();
  });

  // The seat's edge is already cached, so only the missing grant withholds it.
  it("offers no Edit without the grant to change a relationship", async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    client.setQueryData(
      [
        ...scopeQueryKey({ contact_id: "p-1" }),
        "deal_stakeholder",
        "every-page",
      ],
      [EDGE],
    );
    drawTab(viewWithSeat(false), client);
    await screen.findByRole("link", { name: /Fleet renewal 2026/ });
    expect(screen.queryByRole("button", { name: /Edit role on/ })).toBeNull();
  });
});
