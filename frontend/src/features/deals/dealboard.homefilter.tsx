// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { OwnFilters } from "../../design-system/listtable";
import { type Translator, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { BOARD_NEXT_PARAM, BOARD_STATE_PARAM } from "../../lib/deals.queries";
import { DEAL_STATES, displayState, stateWord } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDealState } from "../../lib/homedeals";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import type { Deal } from "./deals";

// The board's two cuts by Home's row of each deal: its state and the kind of its
// main action. Both ride in the address, so opening a card and pressing Back
// finds the board cut as it was left. Home's "Open pipeline" sets the state.

/** The cut a deal with no main action falls in. */
export const NO_ACTION = "none";

export type HomeNarrow = Readonly<{
  /** One of `DEAL_STATES`, or empty for every state. */
  state: string;
  /** An action kind, `NO_ACTION`, or empty for every action. */
  next: string;
}>;

export const narrows = (narrow: HomeNarrow): boolean =>
  narrow.state !== "" || narrow.next !== "";

/** The cuts the address names. A state Home does not have reads as no cut. */
export function useHomeNarrow() {
  const [params] = useUrlParams();
  const { replaceDial } = useAddressWriters();
  const asked = params.get(BOARD_STATE_PARAM) ?? "";
  const narrow: HomeNarrow = {
    state: DEAL_STATES.some((state) => state === asked) ? asked : "",
    next: params.get(BOARD_NEXT_PARAM) ?? "",
  };
  return {
    narrow,
    setState: (value: string) => replaceDial(BOARD_STATE_PARAM, value),
    setNext: (value: string) => replaceDial(BOARD_NEXT_PARAM, value),
  };
}

const actionKindOf = (row: HomeDealRow): string =>
  row.action?.kind ?? NO_ACTION;

function matches(row: HomeDealRow | undefined, narrow: HomeNarrow): boolean {
  if (!row) return false;
  if (narrow.state && displayState(row) !== narrow.state) return false;
  return !narrow.next || actionKindOf(row) === narrow.next;
}

/**
 * The deals whose Home row passes the cuts. A deal with no row, because it is
 * closed or not readable, passes none of them. With no cut every deal passes.
 */
export function narrowDeals(
  deals: readonly Deal[],
  rows: ReadonlyMap<string, HomeDealRow>,
  narrow: HomeNarrow,
): Deal[] {
  if (!narrows(narrow)) return [...deals];
  return deals.filter((deal) => matches(rows.get(deal.id), narrow));
}

/** The cuts, and the deals that pass them. */
export function useBoardNarrow(
  deals: readonly Deal[],
  rows: ReadonlyMap<string, HomeDealRow>,
) {
  const { narrow } = useHomeNarrow();
  return {
    narrow,
    narrowed: narrows(narrow),
    shown: narrowDeals(deals, rows, narrow),
  };
}

const ACTION_WORD: Record<string, MessageKey> = {
  call: "home.action.callNobody",
  email: "home.action.emailNobody",
  open_task: "home.action.openTask",
  create_task: "home.action.createTask",
  open_meeting_brief: "home.action.openBrief",
  bring_in_manager: "home.action.bringInManager",
  [NO_ACTION]: "deals.next.none",
};

// The cuts' keys in the Filters drawer, apart from every query filter's name.
const STATE_CUT = "home_state";
const NEXT_CUT = "home_next";

/**
 * The two cuts as filters of the board's own, listed in the Filters drawer
 * under Activity beside the query's filters. They narrow only the board.
 */
export function useHomeCutFilters(
  t: Translator,
  onBoard: boolean,
): OwnFilters | undefined {
  const { narrow, setState, setNext } = useHomeNarrow();
  const group = t("deals.filterGroupActivity");
  if (!onBoard) return undefined;
  return {
    chips: [
      {
        key: STATE_CUT,
        label: t("home.deals.filter"),
        allLabel: t("home.deals.all"),
        group,
        options: DEAL_STATES.map((state: HomeDealState) => ({
          value: state,
          label: stateWord(state, t),
        })),
      },
      {
        key: NEXT_CUT,
        label: t("deals.next.label"),
        allLabel: t("home.deals.all"),
        group,
        options: Object.entries(ACTION_WORD).map(([kind, word]) => ({
          value: kind,
          label: t(word),
        })),
      },
    ],
    chosen: { [STATE_CUT]: narrow.state, [NEXT_CUT]: narrow.next },
    onChange: (key, value) =>
      key === STATE_CUT ? setState(value) : setNext(value),
  };
}

/** The line that says the cuts hold no card. */
export function HomeNarrowNone({
  board,
}: Readonly<{ board: ReturnType<typeof useBoardNarrow> }>) {
  const t = useT();
  return board.narrowed && board.shown.length === 0 ? (
    <p className="home-foot">{t("deals.homeNarrowNone")}</p>
  ) : null;
}
