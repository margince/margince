// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  act,
  cleanup,
  fireEvent,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { formatDayMonth, formatMoney } from "../../format/format";
import { UTC_ZONE } from "../../format/timezone";
import { translate } from "../../i18n";
import { meFixture } from "../../testing/mefixture";
import { DealScreen } from "./deals";
import {
  type Deal,
  deal,
  jsonResponse,
  type Offer,
  offer,
  REP_GRANTS,
  render,
  stubBackend,
} from "./deals.testkit";

// The deal page's offers panel, its History tab and its Email verb.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
  localStorage.clear();
});

const offerReads = { count: 0 };

function stubDealBackend(
  onRecord: Deal,
  offers: Offer[],
  onCreateOffer?: (body: unknown, headers: Headers) => unknown,
) {
  return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const request = input instanceof Request ? input : null;
    const url = String(request ? request.url : input);
    const method = request ? request.method : (init?.method ?? "GET");
    // The deal's products, in the list-and-tag shape the card reads. Without
    // this the deal's own route answers it with the deal record.
    if (/\/deals\/[^/]+\/products$/.test(new URL(url, "http://x").pathname)) {
      return jsonResponse({ data: [], tag: "empty" });
    }
    if (url.includes("/me")) {
      return jsonResponse(meFixture({ allow: REP_GRANTS }));
    }
    if (url.includes("/pipelines")) {
      return jsonResponse({ data: [], page: { next_cursor: null } });
    }
    if (url.includes("/context")) {
      return jsonResponse({ anchor: { type: "deal", id: "d1" }, sections: [] });
    }
    if (method === "POST" && url.includes("/offers")) {
      const body = request
        ? await request.json()
        : JSON.parse(String(init?.body));
      const answer = await onCreateOffer?.(
        body,
        new Headers(request ? request.headers : init?.headers),
      );
      if (answer instanceof Response) return answer;
      return jsonResponse(
        offer({ id: "new-offer", currency: body.currency }),
        201,
      );
    }
    if (url.includes("/offers")) {
      offerReads.count += 1;
      return jsonResponse({ data: offers, page: { next_cursor: null } });
    }
    if (url.includes("/history")) {
      return jsonResponse({
        data: [
          {
            id: "h1",
            actor_type: "human",
            actor_id: "u1",
            actor_name: "Demo Admin",
            action: "update",
            occurred_at: "2026-07-13T10:00:00Z",
            summary: "Deal amount changed",
          },
        ],
        page: { next_cursor: null },
      });
    }
    if (url.includes("/stakeholders")) {
      return jsonResponse({ data: [], page: { next_cursor: null } });
    }
    if (url.includes("/activities")) {
      return jsonResponse({ data: [], page: { next_cursor: null } });
    }
    if (url.includes("/commitments")) {
      return jsonResponse({ complete: true, has_more: false, data: [] });
    }
    if (url.includes("/deals/")) {
      return jsonResponse(onRecord);
    }
    return jsonResponse({ data: [], page: { next_cursor: null } });
  });
}

describe("DealScreen offers panel", () => {
  it("lists each offer as a row: its number and version, when it was written and its net, and its status in words", async () => {
    vi.stubGlobal(
      "fetch",
      stubDealBackend(deal({}), [
        offer({
          id: "o1",
          offer_number: "OFF-0001",
          revision: 1,
          status: "sent",
          gross_minor: 119_000,
          currency: "EUR",
        }),
      ]),
    );
    render(<DealScreen id="d1" />);
    const title = translate("en", "deal.offers.rowTitle", {
      number: "OFF-0001",
      revision: "1",
    });
    expect(await screen.findByText(title)).toBeTruthy();
    expect(
      screen.getByText(
        translate("en", "deal.offers.rowSub", {
          date: formatDayMonth("2026-06-01T00:00:00Z", "en", UTC_ZONE),
          net: formatMoney(100_000, "EUR", "en"),
        }),
      ),
    ).toBeTruthy();
    expect(
      screen.getByText(translate("en", "commercial.offer.sent")),
    ).toBeTruthy();
    expect(screen.queryByText("sent")).toBeNull();
  });

  it("creating a new offer posts a draft and navigates to it", async () => {
    const creates: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      stubDealBackend(deal({ currency: "EUR" }), [], (body) =>
        creates.push(body),
      ),
    );
    render(<DealScreen id="d1" />);
    await waitFor(() =>
      expect(screen.getAllByText("Fleet retrofit")[0]).toBeTruthy(),
    );
    await userEvent.click(screen.getByRole("button", { name: "New offer" }));
    await waitFor(() => expect(creates).toHaveLength(1));
    expect(creates[0]).toMatchObject({ currency: "EUR", source: "manual" });
    await waitFor(() =>
      expect(window.location.hash).toBe("#/offers/new-offer"),
    );
  });

  it("a double click on New offer posts one draft, under an idempotency key", async () => {
    const keys: (string | null)[] = [];
    const { promise, resolve } = Promise.withResolvers<void>();
    vi.stubGlobal(
      "fetch",
      stubDealBackend(deal({ currency: "EUR" }), [], (_body, headers) => {
        keys.push(headers.get("Idempotency-Key"));
        return promise;
      }),
    );
    render(<DealScreen id="d1" />);
    const newOffer = await screen.findByRole("button", { name: "New offer" });
    fireEvent.click(newOffer);
    await act(async () => {
      await Promise.resolve();
    });
    fireEvent.click(newOffer);
    resolve();
    await waitFor(() =>
      expect(window.location.hash).toBe("#/offers/new-offer"),
    );
    expect(keys).toHaveLength(1);
    expect(keys[0]).toMatch(/^[0-9a-f-]{36}$/);
  });

  it("says so of a create the server cannot vouch for, reads the offers again, and sends the next press under a new key", async () => {
    const keys: (string | null)[] = [];
    vi.stubGlobal(
      "fetch",
      stubDealBackend(deal({ currency: "EUR" }), [], (_body, headers) => {
        keys.push(headers.get("Idempotency-Key"));
        const failed = { status: 409, code: "idempotency_key_failed" };
        return keys.length === 1 ? jsonResponse(failed, 409) : undefined;
      }),
    );
    render(<DealScreen id="d1" />);
    const user = userEvent.setup();
    const newOffer = await screen.findByRole("button", { name: "New offer" });
    const readsBefore = offerReads.count;
    await user.click(newOffer);
    await screen.findByText(translate("en", "offer.writeUnsure"));
    await waitFor(() => expect(offerReads.count).toBeGreaterThan(readsBefore));
    await user.click(newOffer);
    await waitFor(() => expect(keys).toHaveLength(2));
    expect(keys[1]).not.toBe(keys[0]);
  });
});

describe("DealScreen — History tab", () => {
  it("shows record changes on the Changes cut of the chronology", async () => {
    vi.stubGlobal("fetch", stubDealBackend(deal({}), []));
    render(<DealScreen id="d1" />);

    await waitFor(() =>
      expect(screen.getByRole("button", { name: /history/i })).toBeTruthy(),
    );
    await userEvent.click(screen.getByRole("button", { name: /history/i }));
    await userEvent.click(screen.getByRole("button", { name: "Changes" }));

    await screen.findByText(
      translate("en", "history.verb.update", { subject: "Demo Admin" }),
    );
  });
});

describe("DealScreen — the header's Email verb", () => {
  it("carries the same Email verb every record header does", async () => {
    const d = deal({ id: "x", version: 4 });
    vi.stubGlobal("fetch", stubBackend([d], { single: d }));
    render(<DealScreen id="x" />);
    const verb = await screen.findByRole("button", { name: "Email" });
    expect(verb.querySelector("[data-icon='mail']")).toBeTruthy();
    expect(verb.hasAttribute("disabled")).toBe(false);
  });
});
