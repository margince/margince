// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { FilterPills } from "../../design-system/filterpills";
import { stable } from "../../format/collate";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { BOARD_NEXT_PARAM, BOARD_STATE_PARAM } from "../../lib/deals.queries";
import { DEAL_STATES, displayState, stateWord } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDealState } from "../../lib/homedeals";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import type { Deal } from "./deals";
import "./dealboard.homefilter.css";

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

/** The cuts, the deals that pass them, and whether more cards are still to load. */
export function useBoardNarrow(
  deals: readonly Deal[],
  rows: ReadonlyMap<string, HomeDealRow>,
  columns: ReadonlyMap<string, Readonly<{ hasNextPage: boolean }>>,
) {
  const { narrow, setState, setNext } = useHomeNarrow();
  return {
    narrow,
    setState,
    setNext,
    narrowed: narrows(narrow),
    shown: narrowDeals(deals, rows, narrow),
    floor: [...columns.values()].some((read) => read.hasNextPage),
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

/** The pills above the board, and the line that says a cut holds no card. */
export function HomeNarrowHead({
  rows,
  board,
}: Readonly<{
  rows: ReadonlyMap<string, HomeDealRow>;
  board: ReturnType<typeof useBoardNarrow>;
}>) {
  const t = useT();
  const { narrow, narrowed, shown, floor, setState, setNext } = board;
  return (
    <>
      {(rows.size > 0 || narrowed) && (
        <HomeNarrowBar
          rows={rows}
          narrow={narrow}
          floor={floor}
          onState={setState}
          onNext={setNext}
        />
      )}
      {narrowed && shown.length === 0 && (
        <p className="home-foot">{t("deals.homeNarrowNone")}</p>
      )}
    </>
  );
}

/**
 * The two rows of pills above the board. Counts are of the cards the board
 * holds, so a column with more to load makes each of them a floor.
 */
export function HomeNarrowBar({
  rows,
  narrow,
  floor,
  onState,
  onNext,
}: Readonly<{
  rows: ReadonlyMap<string, HomeDealRow>;
  narrow: HomeNarrow;
  floor: boolean;
  onState: (value: string) => void;
  onNext: (value: string) => void;
}>) {
  const t = useT();
  const all = [...rows.values()];
  const inState = all.filter(
    (row) => !narrow.state || displayState(row) === narrow.state,
  );
  const kinds = [...new Set(all.map(actionKindOf))].sort(stable);
  const count = (n: number) => ({ count: n, floor });
  return (
    <div className="deal-narrow">
      <FilterPills
        label={t("home.deals.filter")}
        value={narrow.state}
        onChange={onState}
        pills={[
          { value: "", label: t("home.deals.all"), ...count(all.length) },
          ...DEAL_STATES.map((state: HomeDealState) => ({
            value: state,
            label: stateWord(state, t),
            ...count(all.filter((row) => displayState(row) === state).length),
          })),
        ]}
      />
      <FilterPills
        label={t("deals.next.label")}
        value={narrow.next}
        onChange={onNext}
        pills={[
          { value: "", label: t("home.deals.all"), ...count(inState.length) },
          ...kinds.map((kind) => ({
            value: kind,
            label: ACTION_WORD[kind] ? t(ACTION_WORD[kind]) : kind,
            ...count(
              inState.filter((row) => actionKindOf(row) === kind).length,
            ),
          })),
        ]}
      />
    </div>
  );
}
