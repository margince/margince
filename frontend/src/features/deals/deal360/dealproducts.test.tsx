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

// The products a deal sells. The accepted offer fills them and a writer may set
// them by hand; product reports read them. A deal with no accepted offer had no
// screen to set them on, so it was missing from every product report.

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
      currency="EUR"
      typedAmount={null}
      refusedReasonId={refusedReasonId}
    />,
  );
}

describe("the deal's products", () => {
  it("lists each product with its amount and where it came from", async () => {
    installFetchStub({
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
      [`GET ${ROUTE}`]: () => jsonResponse({ data: [], tag: "empty" }),
    });
    show();
    expect(await screen.findByText(/No products yet/)).toBeTruthy();
  });

  it("says an emptied list takes the products from an accepted offer", async () => {
    installFetchStub({
      "GET /products": () =>
        jsonResponse({ data: [], next_cursor: null, has_more: false }),
      [`GET ${ROUTE}`]: () => jsonResponse({ data: [], tag: "empty" }),
    });
    show();
    await userEvent.click(
      await screen.findByRole("button", {
        name: englishCopy["deal.products.edit"],
      }),
    );

    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByText(englishCopy["deal.products.emptyTakesOffer"]),
    ).toBeTruthy();
  });

  it("tells a reader who may not see the products so, rather than showing none", async () => {
    installFetchStub({ [`GET ${ROUTE}`]: () => permissionDenied() });
    show();
    expect(
      await screen.findByText(englishCopy["deal.products.denied"]),
    ).toBeTruthy();
    expect(screen.queryByText(/No products yet/)).toBeNull();
  });

  it.each([
    ["offer", true],
    ["manual", false],
  ] as const)(
    "shows the replacement warning for %s products: %s",
    async (source, warned) => {
      const rows = FROM_OFFER.map((row) => ({ ...row, source }));
      installFetchStub({
        [`GET ${ROUTE}`]: () => jsonResponse({ data: rows, tag: "read-1" }),
      });
      show();
      await userEvent.click(
        await screen.findByRole("button", {
          name: englishCopy["deal.products.edit"],
        }),
      );
      const dialog = await screen.findByRole("dialog");
      const warning = within(dialog).queryByText(
        englishCopy["deal.products.replacesOffer"],
      );
      expect(warning !== null).toBe(warned);
    },
  );

  it("replaces the offer's products with the list set by hand", async () => {
    const sent: unknown[] = [];
    const saved: DealProduct[] = [
      {
        ...FROM_OFFER[0],
        product_id: "p-impl",
        product_name: "Implementation",
        source: "manual",
        amount_minor: 500_000,
      },
    ];
    installFetchStub({
      [`GET ${ROUTE}`]: () => jsonResponse({ data: FROM_OFFER, tag: "read-1" }),
      "GET /products": () =>
        jsonResponse({
          data: [
            {
              id: "p-impl",
              name: "Implementation",
              unit: "day",
              unit_price_minor: 120_000,
              currency: "EUR",
            },
          ],
          next_cursor: null,
          has_more: false,
        }),
      [`PUT ${ROUTE}`]: (body) => {
        sent.push(body);
        return jsonResponse({ data: saved, tag: "saved-1" });
      },
    });
    show();
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["deal.products.edit"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/Saving replaces them/)).toBeTruthy();

    await user.click(
      within(dialog).getByRole("button", { name: "Remove ERP licence" }),
    );
    await user.type(
      within(dialog).getByRole("combobox", {
        name: englishCopy["deal.products.add"],
      }),
      "Impl",
    );
    await user.click(
      await within(dialog).findByRole("option", { name: /Implementation/ }),
    );
    await user.type(
      within(dialog).getByRole("textbox", {
        name: "Amount for Implementation",
      }),
      "5000",
    );
    await user.click(
      within(dialog).getByRole("button", {
        name: englishCopy["deal.products.save"],
      }),
    );

    await waitFor(() =>
      expect(sent).toEqual([
        {
          expected_tag: "read-1",
          products: [{ product_id: "p-impl", amount_minor: 500_000 }],
        },
      ]),
    );
    expect(await screen.findByText("Set by hand")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("refuses a save from a stale read, then shows the saved set and saves from it", async () => {
    const sent: unknown[] = [];
    const theirs: DealProduct[] = [
      { ...FROM_OFFER[0], source: "manual", amount_minor: 900_000 },
    ];
    let current = { data: FROM_OFFER, tag: "read-1" };
    installFetchStub({
      [`GET ${ROUTE}`]: () => jsonResponse(current),
      [`PUT ${ROUTE}`]: (body) => {
        sent.push(body);
        if (sent.length === 1) {
          current = { data: theirs, tag: "theirs-1" };
          return jsonResponse(
            { status: 409, code: "version_skew", title: "Conflict" },
            409,
          );
        }
        return jsonResponse({ data: theirs, tag: "saved-2" });
      },
    });
    show();
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["deal.products.edit"],
      }),
    );
    const dialog = await screen.findByRole("dialog");
    const save = within(dialog).getByRole("button", {
      name: englishCopy["deal.products.save"],
    });
    await user.click(save);

    expect(
      await within(dialog).findByText(/Someone saved this deal’s products/),
    ).toBeTruthy();
    expect(
      within(dialog).getByRole<HTMLInputElement>("textbox", {
        name: "Amount for ERP licence",
      }).value,
    ).toBe("9000.00");
    await user.click(save);
    await waitFor(() => expect(sent).toHaveLength(2));
    expect(
      sent.map((body) => (body as { expected_tag: string }).expected_tag),
    ).toEqual(["read-1", "theirs-1"]);
  });

  it("refuses the edit on a deal that takes no changes, and points at why", async () => {
    installFetchStub({
      [`GET ${ROUTE}`]: () => jsonResponse({ data: FROM_OFFER, tag: "read-1" }),
    });
    show("deal-refused");
    const edit = await screen.findByRole("button", {
      name: englishCopy["deal.products.edit"],
    });
    expect(edit.getAttribute("aria-describedby")).toContain("deal-refused");
    expect(edit.getAttribute("aria-disabled")).toBe("true");
    await userEvent.setup().click(edit);
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
