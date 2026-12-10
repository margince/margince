// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// `#/filters`: every saved view and list the reader can use, in one library,
// and the one place a new filter starts. It shows no builder at all; a filter
// is built on its own page, which "New filter" opens.

import { Plus } from "lucide-react";
import { type RefObject, useEffect, useRef, useState } from "react";
import { PageHeadAction } from "../../components/pageheadaction";
import {
  Button,
  EmptyState,
  OverflowMenu,
  PendingBody,
  SearchField,
} from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { type FilterPill, FilterPills } from "../../design-system/filterpills";
import { ArchivedSwitch } from "../../design-system/listtoolbar";
import { Popover } from "../../design-system/popover";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import {
  type CoreLibraryType,
  type LibraryAnchor,
  NO_TYPE_HITS_LABEL,
  OBJECT_TABS,
  type ObjectTab,
  useObjectTabs,
  useTabWords,
} from "../../lib/filtersaddress";
import { labelFor } from "../../lib/labelfor";
import { useListsAvailable } from "../../lib/lists.queries";
import { problemMessageOf } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { useMe } from "../../lib/session";
import {
  currentParams,
  replaceDial,
  replaceParams,
  useUrlParams,
} from "../../lib/urlstate";
import { useFoldedViewport } from "../../lib/viewport";
import { LibraryGroupPanel } from "./filterslibrary.group";
import {
  ARCHIVED_PARAM,
  cutOf,
  type LibraryReads,
  SEARCH_PARAM,
  TYPE_PARAM,
  useCaptions,
  useLibraryReads,
} from "./filterslibrary.reads";
import {
  cutLibrary,
  groupOf,
  hiddenBy,
  isArchived,
  isCut,
  isFirstRun,
  type LibraryCut,
  type LibraryGroup,
  type LibraryItem,
  listsLanding,
  pillCounts,
  typeOf,
  visibleGroups,
} from "./library";
import { KeptAsLines, TypeGlyph } from "./librarykinds";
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
  // Said once, under the last group the cut-short read fills.
  const truncatedIn = [...groups]
    .reverse()
    .find((group) =>
      group === "mine" ? reads.truncated : reads.listsTruncated,
    );
  return (
    <div className="wrap library-page page-pane">
      <LibraryVerbs type={cut.type} listsOn={listsOn} />
      <LibraryToolbar
        cut={cut}
        reads={reads}
        finders={!firstRun}
        listsOn={listsOn}
      />
      {reads.viewsFailed && (
        <ReadFailed
          title={t("filters.library.viewsFailed")}
          error={reads.viewsError}
          onRetry={reads.retryViews}
        />
      )}
      {reads.listsFailed && (
        <ReadFailed
          title={t("filters.library.listsFailed")}
          error={reads.listsError}
          onRetry={reads.retryLists}
        />
      )}
      {cutEmpty &&
        (reads.searchPending ? (
          <PendingBody label={t("filters.searching")} visible />
        ) : (
          <NoHits cut={cut} />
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
            <FirstRun listsOn={listsOn} archivedAsked={cut.archived} />
          ) : (
            <LibraryGroupPanel
              group={listsOn ? group : "views"}
              rows={shown.filter((item) => groupOf(item, readerId) === group)}
              reads={reads}
              narrowed={narrowed}
              captionOf={captionOf}
              truncatedNote={group === truncatedIn}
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

/** The search and types draw from the first paint, the archived toggle once
 * the lists answer. A first run draws none: its note holds the way in. */
function LibraryToolbar({
  cut,
  reads,
  finders,
  listsOn,
}: Readonly<{
  cut: LibraryCut;
  reads: LibraryReads;
  finders: boolean;
  listsOn: boolean;
}>) {
  const t = useT();
  const listsAnswered = !reads.listsPending && !reads.listsFailed;
  // Kept while archived lists are asked for, so a failed read of them can
  // still be turned back off.
  const archivedShown = listsOn && (cut.archived || (finders && listsAnswered));
  const noneArchived =
    cut.archived &&
    listsAnswered &&
    !reads.listsHeld &&
    !reads.items.some(isArchived);
  if (!finders && !archivedShown) {
    return null;
  }
  return (
    <div className="library-toolbar">
      {finders && (
        <>
          <SearchField
            value={cut.q}
            onChange={(event) => replaceDial(SEARCH_PARAM, event.target.value)}
            placeholder={t("filters.library.search")}
            aria-label={t("filters.library.search")}
          />
          <TypePills
            cut={cut}
            items={reads.items}
            countable={reads.countable}
          />
        </>
      )}
      {archivedShown && (
        <span className="library-archived">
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
  items,
  countable,
}: Readonly<{
  cut: LibraryCut;
  items: readonly LibraryItem[];
  countable: boolean;
}>) {
  const t = useT();
  const counts = pillCounts(items, cut.archived, !countable);
  const projects =
    cut.type === "projects" ||
    items.some((item) => typeOf(item) === "projects");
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

/**
 * The page's primary verb. With a record type pressed it starts that type's
 * filter. Otherwise it asks which records first: a filter is built over the
 * fields of one type, and there is no neutral one to start on.
 */
function NewFilterAction({
  type,
}: Readonly<{ type: CoreLibraryType | "all" }>) {
  const t = useT();
  const wordsOf = useTabWords();
  const tabs = useObjectTabs();
  const open = (tab: ObjectTab) => navigate({ screen: "filters", id: tab });
  if (type !== "all" && type !== "projects") {
    return (
      <Button variant="primary" onClick={() => open(type)}>
        <Plus aria-hidden />
        {wordsOf(type).newFilter}
      </Button>
    );
  }
  return (
    <Popover
      variant="primary"
      label={
        <>
          <Plus aria-hidden />
          {t("filters.library.newFilter")}
        </>
      }
    >
      <p className="t-caption">{t("filters.library.whichRecords")}</p>
      <div className="library-types">
        {tabs.map((tab) => (
          <Button key={tab} align="start" onClick={() => open(tab)}>
            <TypeGlyph type={tab} />
            {wordsOf(tab).tab}
          </Button>
        ))}
      </div>
    </Popover>
  );
}

/** A read that did not answer, said once above the groups, with its Retry. */
function ReadFailed({
  title,
  error,
  onRetry,
}: Readonly<{ title: string; error: unknown; onRetry: () => void }>) {
  const t = useT();
  // An empty fallback, so a failure that names no cause shows its title alone.
  const cause = problemMessageOf(error, t, "").trim();
  return (
    <Callout
      tone="danger"
      kind="event"
      title={title}
      actions={<Button onClick={onRetry}>{t("common.retry")}</Button>}
    >
      {cause === "" ? undefined : cause}
    </Callout>
  );
}

/**
 * Nothing saved yet: what a filter is kept as, and where one starts. The live
 * read cannot say whether archived lists exist, so their way in stays here.
 */
function FirstRun({
  listsOn,
  archivedAsked,
}: Readonly<{ listsOn: boolean; archivedAsked: boolean }>) {
  const t = useT();
  return (
    <EmptyState
      title={t(
        listsOn
          ? "filters.library.firstRunTitle"
          : "filters.library.viewsEmptyTitle",
      )}
    >
      <p>
        {t(
          listsOn
            ? "filters.library.firstRunBody"
            : "filters.library.viewsEmptyBody",
        )}
      </p>
      <KeptAsLines listsOn={listsOn} />
      {listsOn && !archivedAsked && (
        <p className="library-firstrun-foot">
          <Button
            variant="link"
            onClick={() => replaceDial(ARCHIVED_PARAM, "1")}
          >
            {t("filters.library.showArchivedLists")}
          </Button>
        </p>
      )}
    </EmptyState>
  );
}

const UNDO_LABEL: Record<"search" | "type" | "both", MessageKey> = {
  search: "filters.library.clearSearch",
  type: "list.showAll",
  both: "filters.library.clearSearchAndType",
};

/** Nothing left under the cut, and the one verb that undoes what hid it. */
function NoHits({ cut }: Readonly<{ cut: LibraryCut }>) {
  const t = useT();
  const hidden = hiddenBy(cut);
  if (hidden === null) {
    return null;
  }
  const said =
    hidden === "type" && cut.type !== "all"
      ? t(labelFor(NO_TYPE_HITS_LABEL, cut.type))
      : t("filters.library.noHits", { q: cut.q.trim() });
  const undo = () => {
    const next = new Map(currentParams());
    if (hidden !== "type") {
      next.delete(SEARCH_PARAM);
    }
    if (hidden !== "search") {
      next.delete(TYPE_PARAM);
    }
    replaceParams(next);
  };
  return (
    <EmptyState>
      <span className="library-nohits">
        {said}
        <Button variant="link" onClick={undo}>
          {t(UNDO_LABEL[hidden])}
        </Button>
      </span>
    </EmptyState>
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
