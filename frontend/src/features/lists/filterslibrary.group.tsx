// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Badge, EmptyState, PendingBody } from "../../design-system/atoms";
import { Panel, PanelBody } from "../../design-system/panel";
import { floorFigure, readsAsFloor } from "../../format/figure";
import { formatNumber } from "../../format/format";
import { type PluralBase, useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { LibraryReads } from "./filterslibrary.reads";
import type { LibraryItem } from "./library";
import { LibraryTable, type LibraryTableGroup } from "./listlibrary";

const GROUP_TITLE: Record<LibraryTableGroup, MessageKey> = {
  mine: "filters.library.mine",
  shared: "filters.library.shared",
  views: "filters.library.views",
};

/** One group: its rows, or the rows its reads still owe. A deleted view hands
 * focus to the group holding every saved view. */
export function LibraryGroupPanel({
  group,
  rows,
  reads,
  narrowed,
  captionOf,
  truncatedNote,
  returnFocusTo,
}: Readonly<{
  group: LibraryTableGroup;
  rows: readonly LibraryItem[];
  reads: LibraryReads;
  narrowed: boolean;
  captionOf: (item: LibraryItem) => string;
  /** This group's foot says the library stopped at the server's cap. */
  truncatedNote: boolean;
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
        truncatedNote && (
          <p className="t-caption">
            {t("filters.library.truncated", { limit: reads.limit })}
          </p>
        )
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
          <EmptyState>
            {t(
              group === "shared"
                ? "filters.library.sharedEmpty"
                : "filters.library.mineEmpty",
            )}
          </EmptyState>
        </PanelBody>
      )}
    </Panel>
  );
}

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

/** The group's row count, said with its noun; a read cut short makes it a floor. */
function GroupCount({
  count,
  floor,
  viewsOnly,
}: Readonly<{ count: number; floor: boolean; viewsOnly: boolean }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const figure = formatNumber(count, locale);
  const noun = COUNT_NOUN[viewsOnly ? "views" : "items"];
  const said = plural(
    noun[readsAsFloor(floor, count) ? "floor" : "whole"],
    count,
    {
      count: figure,
    },
  );
  return (
    <Badge job="count">
      <span aria-hidden="true">{floorFigure(figure, floor, count)}</span>
      <span className="sr-only">{said}</span>
    </Badge>
  );
}
