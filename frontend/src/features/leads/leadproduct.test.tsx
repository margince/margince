/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { LeadScreen } from "./leads";
import {
  editSection,
  jsonResponse,
  lead,
  render,
  stubFetch,
} from "./leads.testkit";

// The product a lead is interested in. Product reports count the lead under
// it, so a writer names, changes or clears it from the details' About Edit.

beforeEach(() => {
  globalThis.localStorage.setItem("margince.workspaceSlug", "acme");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.localStorage.clear();
  window.location.hash = "";
});

const PRODUCTS = [
  { id: "p-suite", name: "Suite" },
  { id: "p-onboarding", name: "Onboarding" },
];

function serve(served: Record<string, unknown>) {
  const patches: Record<string, unknown>[] = [];
  stubFetch(async (url, method, request) => {
    const path = new URL(url).pathname;
    const product = PRODUCTS.find((row) =>
      path.endsWith(`/products/${row.id}`),
    );
    if (product) {
      return jsonResponse(product);
    }
    if (path.endsWith("/products")) {
      return jsonResponse({
        data: PRODUCTS,
        page: { next_cursor: null, has_more: false },
      });
    }
    if (method === "PATCH") {
      const body: Record<string, unknown> = JSON.parse(await request.text());
      patches.push(body);
      return jsonResponse({ ...served, ...body, version: 2 });
    }
    return jsonResponse(served);
  });
  return patches;
}

describe("a lead's product", () => {
  it("names the product the lead asks about", async () => {
    serve({ ...lead, product_id: "p-suite" });
    render(<LeadScreen id="l-1" />);
    expect(await screen.findByText("Suite")).toBeTruthy();
  });

  it("changes the product to one picked from the catalog", async () => {
    const patches = serve({ ...lead, product_id: "p-suite" });
    render(<LeadScreen id="l-1" />);
    const user = userEvent.setup();
    const about = await editSection(user, "About");
    await user.click(
      within(about).getByRole("button", { name: "Change Product" }),
    );
    const dialog = within(
      await screen.findByRole("dialog", {
        name: englishCopy["lead.product.change"],
      }),
    );
    expect(screen.queryByRole("dialog", { name: "About" })).toBeNull();
    await user.type(dialog.getByRole("combobox"), "Onb");
    await user.click(await dialog.findByRole("option", { name: "Onboarding" }));
    await waitFor(() =>
      expect(patches).toEqual([{ product_id: "p-onboarding" }]),
    );
  });

  it("clears the product", async () => {
    const patches = serve({ ...lead, product_id: "p-suite" });
    render(<LeadScreen id="l-1" />);
    const user = userEvent.setup();
    const about = await editSection(user, "About");
    await user.click(
      within(about).getByRole("button", { name: "Change Product" }),
    );
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["lead.product.clear"],
      }),
    );
    await waitFor(() => expect(patches).toEqual([{ product_id: null }]));
    await waitFor(() =>
      expect(
        screen.queryByRole("dialog", {
          name: englishCopy["lead.product.change"],
        }),
      ).toBeNull(),
    );
  });
});
