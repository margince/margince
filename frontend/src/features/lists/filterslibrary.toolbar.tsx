// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type Ref, useState } from "react";
import { SearchField } from "../../design-system/atoms";
import { type FilterPill, FilterPills } from "../../design-system/filterpills";
import { ArchivedSwitch } from "../../design-system/listtoolbar";
import { useT } from "../../i18n";
import {
  type CoreLibraryType,
  OBJECT_TABS,
  useTabWords,
} from "../../lib/filtersaddress";
import { replaceDial } from "../../lib/urlstate";
import { useCountSaid } from "./filterslibrary.group";
import {
  ARCHIVED_PARAM,
  type LibraryReads,
  SEARCH_PARAM,
  TYPE_PARAM,
  usePaused,
} from "./filterslibrary.reads";
import { useNoHitsSentence } from "./filterslibrary.states";
import {
  isArchived,
  isCut,
  type LibraryCut,
  type LibraryItem,
  pillCounts,
  typeOf,
} from "./library";

/** Drawn from the first paint, so nothing moves when the reads answer. A first
 * run draws only the archived switch, once asked for: its note holds the rest. */
export function LibraryToolbar({
  cut,
  reads,
  shown,
  captionOf,
  finders,
  listsOn,
  searchRef,
  archivedRef,
}: Readonly<{
  cut: LibraryCut;
  reads: LibraryReads;
  shown: readonly LibraryItem[];
  captionOf: (item: LibraryItem) => string;
  finders: boolean;
  listsOn: boolean;
  searchRef: Ref<HTMLInputElement>;
  archivedRef: Ref<HTMLSpanElement>;
}>) {
  const t = useT();
  const listsAnswered = !reads.listsPending && !reads.listsFailed;
  // Kept while archived lists are asked for, so a failed read of them can
  // still be turned back off.
  const archivedShown =
    listsOn && (cut.archived || (finders && !reads.listsFailed));
  const noneArchived =
    cut.archived &&
    listsAnswered &&
    !reads.listsHeld &&
    !reads.listsTruncated &&
    !reads.items.some(isArchived);
  if (!finders && !archivedShown) {
    return null;
  }
  return (
    <div className="library-toolbar">
      {finders && (
        <>
          <SearchField
            ref={searchRef}
            value={cut.q}
            onChange={(event) => replaceDial(SEARCH_PARAM, event.target.value)}
            placeholder={t("filters.library.search")}
            aria-label={t("filters.library.search")}
          />
          <TypePills cut={cut} reads={reads} captionOf={captionOf} />
          <ResultStatus
            cut={cut}
            reads={reads}
            shown={shown}
            listsOn={listsOn}
          />
        </>
      )}
      {archivedShown && (
        <span className="library-archived" ref={archivedRef}>
          <ArchivedSwitch
            archived={{
              checked: cut.archived,
              onChange: (next) =>
                replaceDial(ARCHIVED_PARAM, next ? "1" : undefined),
            }}
          />
          {noneArchived && (
            <span className="t-caption">
              {t("filters.library.noneArchived")}
            </span>
          )}
        </span>
      )}
    </div>
  );
}

function TypePills({
  cut,
  reads,
  captionOf,
}: Readonly<{
  cut: LibraryCut;
  reads: LibraryReads;
  captionOf: (item: LibraryItem) => string;
}>) {
  const t = useT();
  const counts = pillCounts(reads.items, cut, captionOf, !reads.countable);
  const projects =
    cut.type === "projects" ||
    reads.items.some((item) => typeOf(item) === "projects");
  const wordsOf = useTabWords();
  const pills: FilterPill<CoreLibraryType | "all">[] = [
    { value: "all", label: t("filters.library.all"), count: counts?.all },
    ...OBJECT_TABS.map((tab) => ({
      value: tab,
      label: wordsOf(tab).tab,
      count: counts?.[tab],
    })),
    ...(projects
      ? [
          {
            value: "projects" as const,
            label: t("lists.type.project"),
            count: counts?.projects,
          },
        ]
      : []),
  ];
  return (
    <FilterPills
      pills={pills}
      value={cut.type}
      onChange={(next) =>
        replaceDial(TYPE_PARAM, next === "all" ? undefined : next)
      }
      label={t("filters.objectLabel")}
    />
  );
}

/** What a search or type left, said once the reader pauses. Silent until the
 * cut first changes: arriving on the page is not a result. */
function ResultStatus({
  cut,
  reads,
  shown,
  listsOn,
}: Readonly<{
  cut: LibraryCut;
  reads: LibraryReads;
  shown: readonly LibraryItem[];
  listsOn: boolean;
}>) {
  const countSaid = useCountSaid();
  const noHits = useNoHitsSentence();
  const cutKey = `${cut.type}\n${cut.q.trim()}`;
  const [arrivedOn] = useState(cutKey);
  const [changed, setChanged] = useState(false);
  if (!changed && cutKey !== arrivedOn) {
    setChanged(true);
  }
  const answered = reads.settled && !reads.failed && !reads.searchPending;
  let said = "";
  if (changed && answered) {
    said =
      shown.length === 0 && isCut(cut)
        ? (noHits(cut) ?? "")
        : countSaid(shown.length, reads.truncated, !listsOn);
  }
  const paused = usePaused(said);
  return (
    <p className="sr-only" role="status">
      {paused}
    </p>
  );
}
