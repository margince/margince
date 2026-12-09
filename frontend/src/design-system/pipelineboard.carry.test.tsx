/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { carryCard, liftCard } from "../testing/boardcarry";
import { type BoardColumn, PipelineBoard } from "./pipelineboard";

afterEach(cleanup);

type Card = { id: string; name: string };

const columnsWith = (open: Card[], won: Card[]): BoardColumn<Card>[] => [
  { stage: "open", label: "Open", deals: open },
  { stage: "won", label: "Won", deals: won },
];

const fleet = { id: "c1", name: "Fleet" };
const depot = { id: "c2", name: "Depot" };

function board(
  columns: BoardColumn<Card>[],
  onMove?: (card: Card) => Promise<boolean> | boolean,
  canMove?: (card: Card) => boolean,
) {
  return (
    <LocaleProvider initial="en">
      <PipelineBoard
        variant="plain"
        columns={columns}
        renderCard={(card) => <span>{card.name}</span>}
        onMove={onMove}
        canMove={canMove}
      />
    </LocaleProvider>
  );
}

function cardsIn(stage: string) {
  return [
    ...document.querySelectorAll(`[data-stage="${stage}"] > [data-board-card]`),
  ].map((wrapper) => wrapper.textContent);
}

describe("carrying a board card", () => {
  it("holds the card where it was dropped until the board's data moves it", async () => {
    let answer: (moved: boolean) => void = () => undefined;
    const onMove = vi.fn(
      () => new Promise<boolean>((resolve) => (answer = resolve)),
    );
    const { rerender } = render(board(columnsWith([fleet, depot], []), onMove));

    carryCard("c1", "won");

    expect(onMove).toHaveBeenCalledWith(
      fleet,
      expect.objectContaining({ stage: "won" }),
    );
    expect(cardsIn("won")).toEqual(["Fleet"]);
    expect(cardsIn("open")).toEqual(["Depot"]);

    await act(async () => answer(true));
    // Saved, but the data has not caught up: the card stays where it landed.
    rerender(board(columnsWith([fleet, depot], []), onMove));
    expect(cardsIn("won")).toEqual(["Fleet"]);

    rerender(board(columnsWith([depot], [fleet]), onMove));
    rerender(board(columnsWith([fleet, depot], []), onMove));
    // Once the data showed the move, the hold is gone: a later change shows as is.
    expect(cardsIn("open")).toEqual(["Fleet", "Depot"]);
  });

  it("sends a refused card back to its column", async () => {
    render(board(columnsWith([fleet, depot], []), () => false));

    await act(async () => carryCard("c1", "won"));

    expect(cardsIn("open")).toEqual(["Fleet", "Depot"]);
    expect(cardsIn("won")).toEqual([]);
  });

  it("asks nothing when the card is dropped back in its own column", () => {
    const onMove = vi.fn(() => true);
    render(board(columnsWith([fleet, depot], []), onMove));

    carryCard("c1", "open");

    expect(onMove).not.toHaveBeenCalled();
    expect(cardsIn("open")).toEqual(["Fleet", "Depot"]);
  });

  it("does not lift a card the board may not move", () => {
    render(
      board(
        columnsWith([fleet], []),
        () => true,
        (card) => card.id !== "c1",
      ),
    );

    liftCard("c1");

    expect(document.querySelector(".board-lift")).toBeNull();
  });

  it("does not lift a card on a board that takes no moves", () => {
    render(board(columnsWith([fleet], [])));

    liftCard("c1");

    expect(document.querySelector(".board-lift")).toBeNull();
  });
});
