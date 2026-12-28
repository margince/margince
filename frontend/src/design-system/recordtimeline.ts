// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useEffectEvent, useState } from "react";
import { api } from "../api/client";
import type { components, operations } from "../api/schema";
import { startOfDayInZone } from "../format/timezone";
import { timelineBaseKey, timelineReadKeys } from "../lib/activitykeys";
import type { EntityKind } from "../lib/entity";
import type { MessengerProvider } from "../lib/messagingproviders";
import { unwrap } from "../lib/problem";
import { useViewerZone } from "../lib/viewerzone";
import type { ISODate } from "./dateinput";

type Activity = components["schemas"]["Activity"];
type ActivityPage = components["schemas"]["ActivityListResponse"];
type ListActivitiesQuery = NonNullable<
  operations["listActivities"]["parameters"]["query"]
>;
export type ActivityKind = NonNullable<ListActivitiesQuery["kind"]>[number];

/** Every kind the list accepts, in the order the filter offers them. */
export const ACTIVITY_KINDS: readonly ActivityKind[] = [
  "email",
  "message",
  "call",
  "meeting",
  "note",
  "task",
];

/**
 * TimelineFilters is what a reader narrows a record's timeline BY. Every
 * field is sent to the server, because a filter over the held page misses rows.
 * `after` / `before` are calendar days; `timelineQueryParams` makes them instants.
 * `kinds` is the set an open cut asks for. A `kind` the reader picks wins over it.
 */
export type TimelineFilters = Readonly<{
  kind?: ActivityKind;
  thread_key?: string;
  chat_provider?: MessengerProvider;
  kinds?: readonly ActivityKind[];
  q?: string;
  /** Also list the hidden mail threads the reader may restore. */
  include_hidden?: boolean;
  after?: ISODate | "";
  before?: ISODate | "";
}>;

export const NO_TIMELINE_FILTERS: TimelineFilters = {};

export function hasTimelineFilters(filters: TimelineFilters): boolean {
  return Boolean(
    filters.thread_key ||
      filters.chat_provider ||
      filters.kind ||
      filters.kinds?.length ||
      filters.q ||
      filters.include_hidden ||
      filters.after ||
      filters.before,
  );
}

/**
 * The page size every request asks for. A constant because a mobile budget
 * is measured against it (e2e/perf-mobile.spec.ts): a record's open on
 * Fast-3G pays for exactly one page of this size, and a larger first page is
 * a slower first paint on every record.
 */
export const TIMELINE_PAGE_SIZE = 20;

/**
 * dayStartIso turns a picked calendar day into the instant it begins — in the
 * record zone, the clock every timeline row is rendered in, so the day the
 * reader picks is the day the rows show. `daysLater` shifts by whole days,
 * which is how an EXCLUSIVE `before` is spelled from an inclusive "to" date:
 * the next day's start.
 *
 * The zone is a parameter because this is a plain function and the zone now
 * comes from the installation, which only a hook can read. It is threaded from
 * `useRecordTimeline` rather than read here.
 */
export function dayStartIso(day: ISODate, zone: string, daysLater = 0): string {
  return startOfDayInZone(day, zone, daysLater);
}

/**
 * timelineQueryParams is the ONE spelling of a record timeline read for the
 * wire. An absent filter is an absent parameter, never `""`, because the server
 * refuses an empty `kind`.
 */
export function timelineQueryParams(
  entityType: EntityKind,
  id: string,
  filters: TimelineFilters,
  zone: string,
  cursor?: string,
): ListActivitiesQuery {
  const query: ListActivitiesQuery = {
    entity_type: entityType,
    entity_id: id,
    limit: TIMELINE_PAGE_SIZE,
    // One row per email that several colleagues' mailboxes hold, as the 360
    // pages that seed this list show it, so page two continues page one.
    collapse_copies: true,
  };
  if (filters.chat_provider) query.chat_provider = filters.chat_provider;
  if (filters.thread_key) query.thread_key = filters.thread_key;
  if (cursor) query.cursor = cursor;
  const kinds = filters.kind ? [filters.kind] : filters.kinds;
  if (kinds?.length) query.kind = [...kinds];
  if (filters.q?.trim()) query.q = filters.q.trim();
  if (filters.include_hidden) query.include_hidden = true;
  if (filters.after) query.occurred_after = dayStartIso(filters.after, zone);
  if (filters.before)
    query.occurred_before = dayStartIso(filters.before, zone, 1);
  return query;
}

/**
 * useTimelineFilters keeps the filters per RECORD rather than per session:
 * the record route swaps one cached record for another without unmounting
 * the page, so a filter set on one contact would silently narrow the next.
 */
export function useTimelineFilters(
  recordId: string,
): [TimelineFilters, (next: TimelineFilters) => void] {
  const [filters, setFilters] = useState<TimelineFilters>(NO_TIMELINE_FILTERS);
  const [filtersFor, setFiltersFor] = useState(recordId);
  if (filtersFor !== recordId) {
    setFiltersFor(recordId);
    setFilters(NO_TIMELINE_FILTERS);
  }
  return [filters, setFilters];
}

/**
 * RecordTimeline is what a page renders a timeline from. It holds every row
 * loaded so far, whether the server holds older ones, and the one verb that
 * fetches them. `LoadMoreButton` in `querystates.tsx` takes it as-is.
 */
export type RecordTimeline = Readonly<{
  activities: Activity[];
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  fetchNextPage: () => unknown;
  /** No page is on hand yet — neither a seed nor a fetched one. */
  isPending: boolean;
  isSuccess: boolean;
  isError: boolean;
  /** Asks for the thread again after a failed read. */
  refetch: () => unknown;
}>;

/**
 * useRecordTimeline reads the activities linked to ONE record, for the
 * timeline zone of that record's page, as many pages as the reader asks for.
 *
 * It lives here rather than on a screen because six screens render a
 * timeline and each one that reached into a neighbour's file for it made that
 * neighbour a de-facto library — the way `SurfaceState` spent months
 * importable only from `company360.tsx`.
 *
 * `firstPage` is for a page whose composite read (the 360) already carries
 * the newest page: that page is the seed, this hook fetches nothing until
 * the reader presses Load more, and then continues from the seed's cursor.
 * Without it — and whenever a filter is set, because the seed was cut
 * without one — the hook fetches the first page itself. Either way a
 * record's open costs the one request it costs today.
 *
 * The kind is `EntityKind`, not a hand-written union of the three that
 * happened to render a timeline first. `activity_link` has carried a lead arm
 * since migration 0038 and the contract's `entity_type` admits every kind the
 * link table does (ADR-0118/A169), so narrowing here would refuse a read the
 * server answers.
 */
export function useRecordTimeline(
  entityType: EntityKind,
  id: string,
  options: Readonly<{
    filters?: TimelineFilters;
    firstPage?: ActivityPage;
    // False while the record's own read has not yet said the reader may see
    // its activities: a read asked before that only collects a refusal.
    enabled?: boolean;
  }> = {},
): RecordTimeline {
  const filters = options.filters ?? NO_TIMELINE_FILTERS;
  // The seed stands only for the unfiltered read it was cut from.
  const seed = hasTimelineFilters(filters) ? undefined : options.firstPage;
  const zone = useViewerZone();
  const seedCursor = seed?.page.next_cursor ?? undefined;
  const query = useInfiniteQuery({
    // The key the write path invalidates, extended by the filters, the seed's
    // edge and the zone. Spelled without the filters, a kind-narrowed page
    // would be handed to the unfiltered view; spelled without the edge, pages
    // continued from a seed that has since changed would start from a cursor
    // that no longer sits at its end; spelled without the zone, a from/to
    // filter cached under the old record zone would keep answering after an
    // admin moved it, and the rows it returns are cut at day boundaries that
    // have moved with it.
    queryKey: [
      ...timelineBaseKey(entityType, id),
      filters,
      // `seeded` as well as the edge, and NOT because the edge is usually
      // enough. A seed whose page is the whole history has no next cursor, so
      // its edge is null — the same key the seedless read fetched page one
      // under. The seeded mount then finds that page in the cache and shows it
      // BENEATH its own seed: every row of a short history twice.
      { continuesFrom: seedCursor ?? null, seeded: Boolean(seed) },
      { zone },
    ],
    // With a seed the first page is already on screen: nothing is fetched
    // until the reader asks, and `fetchNextPage` fetches regardless of this.
    enabled: !seed && (options.enabled ?? true),
    initialPageParam: seedCursor,
    getNextPageParam: (last: ActivityPage) =>
      last.page.has_more ? (last.page.next_cursor ?? undefined) : undefined,
    queryFn: async ({ pageParam, signal }) => {
      const data = unwrap(
        await api.GET("/activities", {
          signal,
          params: {
            query: timelineQueryParams(
              entityType,
              id,
              filters,
              zone,
              pageParam,
            ),
          },
        }),
      );
      // A 200 with no body is a page with no rows and no edge. `isSuccess`
      // says nothing about whether the body arrived, and a page read off an
      // absent one crashed the record before any row was drawn.
      const page: ActivityPage = {
        data: data?.data ?? [],
        page: data?.page ?? { has_more: false },
      };
      return page;
    },
  });
  // A read the caller has switched off answers nothing, cached pages included:
  // what was readable a moment ago may since have been withheld.
  const on = options.enabled ?? true;
  const fetched = query.data?.pages ?? [];
  const activities = on
    ? [...(seed?.data ?? []), ...fetched.flatMap((page) => page.data)]
    : [];
  useSettlePendingDeliveries(
    entityType,
    id,
    activities.some(awaitsDelivery),
    Boolean(seed),
    query,
  );
  // Before the first Load more there is no fetched page to ask, so the seed
  // answers for the edge; the query's own flag is false while it holds no data.
  const hasNextPage =
    on &&
    (fetched.length > 0 ? query.hasNextPage : Boolean(seed?.page.has_more));
  return {
    activities,
    hasNextPage,
    isFetchingNextPage: query.isFetching,
    fetchNextPage: () => (on ? query.fetchNextPage() : undefined),
    // A read switched off never runs, so it is not pending: react-query keeps
    // a disabled query pending for ever.
    isPending: on && !seed && query.isPending,
    isSuccess: seed ? true : query.isSuccess,
    isError: query.isError,
    refetch: () => (on ? query.refetch() : undefined),
  };
}

/** How often a timeline showing a message still waiting to send reads again. */
export const PENDING_DELIVERY_POLL_MS = 3_000;

// The send answers before the worker delivers, so a message is drawn waiting
// until a read sees it settle. Forty reads cover two minutes; a delivery still
// waiting after that is deferred, and the minute-long record poll takes over.
const PENDING_DELIVERY_POLLS = 40;

function awaitsDelivery(activity: Activity): boolean {
  const delivery =
    activity.email_summary?.delivery ?? activity.message_delivery;
  return delivery?.state === "pending";
}

function useSettlePendingDeliveries(
  entityType: EntityKind,
  id: string,
  pending: boolean,
  seeded: boolean,
  continued: Readonly<{
    data?: Readonly<{ pages: readonly unknown[] }>;
    refetch: (options: { cancelRefetch: boolean }) => Promise<unknown>;
  }>,
) {
  const queryClient = useQueryClient();
  // A read slower than the poll finishes rather than restarting on every tick.
  const settle = useEffectEvent(() => {
    for (const queryKey of timelineReadKeys(entityType, id)) {
      void queryClient.invalidateQueries(
        { queryKey },
        { cancelRefetch: false },
      );
    }
    // A seeded read stays disabled, so invalidation skips the pages Load more
    // fetched; they are read again by hand.
    if (seeded && continued.data?.pages.length) {
      void continued.refetch({ cancelRefetch: false });
    }
  });
  useEffect(() => {
    if (!pending) {
      return;
    }
    let polls = 0;
    const timer = setInterval(() => {
      polls += 1;
      if (polls > PENDING_DELIVERY_POLLS) {
        clearInterval(timer);
        return;
      }
      settle();
    }, PENDING_DELIVERY_POLL_MS);
    return () => clearInterval(timer);
  }, [pending]);
}
