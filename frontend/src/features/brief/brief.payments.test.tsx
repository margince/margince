/** @vitest-environment happy-dom */
import { focusManager } from "@tanstack/react-query";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import {
  customerPayments,
  noCustomerPayments,
} from "../../testing/customerpayments.fixtures";
import { meFixture } from "../../testing/mefixture";
import { CustomerPaymentsCard } from "./brief.payments";
import { PAYMENTS_AWAY_MS } from "./brief.payments.queries";

const allowed = meFixture({ allow: { company: ["read"], finance: ["read"] } });

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function servePayments(answer = customerPayments(), me = allowed) {
  return stubApi({
    "GET /me": () => jsonResponse(me),
    "GET /finance/customer-payments": () => jsonResponse(answer),
  });
}

const overdueIn = (currency: string) =>
  en["payments.overdueIn"].replace("{currency}", currency);

// The labelled currency row, label and amount together.
async function findOverdueRow(currency: string): Promise<string> {
  const term = await screen.findByText(overdueIn(currency));
  return term.closest(".factlist-row")?.textContent ?? "";
}

function warningCard(container: HTMLElement): Element | null {
  return container.querySelector(".brief-payments-warning");
}

const nothingOverdue = {
  invoice_count: 0,
  company_count: 0,
  totals: [],
  customers: [],
  data: [],
};

it("hides disconnected accounting from a reader who may not connect one", async () => {
  servePayments(noCustomerPayments);
  const { container, client } = render(<CustomerPaymentsCard />);
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(container.textContent).toBe("");
});

it("keeps accounting setup in Settings even when the reader can connect a source", async () => {
  servePayments(
    noCustomerPayments,
    meFixture({
      allow: {
        company: ["read"],
        finance: ["read"],
        integrations: ["create"],
      },
    }),
  );
  const { container, client } = render(<CustomerPaymentsCard />);
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(container.textContent).toBe("");
});

it("withholds the figures while the reader's grants cannot be confirmed", async () => {
  let me = () => jsonResponse(allowed);
  stubApi({
    "GET /me": () => me(),
    "GET /finance/customer-payments": () => jsonResponse(customerPayments()),
  });
  const { container, client } = render(<CustomerPaymentsCard />);
  await findOverdueRow("EUR");
  me = () => jsonResponse({ code: "service_unavailable" }, 503);
  await client.refetchQueries({ queryKey: ["me"], exact: true });
  await waitFor(() => expect(container.textContent).toBe(""));
});

it("does not request financial figures without both read grants", async () => {
  const calls = stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { company: ["read"] } })),
  });
  const { container, client } = render(<CustomerPaymentsCard />);
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(container.textContent).toBe("");
  expect(calls.some((call) => call.path.includes("customer-payments"))).toBe(
    false,
  );
});

it("shows payment totals and opens the invoice list with a route to company finance", async () => {
  servePayments();
  const user = userEvent.setup();
  const { container } = render(<CustomerPaymentsCard />);
  expect(await findOverdueRow("EUR")).toMatch(/18,400\.00/);
  expect(warningCard(container)).not.toBeNull();
  expect(screen.getByText("1 invoice · 1 customer")).toBeTruthy();
  expect(screen.getByText("Oldest invoice 24 days overdue")).toBeTruthy();
  expect(
    screen.getByRole("link", { name: "Acme" }).getAttribute("href"),
  ).toContain("/finance");
  await user.click(
    screen.getByRole("button", { name: en["payments.viewInvoices"] }),
  );
  const drawer = await screen.findByRole("dialog", {
    name: en["payments.viewInvoices"],
  });
  expect(within(drawer).getByText("INV-001")).toBeTruthy();
  expect(within(drawer).getByRole("link", { name: "Acme" })).toBeTruthy();
});

it("reads the figures again on a press while the sync is healthy", async () => {
  const calls = servePayments();
  render(<CustomerPaymentsCard />);
  await findOverdueRow("EUR");
  const reads = () =>
    calls.filter((call) => call.path.includes("customer-payments")).length;
  const before = reads();
  await userEvent.click(
    screen.getByRole("button", { name: en["payments.refresh"] }),
  );
  await waitFor(() => expect(reads()).toBe(before + 1));
});

it("gives each currency its own labelled row and never sums across them", async () => {
  servePayments(
    customerPayments({
      invoice_count: 3,
      company_count: 2,
      totals: [
        { currency: "EUR", amount_minor: 50000 },
        { currency: "USD", amount_minor: 90000 },
      ],
    }),
  );
  const { container } = render(<CustomerPaymentsCard />);
  expect(await findOverdueRow("EUR")).toMatch(/500\.00/);
  expect(await findOverdueRow("USD")).toMatch(/900\.00/);
  expect(container.querySelectorAll(".factlist-row")).toHaveLength(2);
  expect(screen.getByText("3 invoices · 2 customers")).toBeTruthy();
  expect(screen.queryByText(/1,400/)).toBeNull();
});

it("draws nothing for a zero a current sync confirms", async () => {
  servePayments(customerPayments(nothingOverdue));
  const { container, client } = render(<CustomerPaymentsCard />);
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(container.textContent).toBe("");
});

it("keeps the card when only the long overdue counter is above zero", async () => {
  servePayments(
    customerPayments({
      ...nothingOverdue,
      long_overdue_days: 365,
      long_overdue: {
        invoice_count: 1,
        totals: [{ currency: "EUR", amount_minor: 3800000 }],
        customers: [],
      },
    }),
  );
  render(<CustomerPaymentsCard />);
  expect(
    await screen.findByText(
      en["payments.longOverdueOfThese_one"].replace("{count}", "1"),
    ),
  ).toBeTruthy();
  expect(screen.queryByText(en["payments.none"])).toBeNull();
});

it("states an only long overdue ledger once, as part of its totals", async () => {
  const recent = customerPayments().data[0];
  if (!recent) throw new Error("the payment fixture needs one invoice");
  servePayments(
    customerPayments({
      invoice_count: 1,
      company_count: 1,
      totals: [{ currency: "EUR", amount_minor: 3800000 }],
      customers: [],
      long_overdue_days: 365,
      long_overdue: {
        invoice_count: 1,
        totals: [{ currency: "EUR", amount_minor: 3800000 }],
        customers: [],
      },
      data: [{ ...recent, number: "OLD-001", long_overdue: true }],
    }),
  );
  const user = userEvent.setup();
  const { container } = render(<CustomerPaymentsCard />);
  expect(await findOverdueRow("EUR")).toMatch(/38,000\.00/);
  expect(warningCard(container)).not.toBeNull();
  const part = screen.getByText(
    en["payments.longOverdueOfThese_one"].replace("{count}", "1"),
  );
  expect(part.closest("details")?.open).toBe(false);
  // The group's total stands once, in its summary, and not again in its body.
  expect(container.textContent?.match(/38,000\.00/g)).toHaveLength(2);
  expect(screen.queryByRole("link", { name: "Acme" })).toBeNull();
  await user.click(
    screen.getByRole("button", { name: en["payments.viewInvoices"] }),
  );
  const drawer = await screen.findByRole("dialog", {
    name: en["payments.viewInvoices"],
  });
  const old = within(drawer).getByText("OLD-001");
  expect(old.closest("details")).not.toBeNull();
});

it("keeps the card while a stale ledger's zero is not yet true", async () => {
  servePayments(customerPayments({ ...nothingOverdue, state: "stale" }));
  const { container } = render(<CustomerPaymentsCard />);
  expect(await screen.findByText(en["payments.stale"])).toBeTruthy();
  expect(screen.getByText(en["payments.none"])).toBeTruthy();
  expect(warningCard(container)).toBeNull();
  expect(
    screen.queryByRole("button", { name: en["payments.viewInvoices"] }),
  ).toBeNull();
});

it("shows a failed sync's last good figures under its notice, without the warning ground", async () => {
  servePayments(customerPayments({ state: "error" }));
  const { container } = render(<CustomerPaymentsCard />);
  await screen.findByText(en["payments.syncFailed"]);
  expect(await findOverdueRow("EUR")).toMatch(/18,400\.00/);
  expect(warningCard(container)).toBeNull();
  expect(
    screen.getByRole("button", { name: en["payments.viewInvoices"] }),
  ).toBeTruthy();
});

it("states no figure and no zero when a sync never succeeded", async () => {
  servePayments(
    customerPayments({
      ...nothingOverdue,
      state: "error",
      last_synced_at: undefined,
    }),
  );
  const { container } = render(<CustomerPaymentsCard />);
  await screen.findByText(en["payments.syncUnavailable"]);
  expect(screen.queryByText(en["payments.none"])).toBeNull();
  expect(screen.queryByText(overdueIn("EUR"))).toBeNull();
  expect(warningCard(container)).toBeNull();
});

it("labels first sync and failed sync without inventing a zero", async () => {
  servePayments(
    customerPayments({
      state: "syncing",
      last_synced_at: undefined,
      invoice_count: 0,
      company_count: 0,
      totals: [],
      customers: [],
      data: [],
    }),
  );
  const { unmount } = render(<CustomerPaymentsCard />);
  await screen.findByText(en["finance.syncing"]);
  expect(screen.queryByText(en["payments.none"])).toBeNull();
  unmount();
  servePayments(customerPayments({ state: "error" }));
  render(<CustomerPaymentsCard />);
  await screen.findByText(en["payments.syncFailed"]);
  expect(await findOverdueRow("EUR")).toMatch(/18,400\.00/);
  expect(screen.getByText(/synced/)).toBeTruthy();
});

it("paginates invoices and replaces the whole read after an access refusal", async () => {
  let fail = false;
  stubApi({
    "GET /me": () => jsonResponse(allowed),
    "GET /finance/customer-payments": (_body, query) => {
      if (fail)
        return jsonResponse(
          { code: "permission_denied", title: "Forbidden", status: 403 },
          403,
        );
      return jsonResponse(
        query.has("cursor")
          ? customerPayments({
              data: customerPayments().data.map((invoice) => ({
                ...invoice,
                invoice_id: "00000000-0000-4000-8000-000000000022",
                number: "INV-002",
              })),
            })
          : customerPayments({ page: { has_more: true, next_cursor: "next" } }),
      );
    },
  });
  const user = userEvent.setup();
  const { container, client } = render(<CustomerPaymentsCard />);
  await user.click(
    await screen.findByRole("button", { name: en["payments.viewInvoices"] }),
  );
  await user.click(screen.getByRole("button", { name: en["list.loadMore"] }));
  await screen.findByText("INV-002");
  expect(screen.getByText("INV-001")).toBeTruthy();
  fail = true;
  await client.invalidateQueries({ queryKey: ["customer-payments"] });
  await waitFor(() => expect(container.textContent).toBe(""));
  expect(screen.queryByText("INV-001")).toBeNull();
});

function serveTwoPages(nextPage: () => Response) {
  stubApi({
    "GET /me": () => jsonResponse(allowed),
    "GET /finance/customer-payments": (_body, query) =>
      query.has("cursor")
        ? nextPage()
        : jsonResponse(
            customerPayments({ page: { has_more: true, next_cursor: "next" } }),
          ),
  });
}

it("keeps the drawer and its rows when Load more fails, and retries that page", async () => {
  let fail = true;
  serveTwoPages(() =>
    fail
      ? jsonResponse(
          { code: "internal", title: "Unavailable", status: 500 },
          500,
        )
      : jsonResponse(
          customerPayments({
            data: customerPayments().data.map((invoice) => ({
              ...invoice,
              invoice_id: "00000000-0000-4000-8000-000000000022",
              number: "INV-002",
            })),
          }),
        ),
  );
  const user = userEvent.setup();
  render(<CustomerPaymentsCard />);
  await user.click(
    await screen.findByRole("button", { name: en["payments.viewInvoices"] }),
  );
  await user.click(screen.getByRole("button", { name: en["list.loadMore"] }));
  const drawer = screen.getByRole("dialog", {
    name: en["payments.viewInvoices"],
  });
  expect(await within(drawer).findByRole("alert")).toBeTruthy();
  expect(within(drawer).getByText(en["payments.moreFailed"])).toBeTruthy();
  expect(within(drawer).getByText("INV-001")).toBeTruthy();
  expect(screen.queryByText(en["common.error"])).toBeNull();
  fail = false;
  await user.click(
    within(drawer).getByRole("button", { name: en["list.loadMore"] }),
  );
  expect(await within(drawer).findByText("INV-002")).toBeTruthy();
  expect(within(drawer).queryByRole("alert")).toBeNull();
});

it("starts the invoice list over when the accounting connection was replaced", async () => {
  let firstPages = 0;
  // The fresh first page is held, so the drawer must stay open while it loads.
  let releaseRestart = () => {};
  const restart = new Promise<void>((release) => {
    releaseRestart = release;
  });
  stubApi({
    "GET /me": () => jsonResponse(allowed),
    "GET /finance/customer-payments": (_body, query) => {
      if (query.has("cursor"))
        return jsonResponse(
          {
            code: "validation_error",
            title: "Unprocessable",
            status: 422,
            details: {
              errors: [
                {
                  field: "cursor",
                  code: "cursor_param_mismatch",
                  message: "the accounting source changed; restart the list",
                },
              ],
            },
          },
          422,
        );
      firstPages++;
      const page = jsonResponse(
        customerPayments({
          page: { has_more: firstPages === 1, next_cursor: "next" },
        }),
      );
      return firstPages === 1 ? page : restart.then(() => page);
    },
  });
  const user = userEvent.setup();
  render(<CustomerPaymentsCard />);
  await user.click(
    await screen.findByRole("button", { name: en["payments.viewInvoices"] }),
  );
  await user.click(screen.getByRole("button", { name: en["list.loadMore"] }));
  await waitFor(() => expect(firstPages).toBe(2));
  const drawer = await screen.findByRole("dialog", {
    name: en["payments.viewInvoices"],
  });
  releaseRestart();
  expect(await within(drawer).findByText("INV-001")).toBeTruthy();
  await waitFor(() => expect(within(drawer).queryByRole("alert")).toBeNull());
  expect(
    within(drawer).queryByRole("button", { name: en["list.loadMore"] }),
  ).toBeNull();
});

it("hides every figure when Load more is refused for access", async () => {
  serveTwoPages(() =>
    jsonResponse(
      { code: "permission_denied", title: "Forbidden", status: 403 },
      403,
    ),
  );
  const user = userEvent.setup();
  const { container } = render(<CustomerPaymentsCard />);
  await user.click(
    await screen.findByRole("button", { name: en["payments.viewInvoices"] }),
  );
  await user.click(screen.getByRole("button", { name: en["list.loadMore"] }));
  await waitFor(() => expect(container.textContent).toBe(""));
  expect(screen.queryByText("INV-001")).toBeNull();
});

it("drops cached amounts as soon as the reader's authorization changes", async () => {
  let refuse = false;
  stubApi({
    "GET /me": () => jsonResponse(allowed),
    "GET /finance/customer-payments": () =>
      refuse
        ? new Promise<Response>(() => {})
        : jsonResponse(customerPayments()),
  });
  const { client } = render(<CustomerPaymentsCard />);
  expect(await findOverdueRow("EUR")).toMatch(/18,400\.00/);
  refuse = true;
  client.setQueryData(["me"], meFixture({ allow: { company: ["read"] } }));
  await waitFor(() => expect(screen.queryByText(/18,400\.00/)).toBeNull());
  expect(
    screen.queryByRole("heading", { name: en["payments.title"] }),
  ).toBeNull();
});

it("discards earlier invoice pages when the readable account set changes", async () => {
  let narrowed = false;
  const narrower = customerPayments({
    access_scope: "narrower",
    totals: [{ currency: "EUR", amount_minor: 50000 }],
    customers: customerPayments().customers.map((customer) => ({
      ...customer,
      company_name: "Still visible",
      amount_minor: 50000,
    })),
    data: customerPayments().data.map((invoice) => ({
      ...invoice,
      company_name: "Still visible",
      number: "VISIBLE-002",
      open_minor: 50000,
    })),
  });
  stubApi({
    "GET /me": () => jsonResponse(allowed),
    "GET /finance/customer-payments": (_body, query) => {
      if (query.has("cursor")) narrowed = true;
      return jsonResponse(
        narrowed
          ? narrower
          : customerPayments({ page: { has_more: true, next_cursor: "next" } }),
      );
    },
  });
  const user = userEvent.setup();
  render(<CustomerPaymentsCard />);
  await user.click(
    await screen.findByRole("button", { name: en["payments.viewInvoices"] }),
  );
  expect(screen.getByText("INV-001")).toBeTruthy();
  await user.click(screen.getByRole("button", { name: en["list.loadMore"] }));
  await screen.findByText("VISIBLE-002");
  await waitFor(() => expect(screen.queryByText("INV-001")).toBeNull());
  expect(screen.queryByText(/18,400\.00/)).toBeNull();
  expect(screen.queryByRole("link", { name: "Acme" })).toBeNull();
  expect(await findOverdueRow("EUR")).toMatch(/500\.00/);
});

it("starts with one fresh page after a long absence instead of replaying the whole ledger", async () => {
  let requests = 0;
  stubApi({
    "GET /me": () => jsonResponse(allowed),
    "GET /finance/customer-payments": (_body, query) => {
      requests++;
      return jsonResponse(
        query.has("cursor")
          ? customerPayments({ data: [] })
          : customerPayments({ page: { has_more: true, next_cursor: "next" } }),
      );
    },
  });
  const user = userEvent.setup();
  const { client } = render(<CustomerPaymentsCard />);
  await user.click(
    await screen.findByRole("button", { name: en["payments.viewInvoices"] }),
  );
  await user.click(screen.getByRole("button", { name: en["list.loadMore"] }));
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(requests).toBe(2);
  const now = Date.now();
  const clock = vi.spyOn(Date, "now").mockReturnValue(now);
  focusManager.setFocused(false);
  clock.mockReturnValue(now + 60_000);
  focusManager.setFocused(true);
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(requests).toBe(2);
  focusManager.setFocused(false);
  clock.mockReturnValue(now + 60_000 + PAYMENTS_AWAY_MS + 1);
  focusManager.setFocused(true);
  clock.mockRestore();
  await waitFor(() => expect(requests).toBe(3));
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(requests).toBe(3);
});

it("holds Load more while the list starts over, so no later page lands on the kept one", async () => {
  const cursors: string[] = [];
  let releaseRestart = () => {};
  const restart = new Promise<void>((release) => {
    releaseRestart = release;
  });
  const page = (number: string, next?: string) =>
    jsonResponse(
      customerPayments({
        data: customerPayments().data.map((invoice) => ({
          ...invoice,
          invoice_id: `00000000-0000-4000-8000-00000000${number.slice(-4)}`,
          number,
        })),
        page: { has_more: next !== undefined, next_cursor: next },
      }),
    );
  stubApi({
    "GET /me": () => jsonResponse(allowed),
    "GET /finance/customer-payments": (_body, query) => {
      const cursor = query.get("cursor") ?? "";
      cursors.push(cursor);
      if (cursor === "b") return page("INV-0002", "c");
      if (cursor === "c") return page("INV-0003");
      return cursors.length === 1
        ? page("INV-0001", "b")
        : restart.then(() => page("INV-0001", "b"));
    },
  });
  const user = userEvent.setup();
  const { client } = render(<CustomerPaymentsCard />);
  await user.click(
    await screen.findByRole("button", { name: en["payments.viewInvoices"] }),
  );
  await user.click(screen.getByRole("button", { name: en["list.loadMore"] }));
  const drawer = screen.getByRole("dialog", {
    name: en["payments.viewInvoices"],
  });
  await within(drawer).findByText("INV-0002");
  const now = Date.now();
  const clock = vi.spyOn(Date, "now").mockReturnValue(now);
  focusManager.setFocused(false);
  clock.mockReturnValue(now + PAYMENTS_AWAY_MS + 1);
  focusManager.setFocused(true);
  clock.mockRestore();
  await waitFor(() => expect(cursors).toEqual(["", "b", ""]));
  await user.click(
    within(drawer).getByRole("button", { name: en["list.loadMore"] }),
  );
  releaseRestart();
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(cursors).toEqual(["", "b", ""]);
  expect(within(drawer).getByText("INV-0001")).toBeTruthy();
  expect(within(drawer).queryByText("INV-0002")).toBeNull();
});

it("does not introduce an accounting panel when the first read fails", async () => {
  stubApi({
    "GET /me": () => jsonResponse(allowed),
    "GET /finance/customer-payments": () =>
      jsonResponse(
        { code: "internal", title: "Unavailable", status: 500 },
        500,
      ),
  });
  const { container, client } = render(<CustomerPaymentsCard />);
  await waitFor(() => expect(client.isFetching()).toBe(0));
  expect(container.textContent).toBe("");
});

it("names the accounting source the way a reader knows it, never by its key", async () => {
  servePayments(
    customerPayments({
      provider: "offline_demo",
      provider_name: "Demo accounting",
      last_synced_at: "2026-11-02T09:00:00Z",
    }),
  );
  render(<CustomerPaymentsCard />);
  expect(
    await screen.findByText(/^From Demo accounting · synced/),
  ).toBeTruthy();
  expect(screen.queryByText(/offline_demo/)).toBeNull();
});

it("names no source when the source declares no name", async () => {
  servePayments(
    customerPayments({
      provider: "offline_demo",
      provider_name: undefined,
      last_synced_at: "2026-11-02T09:00:00Z",
    }),
  );
  render(<CustomerPaymentsCard />);
  expect(
    await screen.findByText(/^From your accounting system · synced/),
  ).toBeTruthy();
  expect(screen.queryByText(/offline_demo/)).toBeNull();
});

it("keeps old invoices inside the collapsed group and states its count and currency total", async () => {
  const current = customerPayments();
  const recent = current.data[0];
  if (!recent) throw new Error("the payment fixture needs one invoice");
  servePayments(
    customerPayments({
      invoice_count: 2,
      long_overdue_days: 365,
      long_overdue: {
        invoice_count: 1,
        totals: [{ currency: "EUR", amount_minor: 3800000 }],
        customers: [],
      },
      data: [
        recent,
        {
          ...recent,
          invoice_id: "old-invoice",
          number: "OLD-001",
          days_overdue: 366,
          long_overdue: true,
        },
      ],
    }),
  );
  const user = userEvent.setup();
  const shown = render(<CustomerPaymentsCard />);
  const part = en["payments.longOverdueOfThese_one"].replace("{count}", "1");
  const label = en["payments.longOverdue_one"].replace("{count}", "1");
  const summary = await screen.findByText(part);
  expect(summary.closest("details")?.open).toBe(false);
  expect(summary.closest("summary")?.textContent).toMatch(/38,000/);
  await user.click(
    screen.getByRole("button", { name: en["payments.viewInvoices"] }),
  );
  const drawer = await screen.findByRole("dialog", {
    name: en["payments.viewInvoices"],
  });
  const old = within(drawer).getByText("OLD-001");
  expect(old.closest("details")?.open).toBe(false);
  await user.click(within(drawer).getByText(label));
  await waitFor(() => expect(old.closest("details")?.open).toBe(true));
  shown.unmount();
});
