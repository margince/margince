/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { en as englishCopy } from "../../../i18n/en";
import { renderWithQueryClient } from "../../../testing/queryrender";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  permissionDenied,
} from "../../../testing/story-utils";
import { DealProductsCard } from "./dealproducts";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type DealProduct = components["schemas"]["DealProduct"];

const DEAL = "d-1";
const ROUTE = `/deals/${DEAL}/products`;

const FROM_OFFER: DealProduct[] = [
  {
    product_id: "p-erp",
    product_name: "ERP licence",
    source: "offer",
    amount_minor: 1_200_000,
    currency: "EUR",
    component_kind: "software",
    updated_at: "2026-10-01T09:00:00Z",
  },
];

function show(refusedReasonId?: string) {
  renderWithQueryClient(
    <DealProductsCard
      canWrite
      dealId={DEAL}
      typedAmount={null}
      refusedReasonId={refusedReasonId}
    />,
  );
}

describe("the deal's products", () => {
  it("lists each product with its amount and where it came from", async () => {
    installFetchStub({
      [`GET /deals/${DEAL}/lines`]: () =>
        jsonResponse({
          mode: "estimate",
          lines: [],
          currency: "EUR",
          writable: true,
        }),
      "GET /me": meRoute({ deal: ["read", "update"] }),
      [`GET ${ROUTE}`]: () => jsonResponse({ data: FROM_OFFER, tag: "read-1" }),
    });
    show();
    expect(await screen.findByText("ERP licence")).toBeTruthy();
    expect(screen.getByText("€12,000.00")).toBeTruthy();
    expect(
      screen.getByText(englishCopy["deal.products.fromOffer"]),
    ).toBeTruthy();
  });

  it("says a deal with no products has none yet", async () => {
    installFetchStub({
      [`GET /deals/${DEAL}/lines`]: () =>
        jsonResponse({
          mode: "estimate",
          lines: [],
          currency: "EUR",
          writable: true,
        }),
      [`GET ${ROUTE}`]: () => jsonResponse({ data: [], tag: "empty" }),
    });
    show();
    expect(await screen.findByText(/No products yet/)).toBeTruthy();
  });

  it("tells a reader who may not see the products so, rather than showing none", async () => {
    installFetchStub({
      [`GET /deals/${DEAL}/lines`]: () =>
        jsonResponse({
          mode: "estimate",
          lines: [],
          currency: "EUR",
          writable: true,
        }),
      [`GET ${ROUTE}`]: () => permissionDenied(),
    });
    show();
    expect(
      await screen.findByText(englishCopy["deal.products.denied"]),
    ).toBeTruthy();
    expect(screen.queryByText(/No products yet/)).toBeNull();
  });

  it.each(["offer", "manual"])(
    "opens %s products from the report and consumes the address",
    async (source) => {
      globalThis.history.replaceState(null, "", "#/deals/d-1?edit=products");
      installFetchStub({
        [`GET ${ROUTE}`]: () =>
          jsonResponse({
            data: FROM_OFFER.map((product) => ({ ...product, source })),
          }),
        [`GET /deals/${DEAL}/lines`]: () =>
          jsonResponse({
            mode: "estimate",
            lines: [],
            currency: "EUR",
            writable: true,
            unallocated_minor: 30000,
          }),
      });
      show();
      const dialog = await screen.findByRole("dialog");
      expect(within(dialog).getByDisplayValue("ERP licence")).toBeTruthy();
      expect(
        within(dialog).getAllByLabelText(englishCopy["deal.lines.description"]),
      ).toHaveLength(2);
      expect(globalThis.location.hash).not.toContain("edit=products");
      await userEvent.setup().keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      globalThis.history.replaceState(null, "", "#/");
    },
  );
  it("refuses the edit on a deal that takes no changes, and points at why", async () => {
    installFetchStub({
      [`GET /deals/${DEAL}/lines`]: () =>
        jsonResponse({
          mode: "estimate",
          lines: [],
          currency: "EUR",
          writable: true,
        }),
      [`GET ${ROUTE}`]: () => jsonResponse({ data: FROM_OFFER, tag: "read-1" }),
    });
    show("deal-refused");
    const edit = await screen.findByRole("button", {
      name: englishCopy["deal.lines.edit"],
    });
    expect(edit.getAttribute("aria-describedby")).toContain("deal-refused");
    expect(edit.getAttribute("aria-disabled")).toBe("true");
    await userEvent.setup().click(edit);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
