// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// `#/filters`: every saved view and list the reader can use, in one library,
// and the one place a new filter starts. It shows no builder at all; a filter
// is built on its own page, which "New filter" opens.

import { type RefObject, useEffect, useRef, useState } from "react";
import { PageHeadAction } from "../../components/pageheadaction";
import { OverflowMenu, PendingBody } from "../../design-system/atoms";
import { useT } from "../../i18n";
import type { CoreLibraryType, LibraryAnchor } from "../../lib/filtersaddress";
import { useListsAvailable } from "../../lib/lists.queries";
import { useMe } from "../../lib/session";
import { useUrlParams } from "../../lib/urlstate";
import { useFoldedViewport } from "../../lib/viewport";
import { LibraryGroupPanel } from "./filterslibrary.group";
import { cutOf, useCaptions, useLibraryReads } from "./filterslibrary.reads";
import { FirstRun, NoHits, ReadsFailed } from "./filterslibrary.states";
import { LibraryToolbar } from "./filterslibrary.toolbar";
import {
  cutLibrary,
  cutShortNotes,
  groupOf,
  isCut,
  isFirstRun,
  type LibraryGroup,
  listsLanding,
  visibleGroups,
} from "./library";
import { NewFilterAction } from "./newfilter";
import { NewShortlistAction } from "./newshortlist";
import "./library.css";

export function FiltersLibrary({
  anchor,
}: Readonly<{ anchor?: LibraryAnchor }>) {
  const t = useT();
  const listsOn = useListsAvailable();
  // FiltersScreen draws this page only once the session has answered, so a
  // list is never filed before its owner can be told from the reader.
  const readerId = useMe().data?.user.id;
  const [params] = useUrlParams();
  const cut = cutOf(params);
  const reads = useLibraryReads(cut, listsOn);
  const captionOf = useCaptions(reads.items);
  const shown = cutLibrary(reads.items, cut, captionOf);
  const hasItems =
    !isFirstRun(reads.items) || (cut.archived && reads.items.length > 0);
  const firstRun = reads.settled && !reads.failed && !hasItems;
  const narrowed = isCut(cut);
  const groups = firstRun
    ? []
    : visibleGroups(
        listsOn ? ["mine", "shared"] : ["mine"],
        shown,
        readerId,
        narrowed,
        reads.readOf,
      );
  const anchors = useAnchorFocus(
    anchor,
    anchor === "lists" && listsOn ? listsLanding(shown, readerId) : "mine",
    reads.settled,
  );
  // Nothing matched only once every read, a capped library's server search
  // included, has answered: until then the match may be out or refused.
  const cutEmpty =
    reads.settled &&
    !reads.failed &&
    narrowed &&
    hasItems &&
    shown.length === 0;
  const notesOf = cutShortNotes(groups, {
    views: reads.viewsTruncated,
    lists: reads.listsTruncated,
  });
  const focus = useFocusTargets();
  return (
    <div className="wrap library-page page-pane">
      <LibraryVerbs type={cut.type} listsOn={listsOn} />
      <LibraryToolbar
        cut={cut}
        reads={reads}
        shown={shown}
        captionOf={captionOf}
        finders={!firstRun}
        listsOn={listsOn}
        searchRef={focus.search}
        archivedRef={focus.archived}
      />
      <ReadsFailed reads={reads} />
      {cutEmpty &&
        (reads.searchPending ? (
          <PendingBody label={t("filters.searching")} visible />
        ) : (
          <NoHits cut={cut} onUndone={focus.toSearch} />
        ))}
      {/* The first-run state takes the saved-views group's place, so the group
          a deleted last view handed focus to stays mounted and keeps it. */}
      {(firstRun ? (["mine"] as const) : groups).map((group) => (
        <div
          key={group}
          ref={group === "mine" ? anchors.mine : anchors.shared}
          className="arrival-focus"
          data-testid="library-anchor"
          tabIndex={-1}
        >
          {firstRun ? (
            <FirstRun
              listsOn={listsOn}
              archivedAsked={cut.archived}
              onShowArchived={focus.toArchivedOnceDrawn}
            />
          ) : (
            <LibraryGroupPanel
              group={listsOn ? group : "views"}
              rows={shown.filter((item) => groupOf(item, readerId) === group)}
              reads={reads}
              narrowed={narrowed}
              captionOf={captionOf}
              cutShort={notesOf(group)}
              returnFocusTo={() => anchors.mine.current}
            />
          )}
        </div>
      ))}
    </div>
  );
}

/**
 * The page's two verbs, in its head. A phone keeps New filter in sight and
 * puts New Shortlist one press behind More, as a list page folds its verbs.
 */
function LibraryVerbs({
  type,
  listsOn,
}: Readonly<{ type: CoreLibraryType | "all"; listsOn: boolean }>) {
  const t = useT();
  const folded = useFoldedViewport();
  const newFilter = <NewFilterAction type={type} />;
  if (!listsOn) {
    return <PageHeadAction>{newFilter}</PageHeadAction>;
  }
  return (
    <PageHeadAction>
      {folded ? (
        <>
          {newFilter}
          <OverflowMenu label={t("list.headActions")} keepMounted>
            <NewShortlistAction />
          </OverflowMenu>
        </>
      ) : (
        <>
          <NewShortlistAction />
          {newFilter}
        </>
      )}
    </PageHeadAction>
  );
}

/**
 * An address lands on its `landing` group, or on the one drawn when a cut or
 * the first-run state leaves that out. Focus waits one commit after the rows
 * draw, so the shell's scroll memory cannot undo the move.
 */
function useAnchorFocus(
  anchor: LibraryAnchor | undefined,
  landing: LibraryGroup,
  settled: boolean,
): Readonly<{
  mine: RefObject<HTMLDivElement | null>;
  shared: RefObject<HTMLDivElement | null>;
}> {
  const mine = useRef<HTMLDivElement | null>(null);
  const shared = useRef<HTMLDivElement | null>(null);
  const [ready, setReady] = useState(false);
  const landed = useRef(false);
  useEffect(() => {
    if (settled) {
      setReady(true);
    }
  }, [settled]);
  useEffect(() => {
    if (!ready || anchor === undefined || landed.current) {
      return;
    }
    landed.current = true;
    const [own, other] = landing === "shared" ? [shared, mine] : [mine, shared];
    (own.current ?? other.current)?.focus();
  }, [ready, anchor, landing]);
  return { mine, shared };
}

/** Where focus goes once the control that held it is gone: the search field
 * after an undo verb, the archived toggle after Show archived lists. */
function useFocusTargets() {
  const search = useRef<HTMLInputElement | null>(null);
  const archivedWanted = useRef(false);
  const archived = (slot: HTMLSpanElement | null) => {
    if (slot !== null && archivedWanted.current) {
      archivedWanted.current = false;
      slot.querySelector("button")?.focus();
    }
  };
  return {
    search,
    archived,
    toSearch: () => search.current?.focus(),
    toArchivedOnceDrawn: () => {
      archivedWanted.current = true;
    },
  };
}
