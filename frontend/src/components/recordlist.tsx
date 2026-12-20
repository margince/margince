import { type ReactNode, useRef } from "react";
import type { components } from "../api/schema";
import { AppLink } from "../design-system/applink";
import { Button } from "../design-system/atoms";
import { useListFocusHandoff } from "../design-system/listfocus";
import type { ListChip } from "../design-system/listsurface.dials";
import {
  AbsentCell,
  type ListColumn,
  WithheldCell,
} from "../design-system/listtable";
import { RowTags } from "../design-system/rowtags";
import { listDay } from "../format/listformat";
import type { useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { type RequiredGrant, useCan } from "../lib/capability";
import { CREATE_ID } from "../lib/createpage";
import { routeHash, type Screen } from "../lib/router";
import type { RowSignal } from "../lib/rowsignal";
import { GLOBAL_DIALS, hashWithParams, useUrlParams } from "../lib/urlstate";
import { useActionRefusal } from "../lib/writerefusal";
import { OwnerName } from "./entityref";
import {
  type ListQuery,
  type ListState,
  useTagChips,
  type ViewSpec,
} from "./listquery";
import { useOwnerChips } from "./ownerdials";
import { RowSignalView } from "./rowsignal";

type RowTag = components["schemas"]["RowTag"];

/**
 * The columns and views every owner-scoped record list shares (contacts,
 * companies, leads), defined ONCE.
 *
 * Three lists carried three copies of the Owner column, and when the column
 * was fixed on Contacts and Companies (it had rendered "typed by a contact" for
 * every human-captured row) the Leads copy kept the bug. A column that exists
 * on two lists is defined here; a screen adds only what is specific to its
 * record.
 */

/** A row that can be owned and was created at some point. */
export type OwnedRecord = {
  owner_id?: string | null;
  created_at?: string;
  last_activity_at?: string | null;
};

/** A row that carries tags. The three record lists and the pipeline all do. */
export type TaggedRecord = {
  tags?: readonly RowTag[];
};

type Translate = ReturnType<typeof useT>;
type Locale = ReturnType<typeof useLocale>["locale"];

/**
 * The Tags column: how this record is filed.
 *
 * Not sortable. Sorting a multi-value cell has to pick one of its values to
 * sort by, and whichever it picks the order is a claim about the row that the
 * row does not make — filtering by a tag is the question a reader actually
 * has, and the filter answers it exactly.
 */
export function tagsColumn<Row extends TaggedRecord>(
  t: Translate,
): ListColumn<Row> {
  return {
    key: "tags",
    header: t("tags.columnHeader"),
    holds: "tags",
    cell: (row) => <TagsCell tags={row.tags} />,
  };
}

// The server leaves a row's tags unset both when it has none and when the
// reader may not read tags. Only the first is a known empty.
function TagsCell({ tags }: Readonly<{ tags?: readonly RowTag[] }>) {
  const readable = useCan("tag", "read");
  if (tags?.length) {
    return <RowTags tags={tags} />;
  }
  return readable ? <AbsentCell /> : <WithheldCell />;
}

/** The filter chips an owner-scoped, taggable list opens with, in this order. */
export function useOwnerTagChips(): readonly ListChip[] {
  return [...useOwnerChips(), ...useTagChips()];
}

/** The Owner column: whose record this is, sortable by owner_id. */
export function ownerColumn<Row extends OwnedRecord>(
  t: Translate,
): ListColumn<Row> {
  return {
    key: "owner",
    header: t("list.owner"),
    cell: (row) => (
      <OwnerName ownerId={row.owner_id} unowned={t("list.unowned")} face />
    ),
    sort: "owner_id",
    // The cell names an unowned record too, which the order puts last.
    sortValue: (row) => row.owner_id,
    holds: "colleague",
    // Last to give way: who works a record matters more than when it began.
    narrowHidden: 3,
  };
}

/**
 * The Owner column, or none while every row has the same owner: the reader's
 * own rows, or the unassigned queue. There each cell would say the same.
 */
export function ownerColumnUnlessOneOwner<Row extends OwnedRecord>(
  t: Translate,
  state: Readonly<{ query: ListQuery }>,
  viewerId: string | undefined,
): readonly ListColumn<Row>[] {
  const { owner_id, unassigned } = state.query.filters;
  const mine = viewerId !== undefined && owner_id === viewerId;
  return mine || unassigned === "true" ? [] : [ownerColumn<Row>(t)];
}

/** The Created column, in the record zone, sortable by created_at. */
export function createdColumn<Row extends OwnedRecord>(
  t: Translate,
  locale: Locale,
  recordZone: string,
): ListColumn<Row> {
  return {
    key: "created",
    header: t("list.created"),
    holds: "date",
    narrowHidden: 1,
    cell: (row) =>
      row.created_at ? listDay(row.created_at, locale, recordZone) : null,
    sort: "created_at",
    // The column is often hidden, and the order means more than its header.
    sortWords: { asc: t("table.oldestFirst"), desc: t("table.newestFirst") },
  };
}

/**
 * The order a record list's server keeps with no sort and among ties: newest
 * first, by creation and then id (`storekit` `ListSort.OrderBy`).
 */
export function recordListOrder(t: Translate) {
  const newest = t("table.newestFirst");
  return { unsorted: newest, ties: newest };
}

/**
 * The Last activity CELL, without a column around it.
 *
 * Split out for the one record whose last activity is DERIVED rather than
 * stored: a lead's comes from activity_link, and the list machinery orders by a
 * column of the row's own table, so that header must not offer a sort. It draws
 * the same cell as everyone else, and taking the cell rather than the column is
 * how it says so without a second renderer.
 */
export function lastActivityCell<Row extends OwnedRecord>(
  locale: Locale,
  recordZone: string,
): (row: Row) => ReactNode {
  return (row) =>
    row.last_activity_at
      ? listDay(row.last_activity_at, locale, recordZone)
      : null;
}

export function lastActivityColumn<Row extends OwnedRecord>(
  t: Translate,
  locale: Locale,
  recordZone: string,
): ListColumn<Row> {
  return {
    key: "lastActivity",
    header: t("list.lastActivity"),
    holds: "date",
    cell: lastActivityCell<Row>(locale, recordZone),
    sort: "last_activity_at",
  };
}

/**
 * The column of a row's one live signal, which `decide` reads from the row.
 * It takes the key of the column it replaced, so a reader's ticks still hold.
 */
export function signalColumn<Row extends OwnedRecord>(
  t: Translate,
  recordZone: string,
  decide: (row: Row, now: number, zone: string) => RowSignal | null,
  column: Readonly<{ key: string; sortLabel?: string }>,
): ListColumn<Row> {
  return {
    ...column,
    header: t("list.signal"),
    holds: "signal",
    // The signal shown need not be the last touch, but the touch is the order.
    sort: "last_activity_at",
    sortValue: (row) => row.last_activity_at,
    // The dash is returned bare, so a phone row can tell it and drop it.
    cell: (row) => {
      const now = Date.now();
      const signal = decide(row, now, recordZone);
      return signal ? (
        <RowSignalView signal={signal} now={now} zone={recordZone} />
      ) : (
        <AbsentCell />
      );
    },
  };
}

/**
 * The views every record list opens with: everything newest-first, and —
 * for a signed-in reader — theirs. A screen appends its own (lifecycle cuts,
 * score cuts). Every tab here NARROWS: an order alone is the sort menu's job,
 * and a tab that only sorted duplicated an entry already in it.
 */
export function standardViews(
  viewerId: string | undefined,
  options: Readonly<{ sort?: string; mineFirst?: boolean }> = {},
): readonly ViewSpec[] {
  const sort = options.sort ?? "-created_at";
  const all: ViewSpec = { label: "list.viewAll", sort };
  if (!viewerId) return [all];

  const mine: ViewSpec = {
    label: "list.viewMine",
    sort,
    filters: { owner_id: viewerId },
  };
  return options.mineFirst ? [mine, all] : [all, mine];
}

/**
 * What an empty "Mine" tab says, and the way back to everything. Undefined
 * unless Mine is the only narrowing: over a search, "no deals owned by you"
 * names a cause that is not the cause. Defined, it replaces the table's line
 * as `emptyLine`, since the reader set no filter to clear.
 */
export function mineEmptyLine<Row>({
  t,
  state,
  viewerId,
  unit,
}: Readonly<{
  t: Translate;
  state: ListState<Row>;
  viewerId: string | undefined;
  /** The plural noun for these rows, so the sentence names them. */
  unit: MessageKey;
}>): ReactNode | undefined {
  if (!viewerId) return undefined;
  return viewEmptyLine(state, "owner_id", viewerId, t, {
    sentence: t("list.emptyMine", { unit: t(unit) }),
  });
}

/** The contacts list's "Shared with me" view, beside Mine. */
export function sharedWithMeView(sort = "-created_at"): ViewSpec {
  return {
    label: "list.viewSharedWithMe",
    sort,
    filters: { shared_with_me: "true" },
  };
}

/** What an empty "Shared with me" view says, on the terms of `mineEmptyLine`. */
export function sharedEmptyLine<Row>({
  t,
  state,
  unit,
}: Readonly<{ t: Translate; state: ListState<Row>; unit: MessageKey }>):
  | ReactNode
  | undefined {
  return viewEmptyLine(state, "shared_with_me", "true", t, {
    sentence: t("list.emptyShared", { unit: t(unit) }),
  });
}

function viewEmptyLine<Row>(
  state: ListState<Row>,
  key: string,
  value: string,
  t: Translate,
  { sentence }: Readonly<{ sentence: string }>,
): ReactNode | undefined {
  const { [key]: narrowed, ...others } = state.query.filters;
  if (narrowed !== value) {
    return undefined;
  }
  if (state.query.q || Object.values(others).some(Boolean)) {
    return undefined;
  }
  return (
    <span>
      {sentence}{" "}
      <ShowAll setQuery={state.setQuery} drop={key} label={t("list.showAll")} />
    </span>
  );
}

function ShowAll({
  setQuery,
  drop,
  label,
}: Readonly<{
  setQuery: ListState<unknown>["setQuery"];
  drop: string;
  label: string;
}>) {
  const button = useRef<HTMLButtonElement>(null);
  useListFocusHandoff(button);
  return (
    <Button
      ref={button}
      onClick={() =>
        setQuery((query) => {
          const { [drop]: _narrowed, ...rest } = query.filters;
          return { ...query, filters: rest };
        })
      }
    >
      {label}
    </Button>
  );
}

/** Opens the head's own create form at `#/<screen>/new`, so no second form is
 *  mounted. The list's dials ride along: a deal lands in the pipeline on screen. */
export function EmptyCreateLink({
  screen,
  requires,
  label,
  className = "lt-linkish",
  asks,
}: Readonly<{
  screen: Screen;
  requires: RequiredGrant;
  label: ReactNode;
  className?: string;
  /** What the form starts with, as create-page dials (lib/createpage.ts). */
  asks?: Readonly<Record<string, string>>;
}>) {
  const [params] = useUrlParams();
  const refused = useActionRefusal(requires) !== undefined;
  if (refused) {
    return null;
  }
  const dials = new Map(params);
  for (const key of GLOBAL_DIALS) {
    dials.delete(key);
  }
  for (const [key, value] of Object.entries(asks ?? {})) {
    dials.set(key, value);
  }
  return (
    <AppLink
      className={className}
      href={hashWithParams(routeHash({ screen, id: CREATE_ID }), dials)}
    >
      {label}
    </AppLink>
  );
}
