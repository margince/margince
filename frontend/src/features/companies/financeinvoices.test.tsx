// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { RecentInvoices } from "./financeinvoices";

afterEach(cleanup);

type FinanceInvoice = components["schemas"]["FinanceInvoice"];

function invoice(over: Partial<FinanceInvoice>): FinanceInvoice {
  return {
    id: "inv-1",
    number: "RE-2026-0512",
    issued_at: "2026-07-01",
    due_at: "2026-07-31",
    status: "open",
    currency: "EUR",
    gross_minor: 155_000,
    open_minor: 155_000,
    ...over,
  };
}

function drawStatuses(invoices: FinanceInvoice[]) {
  render(
    <LocaleProvider initial="en">
      <RecentInvoices
        summary={{
          company_id: "o-1",
          state: "connected",
          provider: "offline_demo",
          last_synced_at: "2026-08-10T06:00:00Z",
          recent_invoices: invoices,
        }}
      />
    </LocaleProvider>,
  );
}

const badgeOf = (label: string) =>
  screen.getByText(label).closest(".badge")?.className;

describe("an invoice's status badge", () => {
  it("marks an overdue invoice as a failure", () => {
    drawStatuses([invoice({ status: "overdue" })]);
    expect(badgeOf(en["finance.status.overdue"])).toBe(
      "badge badge-danger badge-status",
    );
  });

  it("draws a status this build does not know as a neutral status", () => {
    drawStatuses([
      invoice({ status: "written_off" as FinanceInvoice["status"] }),
    ]);
    expect(badgeOf(en["common.unknownValue"])).toBe("badge badge-status");
  });
});
