// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Badge, EmptyState, PendingBody } from "../../design-system/atoms";
import { Panel, PanelBody } from "../../design-system/panel";
import { floorFigure, readsAsFloor } from "../../format/figure";
import { formatNumber } from "../../format/format";
import { type PluralBase, useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { LibraryReads } from "./filterslibrary.reads";
import type { CutShortRead, LibraryItem } from "./library";
import { LibraryTable, type LibraryTableGroup } from "./listlibrary";

const GROUP_TITLE: Record<LibraryTableGroup, MessageKey> = {
  mine: "filters.library.mine",
  shared: "filters.library.shared",
  views: "filters.library.views",
};

/** A shared group with nothing in it says nothing, so the page draws no block
 * for it. Rows held from the previous archived toggle, a read still out or
 * failed, a narrowing cut and a cut-short note each keep it drawn. */
export function sharedGroupHidden({
  rows,
  reads,
  narrowed,
  cutShort,
}: Readonly<{
  rows: readonly LibraryItem[];
  reads: LibraryReads;
  narrowed: boolean;
  cutShort: readonly CutShortRead[];
}>): boolean {
  return (
    reads.readOf("shared") === "answered" &&
    !reads.listsHeld &&
    rows.length === 0 &&
    !narrowed &&
    cutShort.length === 0
  );
}

/** One group: its rows, or the rows its reads still owe. A deleted view hands
 * focus to the group holding every saved view. */
export function LibraryGroupPanel({
  group,
  rows,
  reads,
  narrowed,
  captionOf,
  cutShort,
  returnFocusTo,
}: Readonly<{
  group: LibraryTableGroup;
  rows: readonly LibraryItem[];
  reads: LibraryReads;
  narrowed: boolean;
  captionOf: (item: LibraryItem) => string;
  /** The reads this group's foot says the server stopped at its cap. */
  cutShort: readonly CutShortRead[];
  returnFocusTo: () => HTMLElement | null;
}>) {
  const t = useT();
  const title = t(GROUP_TITLE[group]);
  const listsHere = group !== "views";
  const read = reads.readOf(group === "shared" ? "shared" : "mine");
  // Rows held from the previous archived toggle cannot say the group is empty.
  const answered = read === "answered" && !(listsHere && reads.listsHeld);
  const floor =
    (group !== "shared" && reads.viewsTruncated) ||
    (listsHere && reads.listsTruncated);
  return (
    <Panel
      title={title}
      className="library-pane"
      titleAction={
        answered && (
          <GroupCount
            count={rows.length}
            floor={floor}
            viewsOnly={!listsHere}
          />
        )
      }
      footer={
        cutShort.length > 0 && <CutShortNotes notes={cutShort} reads={reads} />
      }
    >
      {rows.length > 0 && (
        <LibraryTable
          label={title}
          items={rows}
          group={group}
          captionOf={captionOf}
          returnFocusTo={returnFocusTo}
        />
      )}
      {read === "pending" && rows.length === 0 && (
        <PendingBody label={t("filters.library.loading")} lines={6} />
      )}
      {answered && rows.length === 0 && !narrowed && (
        <PanelBody>
          <EmptyState>{t("filters.library.mineEmpty")}</EmptyState>
        </PanelBody>
      )}
    </Panel>
  );
}

/** Says where each read the server cut short stopped. */
export function CutShortNotes({
  notes,
  reads,
}: Readonly<{ notes: readonly CutShortRead[]; reads: LibraryReads }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  if (notes.length === 0) {
    return null;
  }
  return (
    <div className="library-notes">
      {notes.map((read) => {
        const limit = read === "views" ? reads.viewsLimit : reads.listsLimit;
        return (
          <p key={read} className="t-caption">
            {plural(CUT_SHORT_NOTE[read], limit, {
              count: formatNumber(limit, locale),
            })}
          </p>
        );
      })}
    </div>
  );
}

const CUT_SHORT_NOTE: Record<CutShortRead, PluralBase> = {
  views: "filters.library.truncatedViews",
  lists: "filters.library.truncatedLists",
};

const COUNT_NOUN: Record<
  "items" | "views",
  Record<"whole" | "floor", PluralBase>
> = {
  items: {
    whole: "filters.library.itemsCount",
    floor: "filters.library.itemsAtLeast",
  },
  views: {
    whole: "filters.library.viewsCount",
    floor: "filters.library.viewsAtLeast",
  },
};

/** A row count said with its noun; a read cut short makes it a floor. */
export function useCountSaid(): (
  count: number,
  floor: boolean,
  viewsOnly: boolean,
) => string {
  const plural = usePlural();
  const { locale } = useLocale();
  return (count, floor, viewsOnly) =>
    plural(
      COUNT_NOUN[viewsOnly ? "views" : "items"][
        readsAsFloor(floor, count) ? "floor" : "whole"
      ],
      count,
      { count: formatNumber(count, locale) },
    );
}

/** The group's row count: the figure for the eye, the sentence for the ear. */
function GroupCount({
  count,
  floor,
  viewsOnly,
}: Readonly<{ count: number; floor: boolean; viewsOnly: boolean }>) {
  const { locale } = useLocale();
  const said = useCountSaid()(count, floor, viewsOnly);
  return (
    <Badge job="count">
      <span aria-hidden="true">
        {floorFigure(formatNumber(count, locale), floor, count)}
      </span>
      <span className="sr-only">{said}</span>
    </Badge>
  );
}
