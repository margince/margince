/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { type Locale, LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { ProductsAdmin } from "./products";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}
function render(ui: ReactNode, locale: Locale = "en") {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}
const product = {
  id: "p-1",
  name: "Consulting Day",
  sku: "CONS-DAY",
  unit: "day",
  unit_price_minor: 150000,
  currency: "EUR",
  default_tax_rate: 19,
  active: true,
  source: "manual",
  captured_by: "human:u1",
  version: 1,
  created_at: "2026-06-01T08:00:00Z",
  updated_at: "2026-06-01T08:00:00Z",
};

// One grant at a time: create, update and delete govern three different
// controls, and a fixture holding all of them cannot tell a correct binding
// from a transposed one.
const PRODUCT_MANAGER: GrantSpec = {
  product: ["read", "create", "update", "delete"],
};
const PRODUCT_READER: GrantSpec = { product: ["read"] };

// The list read, the /me snapshot the affordance gates ask, and (when a test
// supplies one) whatever the create POST should answer.
function productsStub({
  allow,
  seat = "full",
  onPost,
  onPatch,
  rows = [product],
}: {
  allow: GrantSpec;
  seat?: "full" | "read";
  onPost?: (body: unknown) => Response;
  onPatch?: (body: unknown) => Response;
  rows?: readonly object[];
}) {
  return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input instanceof Request ? input.url : input);
    const method =
      (input instanceof Request ? input.method : init?.method) ?? "GET";
    if (url.endsWith("/v1/me")) {
      return jsonResponse(meFixture({ allow, seat }));
    }
    if (method === "POST" && onPost) {
      const sent = input instanceof Request ? await input.text() : init?.body;
      return onPost(typeof sent === "string" ? JSON.parse(sent) : null);
    }
    if (method === "PATCH" && onPatch) {
      const sent = input instanceof Request ? await input.text() : init?.body;
      return onPatch(typeof sent === "string" ? JSON.parse(sent) : null);
    }
    return jsonResponse({
      data: rows,
      page: { next_cursor: null, has_more: false },
    });
  });
}

function rowMenu() {
  return screen.queryByRole("button", { name: "Actions for Consulting Day" });
}
async function openRowMenu() {
  await userEvent.click(
    await screen.findByRole("button", { name: "Actions for Consulting Day" }),
  );
}

type User = ReturnType<typeof userEvent.setup>;

// The labels a form's select offers, read by opening it and closing it again.
async function offered(user: User, field: string) {
  await user.click(await screen.findByRole("combobox", { name: field }));
  const labels = within(screen.getByRole("listbox"))
    .getAllByRole("option")
    .map((option) => option.textContent);
  await user.keyboard("{Escape}");
  return labels;
}

async function pick(user: User, field: string, choice: string) {
  await pickOption(
    user,
    await screen.findByRole("combobox", { name: field }),
    choice,
  );
}

function periodSelect() {
  return screen.queryByRole("combobox", {
    name: englishCopy["product.billingInterval"],
  });
}

async function fillRequired(user: User) {
  await user.type(
    await screen.findByRole("textbox", { name: /Name/ }),
    "Consulting Day",
  );
  await user.type(screen.getByRole("textbox", { name: /Unit price/ }), "1500");
}

// Records each create body and answers with the product it would make.
function capture(posted: unknown[]) {
  return (body: unknown) => {
    posted.push(body);
    return jsonResponse(product, 201);
  };
}

function newButton() {
  return screen.queryByRole("button", { name: "New product" });
}
function editButton() {
  return screen.queryByRole("button", { name: englishCopy["product.edit"] });
}
function archiveButton() {
  return screen.queryByRole("button", { name: englishCopy["product.archive"] });
}
function postureLine() {
  return screen.queryByText(englishCopy["product.readOnly"]);
}

describe("ProductsAdmin", () => {
  it("renders products with money formatted from minor units", async () => {
    vi.stubGlobal("fetch", productsStub({ allow: PRODUCT_MANAGER }));
    render(<ProductsAdmin />);
    expect(await screen.findByText("Consulting Day")).toBeTruthy();
    expect(screen.getByText("CONS-DAY")).toBeTruthy();
    // 150000 minor EUR -> "€1,500.00" (en locale)
    expect(screen.getByText(/1,500\.00/)).toBeTruthy();
  });

  it("draws a short list with its verb in the head and no dials or count", async () => {
    vi.stubGlobal("fetch", productsStub({ allow: PRODUCT_MANAGER }));
    render(<ProductsAdmin />);
    expect(await screen.findByText("Consulting Day")).toBeTruthy();
    expect(newButton()).toBeTruthy();
    expect(screen.queryByRole("searchbox")).toBeNull();
    expect(screen.queryByText(/1 to 1 of 1 products/)).toBeNull();
    // Every product is active and live, so a Status column would be blanks.
    expect(screen.queryByRole("columnheader", { name: /Status/ })).toBeNull();
  });

  it("keeps the Status column while the list is ordered by it", async () => {
    globalThis.history.replaceState(
      null,
      "",
      "#/settings?products.sort=active",
    );
    vi.stubGlobal("fetch", productsStub({ allow: PRODUCT_MANAGER }));
    render(<ProductsAdmin />);
    expect(await screen.findByText("Consulting Day")).toBeTruthy();
    expect(screen.getByRole("columnheader", { name: /Status/ })).toBeTruthy();
  });

  it("says an empty catalogue in one line, with no table", async () => {
    vi.stubGlobal("fetch", productsStub({ allow: PRODUCT_MANAGER, rows: [] }));
    render(<ProductsAdmin />);
    expect(await screen.findByText("No products yet.")).toBeTruthy();
    expect(screen.queryByRole("columnheader")).toBeNull();
    expect(newButton()).toBeTruthy();
  });

  it("puts a 409 SKU duplicate on the SKU field, in the form's words", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      productsStub({
        allow: PRODUCT_MANAGER,
        onPost: () =>
          jsonResponse(
            {
              title: "conflict",
              detail: "sku already in use by a live product: conflict",
              code: "conflict",
            },
            409,
          ),
      }),
    );
    render(<ProductsAdmin />);
    await user.click(await screen.findByTestId("new-record"));
    await fillRequired(user);
    const sku = screen.getByRole("textbox", { name: "SKU" });
    await user.type(sku, "CONS-DAY");
    await user.click(screen.getByText("Create"));
    expect(
      await screen.findByText(englishCopy["product.skuTaken"]),
    ).toBeTruthy();
    expect(sku.getAttribute("aria-invalid")).toBe("true");
    expect(screen.queryByText(/sku already in use/)).toBeNull();
  });

  it("refuses a negative unit price on its field before sending", async () => {
    const user = userEvent.setup();
    const posted: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      productsStub({ allow: PRODUCT_MANAGER, onPost: capture(posted) }),
    );
    render(<ProductsAdmin />);
    await user.click(await screen.findByTestId("new-record"));
    await user.type(
      await screen.findByRole("textbox", { name: /Name/ }),
      "Widget",
    );
    const price = screen.getByRole("textbox", { name: /Unit price/ });
    await user.type(price, "-5");
    expect(
      await screen.findByText("Unit price must be at least €0.00."),
    ).toBeTruthy();
    expect(price.getAttribute("aria-invalid")).toBe("true");
    await user.keyboard("{Enter}");
    expect(posted).toEqual([]);
  });

  it.each([
    ["de", "Einzelpreis", /^Einzelpreis muss mindestens 0,00\s€ sein\.$/],
    ["vi", "Đơn giá", /^Đơn giá phải từ 0,00\s€ trở lên\.$/],
  ] as const)(
    "states the price's lower bound as money (%s)",
    async (locale, label, sentence) => {
      const user = userEvent.setup();
      vi.stubGlobal("fetch", productsStub({ allow: PRODUCT_MANAGER }));
      render(<ProductsAdmin />, locale);
      await user.click(await screen.findByTestId("new-record"));
      await user.type(
        await screen.findByRole("textbox", { name: new RegExp(`^${label}`) }),
        "-5",
      );
      expect(await screen.findByText(sentence)).toBeTruthy();
    },
  );

  it("states the server's price limit in the currency the form was sent in", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      productsStub({
        allow: PRODUCT_MANAGER,
        onPost: () =>
          jsonResponse(
            {
              code: "validation_error",
              detail: "`unit_price_minor` refused",
              details: {
                errors: [
                  {
                    field: "unit_price_minor",
                    code: "out_of_range",
                    message: "`unit_price_minor` refused",
                    params: { max: "100000" },
                  },
                ],
              },
            },
            422,
          ),
      }),
    );
    render(<ProductsAdmin />);
    await user.click(await screen.findByTestId("new-record"));
    await fillRequired(user);
    await pick(user, "Currency", "USD");
    await user.click(screen.getByText("Create"));

    const price = screen.getByRole("textbox", { name: /Unit price/ });
    expect((await screen.findByText(/must be at most/)).textContent).toBe(
      "Unit price must be at most US$1,000.00.",
    );
    expect(price.getAttribute("aria-invalid")).toBe("true");
  });

  it("refuses a negative default tax rate in percent", async () => {
    const user = userEvent.setup();
    vi.stubGlobal("fetch", productsStub({ allow: PRODUCT_MANAGER }));
    render(<ProductsAdmin />);
    await user.click(await screen.findByTestId("new-record"));
    await user.type(
      await screen.findByRole("textbox", { name: /Default tax rate/ }),
      "-19",
    );
    expect(
      await screen.findByText(
        /^Default tax rate %? ?must be at least 0\s?%\.$/,
      ),
    ).toBeTruthy();
  });

  // Converted, a price finer than its currency is NaN, which the request would
  // send as a null price.
  it("refuses a price finer than its currency before it creates", async () => {
    const posted = vi.fn(() => jsonResponse({}, 201));
    vi.stubGlobal(
      "fetch",
      productsStub({ allow: PRODUCT_MANAGER, onPost: posted }),
    );
    render(<ProductsAdmin />);
    await userEvent.click(await screen.findByTestId("new-record"));
    await userEvent.type(
      await screen.findByRole("textbox", { name: /Name/ }),
      "Consulting Day",
    );
    await userEvent.type(
      screen.getByRole("textbox", { name: /Unit price/ }),
      "15.999",
    );
    expect(
      await screen.findByText("This amount has more decimals than EUR allows."),
    ).toBeTruthy();
    await userEvent.click(screen.getByText("Create"));
    expect(posted).not.toHaveBeenCalled();
  });

  it("gives a read-only seat the rows, the posture line and no write affordance", async () => {
    vi.stubGlobal("fetch", productsStub({ allow: PRODUCT_READER }));
    render(<ProductsAdmin />);
    // The list itself is never withheld — every seat reads it.
    expect(await screen.findByText("Consulting Day")).toBeTruthy();
    expect(postureLine()).toBeTruthy();
    expect(newButton()).toBeNull();
    expect(rowMenu()).toBeNull();
    // With both row verbs withheld the column goes too, rather than standing
    // there headed and empty.
    expect(screen.queryByRole("columnheader", { name: "Actions" })).toBeNull();
  });

  it("offers New on product:create alone", async () => {
    vi.stubGlobal("fetch", productsStub({ allow: { product: ["create"] } }));
    render(<ProductsAdmin />);
    expect(
      await screen.findByRole("button", { name: "New product" }),
    ).toBeTruthy();
    expect(await screen.findByText("Consulting Day")).toBeTruthy();
    expect(rowMenu()).toBeNull();
    expect(postureLine()).toBeNull();
  });

  it("offers Edit on product:update alone", async () => {
    vi.stubGlobal("fetch", productsStub({ allow: { product: ["update"] } }));
    render(<ProductsAdmin />);
    await openRowMenu();
    expect(
      await screen.findByRole("button", { name: englishCopy["product.edit"] }),
    ).toBeTruthy();
    expect(screen.getByRole("columnheader", { name: "Actions" })).toBeTruthy();
    expect(newButton()?.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText(englishCopy["record.actionRefused"])).toBeTruthy();
    expect(archiveButton()).toBeNull();
    expect(postureLine()).toBeNull();
  });

  it("offers Archive on product:delete alone", async () => {
    vi.stubGlobal("fetch", productsStub({ allow: { product: ["delete"] } }));
    render(<ProductsAdmin />);
    await openRowMenu();
    expect(
      await screen.findByRole("button", {
        name: englishCopy["product.archive"],
      }),
    ).toBeTruthy();
    expect(newButton()?.getAttribute("aria-disabled")).toBe("true");
    expect(editButton()).toBeNull();
    expect(postureLine()).toBeNull();
  });

  it("withholds every affordance from a read seat holding all three grants", async () => {
    // The seat ceiling is clamped on the HTTP method before RBAC is consulted,
    // so the grants alone do not make a control honourable.
    vi.stubGlobal(
      "fetch",
      productsStub({ allow: PRODUCT_MANAGER, seat: "read" }),
    );
    render(<ProductsAdmin />);
    expect(await screen.findByText("Consulting Day")).toBeTruthy();
    expect(postureLine()).toBeTruthy();
    expect(newButton()).toBeNull();
    expect(rowMenu()).toBeNull();
  });

  it("prices a recurring product per period and badges only a status that is not active", async () => {
    vi.stubGlobal(
      "fetch",
      productsStub({
        allow: PRODUCT_MANAGER,
        rows: [
          { ...product, billing_model: "one_time" },
          {
            ...product,
            id: "p-2",
            name: "Support Plan",
            sku: null,
            unit_price_minor: 9900,
            billing_model: "recurring",
            billing_interval_months: 1,
            active: false,
          },
          {
            ...product,
            id: "p-3",
            name: "Old Workshop",
            archived_at: "2026-06-02T08:00:00Z",
          },
        ],
      }),
    );
    render(<ProductsAdmin />);
    const row = async (name: string) =>
      within(await screen.findByRole("row", { name: new RegExp(name) }));
    const oneOff = await row("Consulting Day");
    expect(oneOff.getByText("One-time")).toBeTruthy();
    // Active is said in quiet words, never as a badge or the empty dash.
    const active = oneOff.getByText(englishCopy["product.active"]);
    expect(active.closest(".badge")).toBeNull();
    expect(oneOff.queryByText(englishCopy["field.unset"])).toBeNull();
    const plan = await row("Support Plan");
    expect(plan.getByText("€99.00")).toBeTruthy();
    expect(plan.getByText("per month")).toBeTruthy();
    expect(plan.getByText("Monthly")).toBeTruthy();
    expect(plan.getByText("Inactive")).toBeTruthy();
    const old = await row("Old Workshop");
    expect(
      old.getByText(englishCopy["product.billingUnclassified"]),
    ).toBeTruthy();
    expect(old.getByText("Archived")).toBeTruthy();
  });

  it("offers every billing choice in words, and a period only for a recurring price", async () => {
    vi.stubGlobal("fetch", productsStub({ allow: PRODUCT_MANAGER }));
    const user = userEvent.setup();
    render(<ProductsAdmin />);
    await user.click(await screen.findByTestId("new-record"));
    expect(await offered(user, "Billing")).toEqual([
      englishCopy["product.billingUnclassified"],
      "One-time",
      "Recurring",
    ]);
    // Nobody has said the price repeats, so there is no period to choose.
    expect(periodSelect()).toBeNull();
    await pick(user, "Billing", "One-time");
    expect(periodSelect()).toBeNull();
    await pick(user, "Billing", "Recurring");
    expect(await offered(user, englishCopy["product.billingInterval"])).toEqual(
      [
        "Monthly",
        "Quarterly",
        englishCopy["product.billingHalfYearly"],
        "Yearly",
      ],
    );
    await pick(user, "Billing", "One-time");
    expect(periodSelect()).toBeNull();
  });

  it("sends a one-time product with no period, whatever was picked before", async () => {
    const posted: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      productsStub({ allow: PRODUCT_MANAGER, onPost: capture(posted) }),
    );
    const user = userEvent.setup();
    render(<ProductsAdmin />);
    await user.click(await screen.findByTestId("new-record"));
    await fillRequired(user);
    await pick(user, "Billing", "Recurring");
    await pick(user, "Billing period", "Quarterly");
    await pick(user, "Billing", "One-time");
    await user.click(screen.getByText("Create"));
    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({
      billing_model: "one_time",
      billing_interval_months: null,
    });
  });

  it("offers the units in words and sends the key of the one picked", async () => {
    const posted: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      productsStub({ allow: PRODUCT_MANAGER, onPost: capture(posted) }),
    );
    const user = userEvent.setup();
    render(<ProductsAdmin />);
    await user.click(await screen.findByTestId("new-record"));
    expect(await offered(user, "Unit")).toEqual([
      "Piece",
      "Hour",
      "Day",
      "Month",
      "Flat fee",
      "Other",
    ]);
    await fillRequired(user);
    await pick(user, "Unit", "Flat fee");
    await user.click(screen.getByText("Create"));
    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({ unit: "flat_fee" });
  });

  it("sends a unit the list lacks as the words typed for it", async () => {
    const posted: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      productsStub({ allow: PRODUCT_MANAGER, onPost: capture(posted) }),
    );
    const user = userEvent.setup();
    render(<ProductsAdmin />);
    await user.click(await screen.findByTestId("new-record"));
    await fillRequired(user);
    expect(screen.queryByRole("textbox", { name: /Other unit/ })).toBeNull();
    await pick(user, "Unit", "Other");
    await user.type(
      await screen.findByRole("textbox", { name: /Other unit/ }),
      " Seat ",
    );
    await user.click(screen.getByText("Create"));
    await waitFor(() => expect(posted).toHaveLength(1));
    expect(posted[0]).toMatchObject({ unit: "Seat" });
  });

  it("shows a stored key in the reader's language and typed text as typed", async () => {
    vi.stubGlobal(
      "fetch",
      productsStub({
        allow: PRODUCT_MANAGER,
        rows: [
          product,
          { ...product, id: "p-2", name: "Seat", sku: null, unit: "Lizenz" },
        ],
      }),
    );
    render(<ProductsAdmin />);
    const keyed = within(
      await screen.findByRole("row", { name: /Consulting Day/ }),
    );
    expect(keyed.getByText("Day")).toBeTruthy();
    const typed = within(await screen.findByRole("row", { name: /Seat/ }));
    expect(typed.getByText("Lizenz")).toBeTruthy();
  });

  it("opens a typed unit for editing as Other with its text", async () => {
    vi.stubGlobal(
      "fetch",
      productsStub({
        allow: PRODUCT_MANAGER,
        rows: [{ ...product, unit: "Lizenz" }],
      }),
    );
    const user = userEvent.setup();
    render(<ProductsAdmin />);
    await user.click(
      await screen.findByRole("button", { name: "Actions for Consulting Day" }),
    );
    await user.click(
      await screen.findByRole("button", { name: englishCopy["product.edit"] }),
    );
    expect(
      (await screen.findByRole("combobox", { name: "Unit" })).textContent,
    ).toContain("Other");
    expect(screen.getByRole("textbox", { name: /Other unit/ })).toHaveProperty(
      "value",
      "Lizenz",
    );
  });

  it("opens Edit and Archive from the row's menu", async () => {
    vi.stubGlobal("fetch", productsStub({ allow: PRODUCT_MANAGER }));
    render(<ProductsAdmin />);
    await openRowMenu();
    await userEvent.click(
      await screen.findByRole("button", { name: englishCopy["product.edit"] }),
    );
    expect(
      await screen.findByRole("dialog", { name: englishCopy["product.edit"] }),
    ).toBeTruthy();
    expect(screen.getByRole("textbox", { name: /Name/ })).toHaveProperty(
      "value",
      "Consulting Day",
    );
    // Closing the dialog hands focus back to the row's menu, which opens again.
    await userEvent.keyboard("{Escape}");
    await userEvent.keyboard("{Enter}");
    await userEvent.click(
      await screen.findByRole("button", {
        name: englishCopy["product.archive"],
      }),
    );
    expect(
      await screen.findByText(englishCopy["product.archiveConfirm"]),
    ).toBeTruthy();
  });

  it("saves an emptied default tax rate as 0%, as a new product's empty field is", async () => {
    const patched: unknown[] = [];
    vi.stubGlobal(
      "fetch",
      productsStub({
        allow: PRODUCT_MANAGER,
        onPatch: (body) => {
          patched.push(body);
          return jsonResponse({ ...product, default_tax_rate: 0 });
        },
      }),
    );
    const user = userEvent.setup();
    render(<ProductsAdmin />);
    await openRowMenu();
    await user.click(
      await screen.findByRole("button", { name: englishCopy["product.edit"] }),
    );
    const rate = await screen.findByRole("textbox", {
      name: /Default tax rate/,
    });
    expect(rate).toHaveProperty("value", "19");
    await user.clear(rate);
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(patched).toHaveLength(1));
    expect(patched[0]).toMatchObject({ default_tax_rate: 0 });
  });

  it("offers no write on an archived product, which every write would refuse", async () => {
    vi.stubGlobal(
      "fetch",
      productsStub({
        allow: PRODUCT_MANAGER,
        rows: [
          { ...product, archived_at: "2026-06-02T08:00:00Z" },
          { ...product, id: "p-2", name: "Support Plan" },
        ],
      }),
    );
    render(<ProductsAdmin />);
    const archived = within(
      await screen.findByRole("row", { name: /Consulting Day/ }),
    );
    expect(archived.getByText("Archived")).toBeTruthy();
    expect(rowMenu()).toBeNull();
    await userEvent.click(
      await screen.findByRole("button", { name: "Actions for Support Plan" }),
    );
    expect(
      await screen.findByRole("button", {
        name: englishCopy["product.archive"],
      }),
    ).toBeTruthy();
  });
});
