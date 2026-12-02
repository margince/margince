// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { type FormEvent, type ReactNode, useState } from "react";
import { api, FIRST_PAGE } from "../../api/client";
import type { components } from "../../api/schema";
import { Button, EmptyState, SearchField } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { FilterPills } from "../../design-system/filterpills";
import { Panel, PanelBody } from "../../design-system/panel";
import {
  LoadMoreButton,
  QueryGate,
  QueryStates,
} from "../../design-system/querystates";
import { RecordCardList } from "../../design-system/recordcard";
import { useNow } from "../../format/now";
import { useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { isExtensionEntityKind } from "../../lib/entity";
import { useHealthScope } from "../../lib/healthscope";
import { unwrap } from "../../lib/problem";
import { useRecordKindDirectory } from "../../lib/recordkinds";
import { navigate, useRoute } from "../../lib/router";
import {
  bestIdentifierMatch,
  groupSearchHits,
  SEARCH_HIT_ORDER,
  type SearchHitType,
  searchFilterLabel,
  searchGroupHeading,
  searchGroupType,
  searchHitHasCard,
  searchTimedOutLines,
} from "../../lib/searchkinds";
import { useUrlParams } from "../../lib/urlstate";
import { SearchHit } from "./searchhit";
import { NearMatches } from "./searchnearmatches";
import { type OpenHit, useSearchPanels } from "./searchpanels";
import "./search.css";

type SearchResult = components["schemas"]["SearchResult"];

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
export function SearchRoute(
  props: Readonly<{ q: string; openActivityId?: string }>,
) {
  const [params] = useUrlParams();
  // A link from outside may carry the term as `?q=`, the way most sites spell
  // a search address; the path segment wins when both are there. Keyed on the
  // term, so a new `?q=` starts a fresh field, as a new path segment does.
  const q = props.q || params.get(QUERY_PARAM) || "";
  return <SearchScreen key={q} {...props} q={q} openAs={useRoute().id3} />;
}

const QUERY_PARAM = "q";

// How much of the term an empty answer repeats. A pasted paragraph is still
// the reader's search, but the sentence about it must stay a sentence.
const ECHO_MAX = 80;

/** The term as an empty answer repeats it, cut with an ellipsis past ECHO_MAX. */
export function echoedQuery(q: string): string {
  const points = Array.from(q);
  return points.length > ECHO_MAX
    ? `${points.slice(0, ECHO_MAX).join("")}…`
    : q;
}

export function SearchScreen({
  q,
  openActivityId,
  openAs,
}: Readonly<{ q: string; openActivityId?: string; openAs?: string }>) {
  const t = useT();
  const [draft, setDraft] = useState(q);
  const { onOpen, drawers } = useSearchPanels(openActivityId, openAs);
  const [params, setParams] = useUrlParams();
  const filter = typeFilterFrom(params.get(SEARCH_TYPE_PARAM));
  const directory = useRecordKindDirectory().data?.data ?? [];
  const kinds: readonly SearchHitType[] = [
    ...SEARCH_HIT_ORDER,
    ...directory.map((entry) => entry.name).filter(isExtensionEntityKind),
  ];

  const narrowTo = (next: TypeFilter) => {
    const dials = new Map(params);
    if (next === ALL_TYPES) {
      dials.delete(SEARCH_TYPE_PARAM);
    } else {
      dials.set(SEARCH_TYPE_PARAM, next);
    }
    setParams(dials);
  };

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const next = draft.trim();
    if (next) {
      navigate({ screen: "search", id: encodeURIComponent(next) });
    }
  };

  return (
    <div className="wrap">
      <form onSubmit={submit} className="search-bar">
        <SearchField
          value={draft}
          placeholder={t("search.placeholder")}
          aria-label={t("search.placeholder")}
          onChange={(event) => setDraft(event.target.value)}
        />
      </form>
      {/* No term, no read — and therefore no gate. A query held back by `enabled`
          reports `pending` in react-query v5, so handing it to QueryGate drew
          three loading bars under this box forever, with nothing in flight: a
          bare `#/search` is reachable from the address bar, and the page it
          showed said "working on it" about a request that had not been made.
          The screen asks for a term instead. */}
      {q.trim() === "" ? (
        <EmptyState>{t("search.prompt")}</EmptyState>
      ) : (
        <>
          {/* Drawn above the results and not inside them, because it survives
              an empty answer: a reader who narrowed to Deals and found none
              needs the control that got them there in order to get back.

              The narrowing is a SERVER dial: a pill sends `types` rather than
              hiding rows already drawn, so a narrowed search is a different
              answer and not a smaller view of the same one. That is also why
              no pill carries a count — the endpoint knows no per-type total,
              and a figure derived from what happens to be on screen would be
              a number the reader could act on and could not trust. */}
          <div className="search-filter">
            <FilterPills
              label={t("search.filter.label")}
              value={filter}
              onChange={narrowTo}
              pills={[
                {
                  value: ALL_TYPES as TypeFilter,
                  label: t("search.filter.all"),
                },
                ...kinds.map((kind) => ({
                  value: kind as TypeFilter,
                  label: searchFilterLabel(kind, t, directory),
                })),
              ]}
            />
          </div>
          {filter === ALL_TYPES ? (
            <GroupedResults q={q} onOpen={onOpen} onNarrow={narrowTo} />
          ) : (
            <NarrowedResults q={q} type={filter} onOpen={onOpen} />
          )}
        </>
      )}
      {drawers}
    </div>
  );
}

// A few of every type that matched, each type's best first, with a way into
// the rest of any type the server says holds more.
function GroupedResults({
  q,
  onOpen,
  onNarrow,
}: Readonly<{
  q: string;
  onOpen: OpenHit;
  onNarrow: (type: SearchHitType) => void;
}>) {
  const t = useT();
  const directory = useRecordKindDirectory().data?.data ?? [];
  const readerScope = useHealthScope();
  const query = useQuery({
    queryKey: ["search", q, ALL_TYPES, readerScope ?? ""],
    enabled: readerScope !== undefined,
    queryFn: async () => {
      return unwrap(
        await api.GET("/search", {
          params: {
            query: {
              q,
              per_type: RESULTS_PER_TYPE,
              with_employees: WITH_EMPLOYEES,
            },
          },
        }),
      );
    },
  });
  return (
    <QueryGate query={query} pendingLabel={t("search.pending")}>
      {(data) => {
        const timedOut = searchTimedOutLines(
          data.types_timed_out ?? [],
          t,
          directory,
        );
        return (
          <>
            {timedOut.map((line) => (
              <Callout key={line} tone="warning" kind="outcome" title={line} />
            ))}
            {data.data.length === 0 ? (
              <>
                {timedOut.length === 0 && (
                  <EmptyState>
                    {t("search.empty", { q: echoedQuery(q) })}
                  </EmptyState>
                )}
                <NearMatches matches={data.near_matches} />
              </>
            ) : (
              <SearchGroups
                results={data.data}
                onOpen={onOpen}
                more={{ types: data.types_with_more ?? [], onNarrow }}
              />
            )}
          </>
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
        <>
          <EmptyState>{t("search.empty", { q: echoedQuery(q) })}</EmptyState>
          <NearMatches matches={query.data?.pages[0]?.near_matches} />
        </>
      ) : (
        <>
          <SearchGroups results={hits} onOpen={onOpen} />
          <LoadMoreButton query={query} />
        </>
      )}
    </QueryStates>
  );
}

function SearchGroups({
  results,
  onOpen,
  more,
}: Readonly<{
  results: SearchResult[];
  onOpen: OpenHit;
  // Which types hold more than is drawn, and how to show them. Absent on a
  // narrowed page, where the rest arrives by loading more instead.
  more?: Readonly<{
    types: readonly string[];
    onNarrow: (type: SearchHitType) => void;
  }>;
}>) {
  const t = useT();
  // One clock for the page: a hit dates itself against it.
  const clock = {
    now: new Date(useNow(60_000)),
    companyZone: useCompanyZone(),
  };
  const directory = useRecordKindDirectory().data?.data ?? [];
  const groups = groupSearchHits(results);
  const best = bestIdentifierMatch(results);
  return (
    <div className="search-groups arrive-stack">
      {best && (
        <Panel title={t("search.bestMatch")}>
          <PanelBody>
            <SearchHitList card={searchHitHasCard(best.type)}>
              <SearchHit hit={best} onOpen={onOpen} clock={clock} />
            </SearchHitList>
          </PanelBody>
        </Panel>
      )}
      {groups.map(({ group, hits }, index) => {
        const heading = searchGroupHeading(group, t, directory);
        const type = searchGroupType(group);
        // Emails and activities narrow to one list and the server counts them
        // as one type, so only the first of their groups offers the rest.
        const offersMore =
          more?.types.includes(type) &&
          groups.findIndex((other) => searchGroupType(other.group) === type) ===
            index;
        return (
          <Panel
            key={group}
            title={heading}
            titleAction={
              offersMore &&
              more && (
                <Button
                  aria-label={t("search.group.showAllNamed", {
                    group: searchFilterLabel(type, t, directory),
                  })}
                  onClick={() => more.onNarrow(type)}
                >
                  {t("list.showAll")}
                </Button>
              )
            }
          >
            <PanelBody>
              <SearchHitList card={searchHitHasCard(type)}>
                {hits.map((hit) => (
                  <SearchHit
                    key={`${hit.type}:${hit.id}`}
                    hit={hit}
                    onOpen={onOpen}
                    clock={clock}
                  />
                ))}
              </SearchHitList>
            </PanelBody>
          </Panel>
        );
      })}
    </div>
  );
}

// Hits drawn as cards stack as the design system's card list; the rest are
// plain rows.
function SearchHitList({
  card,
  children,
}: Readonly<{ card: boolean; children: ReactNode }>) {
  return card ? (
    <RecordCardList>{children}</RecordCardList>
  ) : (
    <ul className="search-hits">{children}</ul>
  );
}
