// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { DealCardHooks } from "./dealcard";
import type {
  BoardColumn,
  BoardDeal,
  BoardMoneyColumn,
  BoardRecord,
} from "./pipelineboard";

// What a caller hands `PipelineBoard`, by variant.

export type BoardHandlers<Record extends BoardRecord> = {
  countLabel?: (count: number) => string;
  /**
   * Fold or unfold one column. Given only by a board that has a collapsed
   * column. Without it the head is inert text, so a board with no such column
   * grows no button a reader can press to no effect.
   */
  onToggleColumn?: (column: BoardColumn<Record>) => void;
  columnExtras?: (column: BoardColumn<Record>) => ReactNode;
  /**
   * A card carried to another column. Given, the board's cards can be carried.
   * The card waits where it was dropped until this answers: true keeps it
   * there until the columns show it, false sends it back.
   */
  onMove?: (
    record: Record,
    column: BoardColumn<Record>,
  ) => Promise<boolean> | boolean;
  /** Which cards can be carried; every card when absent. */
  canMove?: (record: Record) => boolean;
};

export type CardRenderer<Record extends BoardRecord> = (
  record: Record,
  column: BoardColumn<Record>,
) => ReactNode;

export type PlainBoardProps<Record extends BoardRecord> =
  BoardHandlers<Record> & {
    variant: "plain";
    columns: BoardColumn<Record>[];
    renderCard: CardRenderer<Record>;
  };

export type DealBoardProps = BoardHandlers<BoardDeal> &
  DealCardHooks & {
    variant?: "deal";
    columns: BoardMoneyColumn[];
    /**
     * Each card's own address. Required, because every card on this board opens a
     * deal and a card that opens a record is a link (see `DealCard`'s `href`).
     * A function rather than a field on the deal: the address is the screen's
     * vocabulary and this tier holds no routes.
     */
    cardHref: (deal: BoardDeal) => string;
    onOpen?: (deal: BoardDeal, event: React.MouseEvent) => void;
    /** The zone a close date is read in; see `DealCard`'s `zone`. */
    zone: string;
    /** What each band's open figure is; see `ColumnTotals`' `label`. */
    valueLabel?: string;
  };
