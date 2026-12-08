// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, FIRST_PAGE } from "../../api/client";
import type { components } from "../../api/schema";
import { EmptyState } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { FilterPills } from "../../design-system/filterpills";
import { Panel } from "../../design-system/panel";
import {
  LoadMoreButton,
  QueryGate,
  QueryStates,
} from "../../design-system/querystates";
import { useT } from "../../i18n";
import { isExtensionEntityKind } from "../../lib/entity";
import { useHealthScope } from "../../lib/healthscope";
import { unwrap } from "../../lib/problem";
import { useRecordKindDirectory } from "../../lib/recordkinds";
import { useRoute } from "../../lib/router";
import { hitCounts } from "../../lib/searchcommands";
import {
  SEARCH_HIT_ORDER,
  type SearchHitType,
  searchedTerm,
  searchFilterLabel,
  searchTimedOutLines,
} from "../../lib/searchkinds";
import { useUrlParams } from "../../lib/urlstate";
import { echoedQuery } from "./searchecho";
import { NothingFound } from "./searchnearmatches";
import { AskRow, SearchPanel } from "./searchpanel";
import { type OpenHit, useSearchPanels } from "./searchpanels";
import "./search.css";

type SearchAnswer = components["schemas"]["SearchResponse"];

// RS-1/RS-2: the cross-object search results screen. Hits are grouped by what
// they are so a caller scanning "acme" sees the company, its contacts, its deals
// and the mail about it as separate sections rather than one ranked list.
//
// Unnarrowed, the page asks for a few of EACH type rather than the best fifty
// overall: relevance does not compare across types, and a thread that names an
// account in every paragraph outranks the account, so fifty ranked hits could
// be fifty emails with the company itself nowhere on the page. Narrowed to one
// type, it is that type's ranked list, paged.
//
// The order and the headings come from lib/searchkinds.ts, which the ⌘K palette
// reads too. They were a pair of literals here until a type the server returned
// went missing from both — project hits came back ranked and were dropped on the
// floor, because a list that has to be edited by hand once per new type is a
// list somebody eventually does not edit.

// How many hits of each type the unnarrowed page shows before "Show all".
export const RESULTS_PER_TYPE = 5;

// Both page shapes ask for the contacts working at a matched company, so a
// contact the grouped page lists is still there once "Show all" narrows to it.
const WITH_EMPLOYEES = true;

// Which type the reader has narrowed to. `all` is the absence of a narrowing
// and is spelled by an ABSENT parameter, so one view has exactly one address.
export const SEARCH_TYPE_PARAM = "type";
const ALL_TYPES = "all";
type TypeFilter = SearchHitType | typeof ALL_TYPES;

// An extension kind is accepted whether or not the directory lists it. The
// address may be a bookmark from a seat that could read the kind.
function typeFilterFrom(value: string | undefined): TypeFilter {
  if (value && isExtensionEntityKind(value)) {
    return value;
  }
  return SEARCH_HIT_ORDER.find((kind) => kind === value) ?? ALL_TYPES;
}

// The routed screen. The address's third segment picks the activity panel over
// the email one, and only this screen reads it.
export function SearchRoute() {
  const [params] = useUrlParams();
  const route = useRoute();
  // Keyed on the term, so a new `?q=` starts a fresh page, as a new path
  // segment does.
  const q = searchedTerm(route, params);
  return (
    <SearchScreen key={q} q={q} openActivityId={route.id2} openAs={route.id3} />
  );
}

export function SearchScreen({
  q,
  openActivityId,
  openAs,
}: Readonly<{ q: string; openActivityId?: string; openAs?: string }>) {
  const t = useT();
  const { onOpen, drawers } = useSearchPanels(openActivityId, openAs);
  const [params, setParams] = useUrlParams();
  const filter = typeFilterFrom(params.get(SEARCH_TYPE_PARAM));
  const grouped = useGroupedSearch(q);

  const narrowTo = (next: TypeFilter) => {
    const dials = new Map(params);
    if (next === ALL_TYPES) {
      dials.delete(SEARCH_TYPE_PARAM);
    } else {
      dials.set(SEARCH_TYPE_PARAM, next);
    }
    setParams(dials);
  };

  // The term is edited in the top bar, which carries it on this screen, so
  // the page draws no second field. A bare address asks for one there.
  if (q.trim() === "") {
    return (
      <div className="wrap search-wrap">
        <EmptyState>{t("search.prompt")}</EmptyState>
      </div>
    );
  }
  return (
    <div className="wrap search-wrap">
      <p className="pagesub t-sub search-summary">
        {t("search.summary", { q: echoedQuery(q) })}
      </p>
      {/* Above the results and not inside them, because it survives an empty
          answer: a reader who narrowed and found none needs the way back.
          A pill sends `types` rather than hiding rows already drawn, so a
          narrowed search is a different answer, not a smaller view. */}
      <SearchFilter answer={grouped.data} filter={filter} onChange={narrowTo} />
      {filter === ALL_TYPES ? (
        <GroupedResults
          q={q}
          query={grouped}
          onOpen={onOpen}
          onNarrow={narrowTo}
        />
      ) : (
        <NarrowedResults q={q} type={filter} onOpen={onOpen} />
      )}
      {drawers}
    </div>
  );
}

// The unnarrowed answer: a few of every type. The pills read it on a narrowed
// page too, where it is usually already cached from the page before.
function useGroupedSearch(q: string) {
  const readerScope = useHealthScope();
  return useQuery({
    queryKey: ["search", q, ALL_TYPES, readerScope ?? ""],
    enabled: readerScope !== undefined && q.trim() !== "",
    queryFn: async () =>
      unwrap(
        await api.GET("/search", {
          params: {
            query: {
              q,
              per_type: RESULTS_PER_TYPE,
              with_employees: WITH_EMPLOYEES,
            },
          },
        }),
      ),
  });
}

/**
 * The types the words found, each with how many the answer holds, as the ⌘K
 * palette offers them. A floor reads "5+": the endpoint knows no per-type
 * total. A type that ran out of time stays, since it may hold matches. So
 * does the one narrowed to, so the reader can see where they are.
 */
function SearchFilter({
  answer,
  filter,
  onChange,
}: Readonly<{
  answer: SearchAnswer | undefined;
  filter: TypeFilter;
  onChange: (next: TypeFilter) => void;
}>) {
  const t = useT();
  const directory = useRecordKindDirectory().data?.data ?? [];
  const { counts, floors } = hitCounts(
    answer?.data ?? [],
    answer?.types_with_more ?? [],
  );
  const timedOut = new Set(answer?.types_timed_out ?? []);
  const kinds: readonly SearchHitType[] = [
    ...SEARCH_HIT_ORDER,
    ...directory.map((entry) => entry.name).filter(isExtensionEntityKind),
  ].filter(
    (kind) => (counts[kind] ?? 0) > 0 || timedOut.has(kind) || kind === filter,
  );
  const total = kinds.reduce((sum, kind) => sum + (counts[kind] ?? 0), 0);
  const known = answer !== undefined;
  // A lone "All" pill offers no choice: nothing found, or not answered yet.
  if (kinds.length === 0) {
    return null;
  }
  return (
    <div className="search-filter">
      <FilterPills
        label={t("search.filter.label")}
        value={filter}
        onChange={onChange}
        pills={[
          {
            value: ALL_TYPES as TypeFilter,
            label: t("search.filter.all"),
            // No figure on an empty answer: the sentence below already says so.
            count: known && total > 0 ? total : undefined,
            floor: kinds.some((kind) => floors[kind] || timedOut.has(kind)),
          },
          ...kinds.map((kind) => ({
            value: kind as TypeFilter,
            label: searchFilterLabel(kind, t, directory),
            count:
              known && !timedOut.has(kind) ? (counts[kind] ?? 0) : undefined,
            floor: floors[kind] ?? false,
          })),
        ]}
      />
    </div>
  );
}

// A few of every type that matched, each type's best first, with a way into
// the rest of any type the server says holds more.
function GroupedResults({
  q,
  query,
  onOpen,
  onNarrow,
}: Readonly<{
  q: string;
  query: ReturnType<typeof useGroupedSearch>;
  onOpen: OpenHit;
  onNarrow: (type: SearchHitType) => void;
}>) {
  const t = useT();
  const directory = useRecordKindDirectory().data?.data ?? [];
  return (
    <QueryGate query={query} pendingLabel={t("search.pending")}>
      {(data) => {
        const timedOut = searchTimedOutLines(
          data.types_timed_out ?? [],
          t,
          directory,
        );
        return (
          <div className="search-results arrive-stack">
            {timedOut.map((line) => (
              <Callout key={line} tone="warning" kind="outcome" title={line} />
            ))}
            {data.data.length === 0 ? (
              timedOut.length === 0 ? (
                <NothingFound q={q} matches={data.near_matches} />
              ) : (
                // Every kind ran out of time: the words can still be asked.
                <Panel className="search-panel">
                  <AskRow q={q} />
                </Panel>
              )
            ) : (
              <SearchPanel
                hits={data.data}
                q={q}
                onOpen={onOpen}
                more={{ types: data.types_with_more ?? [], onNarrow }}
              />
            )}
          </div>
        );
      }}
    </QueryGate>
  );
}

// One type's ranked list, paged by the server's keyset cursor.
function NarrowedResults({
  q,
  type,
  onOpen,
}: Readonly<{
  q: string;
  type: SearchHitType;
  onOpen: OpenHit;
}>) {
  const t = useT();
  const readerScope = useHealthScope();
  const query = useInfiniteQuery({
    queryKey: ["search", q, type, readerScope ?? ""],
    enabled: readerScope !== undefined,
    initialPageParam: FIRST_PAGE,
    queryFn: async ({ pageParam }) => {
      return unwrap(
        await api.GET("/search", {
          params: {
            query: {
              q,
              types: [type],
              limit: 50,
              with_employees: WITH_EMPLOYEES,
              cursor: pageParam ?? undefined,
            },
          },
        }),
      );
    },
    getNextPageParam: (last) => last.page.next_cursor ?? null,
  });
  const hits = query.data?.pages.flatMap((page) => page.data) ?? [];
  return (
    <QueryStates query={query} pendingLabel={t("search.pending")}>
      {hits.length === 0 ? (
        <NothingFound q={q} matches={query.data?.pages[0]?.near_matches} />
      ) : (
        <div className="search-results">
          <SearchPanel hits={hits} q={q} onOpen={onOpen} />
          <LoadMoreButton query={query} />
        </div>
      )}
    </QueryStates>
  );
}
