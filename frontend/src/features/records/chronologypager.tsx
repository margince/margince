// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ScrollSentinel } from "../../design-system/scrollsentinel";
import type { TimelineEntry } from "../../design-system/timelineentry";
import { entryDay } from "../../design-system/timelinewhen";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import "../../design-system/timeline.css";

// The paged read under a chronology: what it has, and how to ask for more.
export type PagedRead = Readonly<{
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  isError: boolean;
  fetchNextPage: () => unknown;
}>;

/**
 * ChronologyPager asks for the next page as the reader nears the end of the
 * list, through the one sentinel every scrolling list uses. While a page is on
 * its way, rows in the shape of the rows to come stand in for it.
 */
export function ChronologyPager({
  cut,
  loaded,
  query,
}: Readonly<{
  // The filter the rows answer; another cut is another list.
  cut: string;
  // How many rows are on hand, which moves with each page that lands.
  loaded: number;
  query: PagedRead;
}>) {
  return (
    <div className="tl-pager">
      {query.isFetchingNextPage && <PendingRows />}
      <ScrollSentinel
        list={cut}
        cursor={query.hasNextPage ? String(loaded) : undefined}
        loading={query.isFetchingNextPage}
        failed={query.isError}
        onLoadMore={() => query.fetchNextPage()}
      />
    </div>
  );
}

// Rows on their way, in the shape of the rows they become, so nothing jumps
// when they arrive. The sentinel's own line says it to a screen reader.
function PendingRows() {
  return (
    <ul className="timeline tl-pending" aria-hidden="true">
      {[0, 1].map((row) => (
        <li key={row}>
          <span className="tl-when">
            <span className="skeleton" />
          </span>
          <span className="tl-rail">
            <span className="tl-dot tl-dot-quiet" />
          </span>
          <span className="tl-body">
            <span className="skeleton" />
            <span className="skeleton" />
          </span>
        </li>
      ))}
    </ul>
  );
}

/**
 * HistoryStart marks the end of the list once nothing older is left, so the
 * last row is not mistaken for a page edge.
 */
export function HistoryStart({ oldest }: Readonly<{ oldest: TimelineEntry }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <p className="tl-end">
      {t("chronology.historyStart", { date: entryDay(oldest, locale, zone) })}
    </p>
  );
}
