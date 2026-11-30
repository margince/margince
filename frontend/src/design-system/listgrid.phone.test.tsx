/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { FOLD_MAX_WIDTH } from "../lib/viewport";
import { stubWindowWidth } from "../testing/phonerow.testkit";
import { type ListColumn, ListTable } from "./listtable";
import { render } from "./listtable.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Deal = { id: string; name: string; amount: string; stage: string };

const columns: ListColumn<Deal>[] = [
  { key: "name", header: "Deal", fixed: true, cell: (deal) => deal.name },
  {
    key: "amount",
    header: "Amount",
    numeric: true,
    phone: "end",
    cell: (deal) => deal.amount,
  },
  {
    key: "stage",
    header: "Stage",
    phone: "caption",
    cell: (deal) => deal.stage,
  },
];

it("ends a row's line with the amount and captions it with the stage", () => {
  stubWindowWidth(FOLD_MAX_WIDTH);
  const { container } = render(
    <ListTable
      rows={[
        {
          id: "d1",
          name: "Fleet retrofit",
          amount: "€48,000",
          stage: "Proposal",
        },
      ]}
      columns={columns}
      rowKey={(deal) => deal.id}
      unit="deals"
    />,
  );

  expect(screen.getByText("Fleet retrofit")).toBeInTheDocument();
  expect(
    container.querySelector('[data-phone="caption"]')?.textContent,
  ).toContain("Proposal");
  expect(container.querySelector('[data-phone="end"]')?.textContent).toBe(
    "€48,000",
  );
});
