// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { takesPress } from "../../../design-system/pressable";
import { LocaleProvider } from "../../../i18n";
/** @vitest-environment happy-dom */
import { en as englishCopy } from "../../../i18n/en";
import { deal } from "../deals.testkit";
import { BillingAsk } from "./billingask";
import type { AdvanceInput } from "./confirmadvance";
import { ConfirmAdvanceModal } from "./confirmadvance";

function mount(
  hasLines: boolean,
  total: number | null = 360000,
  phase: "open" | "won" = "won",
  page?: { start: string | null },
) {
  const onConfirm = vi.fn(async (_input: AdvanceInput) => undefined);
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      const url = new URL(request.url);
      if (url.pathname.endsWith("/documents"))
        return Response.json({
          data: [
            {
              attachment: {
                id: "nda",
                entity_type: "deal",
                entity_id: "deal-1",
                filename: "NDA.pdf",
              },
            },
            {
              attachment: {
                id: "doc",
                filename: "Proposal.pdf",
                entity_type: "deal",
                entity_id: "deal-1",
              },
            },
          ],
        });
      if (url.pathname.endsWith("/nda/extraction"))
        return new Response(null, { status: 204 });
      if (url.pathname.endsWith("/extraction"))
        return Response.json({
          question: "deal_facts",
          status: "done",
          fields: page
            ? [
                { field: "work_starts_on", value: "2028-03-01" },
                { field: "billing_months", value: "12" },
                { field: "billing_model", value: "recurring" },
              ]
            : [],
        });
      if (request.method === "PATCH") {
        await onConfirm(await request.json());
        return Response.json({ id: "deal-1" });
      }
      if (url.pathname.endsWith("/win-evidence"))
        return Response.json({ has_signed_contract: true });
      if (url.pathname.endsWith("/win-billing-preview"))
        return Response.json({
          currency: "EUR",
          unit_price_minor: 10000,
          contract_total_minor: 360000,
          difference_minor: 0,
        });
      if (url.pathname.endsWith("/lines"))
        return Response.json({
          lines: hasLines ? [{ id: "existing" }] : [],
          money_withheld: false,
        });
      if (url.pathname.endsWith("/deals/deal-1"))
        return Response.json({
          id: "deal-1",
          name: "Service",
          amount_minor: total,
          currency: "EUR",
          project_id: null,
          work_starts_on: null,
        });
      return Response.json({ data: [], page: { has_more: false } });
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        {page ? (
          <BillingAsk
            reader="seller"
            disabled={false}
            deal={deal({
              id: "deal-1",
              version: 3,
              work_starts_on: page.start,
            })}
            stage={{
              id: "ask",
              pipeline_id: "pipeline",
              name: "Offer",
              semantic: "open",
              asks_for_billing: true,
              position: 2,
              win_probability: 70,
            }}
          />
        ) : (
          <ConfirmAdvanceModal
            pending={{
              dealId: "deal-1",
              version: 3,
              toStage: {
                id: "won",
                pipeline_id: "pipeline",
                name: "Won",
                semantic: phase,
                asks_for_billing: true,
                position: 2,
                win_probability: 100,
              },
            }}
            onClose={() => {}}
            onConfirm={onConfirm}
          />
        )}
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return onConfirm;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

async function enterStart() {
  const input = await screen.findByRole("textbox", {
    name: englishCopy["deals.workStarts"],
  });
  fireEvent.change(input, { target: { value: "2026-03-01" } });
  fireEvent.blur(input);
}

it("asks only for work start when product lines already price the deal", async () => {
  const onConfirm = mount(true);
  await enterStart();
  expect(
    screen.queryByRole("spinbutton", {
      name: englishCopy["deals.winBillingMonths"],
    }),
  ).toBeNull();
  const enabled = await waitFor(() => {
    const current = screen.getByRole("button", { name: "Confirm" });
    expect(takesPress(current)).toBe(true);
    return current;
  });
  await userEvent.setup().click(enabled);
  expect(onConfirm).toHaveBeenCalledWith(
    expect.objectContaining({ workStartsOn: "2026-03-01" }),
  );
  expect(onConfirm.mock.calls[0]?.[0].billingMonths).toBeUndefined();
});

it("asks for duration and billing and sends the server's previewed total", async () => {
  const onConfirm = mount(false);
  await enterStart();
  expect(
    screen.queryByRole("spinbutton", {
      name: englishCopy["deals.winBillingMonths"],
    }),
  ).toBeNull();
  const { pickOption } = await import("../../../design-system/select-testing");
  await pickOption(
    userEvent.setup(),
    screen.getByRole("combobox", { name: "Billing" }),
    "Monthly",
  );
  const months = await screen.findByRole("spinbutton", {
    name: englishCopy["deals.winBillingMonths"],
  });
  fireEvent.change(months, { target: { value: "36" } });

  const enabled = await waitFor(() => {
    const current = screen.getByRole("button", { name: "Confirm" });
    expect(takesPress(current)).toBe(true);
    return current;
  });
  await userEvent.setup().click(enabled);
  expect(onConfirm).toHaveBeenCalledWith(
    expect.objectContaining({
      workStartsOn: "2026-03-01",
      billingMonths: 36,
      billingModel: "recurring",
      confirmedBillingTotalMinor: 360000,
    }),
  );
});

it("asks for the missing contract total before opening a billing preview", async () => {
  mount(false, null);
  await screen.findByText(englishCopy["deals.winBillingMissingTotal"]);
  expect(
    screen
      .getByRole("button", { name: "Confirm" })
      .getAttribute("aria-disabled"),
  ).toBe("true");
});

it("lets a win skip all billing answers, including a missing price", async () => {
  const confirm = mount(false, null);
  const skip = await screen.findByRole("button", {
    name: englishCopy["deals.billingSkip"],
  });
  await waitFor(() => expect(skip.hasAttribute("disabled")).toBe(false));
  await userEvent.setup().click(skip);
  expect(confirm).toHaveBeenCalledTimes(1);
  expect(confirm.mock.calls[0]?.[0].workStartsOn).toBeUndefined();
  expect(confirm.mock.calls[0]?.[0].billingMonths).toBeUndefined();
  expect(confirm.mock.calls[0]?.[0].billingModel).toBeUndefined();
});
it("asks for billing on a qualifying open stage and sends its answers", async () => {
  const confirm = mount(false, 360000, "open");
  await enterStart();
  expect(
    screen.queryByRole("spinbutton", {
      name: englishCopy["deals.winBillingMonths"],
    }),
  ).toBeNull();
  const { pickOption } = await import("../../../design-system/select-testing");
  await pickOption(
    userEvent.setup(),
    screen.getByRole("combobox", { name: "Billing" }),
    "Monthly",
  );
  fireEvent.change(
    await screen.findByRole("spinbutton", {
      name: englishCopy["deals.winBillingMonths"],
    }),
    { target: { value: "24" } },
  );

  const enabled = await waitFor(() => {
    const current = screen.getByRole("button", { name: "Confirm" });
    expect(takesPress(current)).toBe(true);
    return current;
  });
  await userEvent.setup().click(enabled);
  expect(confirm).toHaveBeenCalledWith(
    expect.objectContaining({
      toStage: expect.objectContaining({ semantic: "open" }),
      workStartsOn: "2026-03-01",
      billingMonths: 24,
      billingModel: "recurring",
    }),
  );
});

it("offers a document reading on open and saves only on confirmation", async () => {
  const save = mount(false, 360000, "open", { start: null });
  expect(await screen.findByText(/Proposal\.pdf/)).toBeTruthy();
  const months = await screen.findByRole("spinbutton", {
    name: englishCopy["deals.winBillingMonths"],
  });
  expect(months.getAttribute("value")).toBe("12");
  const submit = screen.getByRole("button", {
    name: englishCopy["record.save"],
  });
  await waitFor(() => expect(takesPress(submit)).toBe(true));
  expect(save).not.toHaveBeenCalled();
  await userEvent.setup().click(submit);
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      expect.objectContaining({
        work_starts_on: "2028-03-01",
        billing_months: 12,
        billing_model: "recurring",
        confirmed_billing_total_minor: 360000,
      }),
    ),
  );
});
it("keeps a started deal free of the billing ask", () => {
  mount(false, 360000, "open", { start: "2028-03-01" });
  expect(
    screen.queryByRole("button", { name: englishCopy["record.save"] }),
  ).toBeNull();
});
