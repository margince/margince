/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { UTC_ZONE } from "../format/timezone";
import { LocaleProvider } from "../i18n";
import { carryCard } from "../testing/boardcarry";
import type { DealOwnerSeat } from "./dealowner";
import { type BoardDeal, PipelineBoard } from "./pipelineboard";

afterEach(cleanup);

const ana: DealOwnerSeat = { id: "u-ana", name: "Ana Lima" };
const ben: DealOwnerSeat = { id: "u-ben", name: "Ben Okafor" };

function deal(id: string, owner: DealOwnerSeat | null): BoardDeal {
  return {
    id,
    name: `Deal ${id}`,
    company: "",
    companyId: "",
    valueMinor: 100_000,
    currency: "EUR",
    idleSince: "2026-06-01T12:00:00Z",
    measuredAt: Date.parse("2026-06-10T12:00:00Z"),
    owner,
  };
}

function column(stage: string, deals: BoardDeal[], collapsed?: boolean) {
  return {
    stage,
    label: stage,
    probabilityPct: 20,
    rawMinor: 200_000,
    weightedMinor: 40_000,
    currency: "EUR",
    deals,
    collapsed,
  };
}

function ownerMarks(
  deals: BoardDeal[],
  folded: BoardDeal[] = [],
  onMove?: () => Promise<boolean>,
): number {
  const { container } = render(
    <LocaleProvider initial="en">
      <PipelineBoard
        columns={[column("s1", deals), column("s2", folded, true)]}
        onToggleColumn={() => undefined}
        onMove={onMove}
        cardHref={(each) => `#/deals/${each.id}`}
        zone={UTC_ZONE}
      />
    </LocaleProvider>,
  );
  return container.querySelectorAll(".deal-owner").length;
}

describe("the owner's mark on a board's cards", () => {
  it("is drawn on every owned card when the board holds several owners", () => {
    expect(ownerMarks([deal("a", ana), deal("b", ben)])).toBe(2);
  });

  it("is left off when every card has the one owner, as on Mine", () => {
    expect(ownerMarks([deal("a", ana), deal("b", ana)])).toBe(0);
  });

  it("counts only the cards on screen, not those in a folded column", () => {
    expect(ownerMarks([deal("a", ana)], [deal("b", ben)])).toBe(0);
  });

  it("counts the cards as they stand while a move into a folded column is out", () => {
    ownerMarks(
      [deal("a", ana), deal("b", ben)],
      [],
      () => new Promise<boolean>(() => undefined),
    );
    carryCard("b", "s2");
    expect(document.querySelectorAll(".deal-owner")).toHaveLength(0);
  });

  it("counts an unowned card as an owner of its own", () => {
    expect(ownerMarks([deal("a", ana), deal("b", null)])).toBe(1);
  });
});
