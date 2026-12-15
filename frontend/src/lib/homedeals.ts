// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Home's one read: the reader's deals as finished rows, the other work, today's
// meetings, the header values and the counts. The key sits under the Worklist's
// own prefix, so a disposition write that stales the Worklist stales Home too.

import {
  keepPreviousData,
  queryOptions,
  useQueries,
  useQuery,
} from "@tanstack/react-query";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { stable } from "../format/collate";
import { unwrap } from "./problem";
import { useMe } from "./session";
import { HOME_DAY_FRESH_MS, worklistKey } from "./workkeys";

export type HomeDeals = components["schemas"]["HomeDeals"];
export type HomeDealRow = components["schemas"]["HomeDealRow"];
export type HomeDealState = HomeDealRow["state"];
export type HomeSectionState = components["schemas"]["HomeSectionState"];
type WorklistItem = components["schemas"]["WorklistItem"];

// Every Home read, whatever seat it was made for.
export const homeDealsKey = [...worklistKey, "home", "deals"] as const;

/**
 * The key of one seat's Home. The user id is part of the key. A render that
 * follows a session change in another tab can never read the previous seat's
 * answer. It finds an empty key until its own read comes back.
 */
export const homeDealsKeyFor = (seat: string) =>
  [...homeDealsKey, seat] as const;

export function isHomeDealsKey(key: readonly unknown[]): boolean {
  return homeDealsKey.every((part, at) => key[at] === part);
}

// The longest a timer may wait; a browser fires one past 2^31 ms at once.
const LONGEST_WAIT_MS = 60 * 60_000;
// A colleague can take an unassigned lead on screen. Home reads again within
// this long to drop it from the seats that did not take it.
const UNASSIGNED_RECHECK_MS = 60_000;
// A row that comes due moves to Act now once the server reads it again. The
// next read waits for the next due time, plus a little for the clock.
const DUE_SLACK_MS = 2_000;

/**
 * How long until the earliest of these due times, or the freshness window. One
 * helper for Home's read and the board's rows, so both turn Scheduled and Review
 * rows into Act now at the same boundary. A date-only deadline is an instant too.
 */
export function untilNextDue(
  dueAts: readonly (string | null | undefined)[],
  now: number,
  recheckMs = LONGEST_WAIT_MS,
): number {
  let next = Number.POSITIVE_INFINITY;
  for (const at of dueAts) {
    const time = at ? Date.parse(at) : Number.NaN;
    if (time > now && time < next) next = time;
  }
  return Math.min(
    Number.isFinite(next) ? next - now + DUE_SLACK_MS : HOME_DAY_FRESH_MS,
    HOME_DAY_FRESH_MS,
    LONGEST_WAIT_MS,
    recheckMs,
  );
}

/** How long until a row of the answer comes due, or the freshness window. */
export function untilNextHomeDue(
  data: HomeDeals | undefined,
  now: number,
): number {
  const pool = data?.leads.rows.some((lead) => lead.unassigned);
  return untilNextDue(
    [
      ...(data?.deals ?? []).map((row) => row.due?.at),
      ...(data?.other_work ?? []).map((item: WorklistItem) => item.due_at),
      ...(data?.leads.rows ?? []).flatMap((lead) => [
        lead.reply?.sla_deadline_at,
        lead.next_attempt?.at,
      ]),
    ],
    now,
    pool ? UNASSIGNED_RECHECK_MS : LONGEST_WAIT_MS,
  );
}

// An open Home reads again this often while its tab is visible, and on focus.
// A buyer's reply then reaches the row within about a minute.
export const HOME_FOLLOW_MS = 60_000;

// During a rolling update an older server may still count a colleague's
// deal. Remove just those contributions, keeping partial section totals.
function personalWork(home: HomeDeals): HomeDeals {
  const counts = { ...home.counts };
  const deals = home.deals.map((row) => {
    if (row.reader_role !== "account_owner" || !row.counts_for_today)
      return row;
    if (row.state === "suggested")
      counts.suggested = Math.max(0, counts.suggested - 1);
    else if (row.state === "act_now" || row.state === "review")
      counts.deals_need_you = Math.max(0, counts.deals_need_you - 1);
    else return row;
    counts.work_through = Math.max(0, counts.work_through - 1);
    return { ...row, counts_for_today: false };
  });
  return { ...home, counts, deals };
}

export function homeDealsOptions(seat: string) {
  return queryOptions({
    queryKey: homeDealsKeyFor(seat),
    queryFn: async ({ signal }) =>
      personalWork(unwrap(await api.GET("/home/deals", { signal }))),
    staleTime: HOME_FOLLOW_MS,
    refetchOnWindowFocus: true,
    refetchInterval: (query) =>
      Math.min(untilNextHomeDue(query.state.data, Date.now()), HOME_FOLLOW_MS),
  });
}

type SystemIssue = HomeDeals["system"]["issues"][number];
type IssueGroup = Readonly<{
  key: string;
  issue: SystemIssue;
  occurrences: number;
}>;

/** A group of several records opens their screen: a link to one record hides the rest. */
export function groupIssues(issues: readonly SystemIssue[]): IssueGroup[] {
  const groups = new Map<string, IssueGroup>();
  for (const issue of issues) {
    const key = [
      issue.kind,
      issue.title ?? "",
      issue.fix.screen,
      issue.messaging?.provider ?? "",
      issue.messaging?.concern ?? "",
    ].join("|");
    const seen = groups.get(key);
    groups.set(
      key,
      seen
        ? {
            key,
            issue: sameRecord(seen.issue, issue)
              ? seen.issue
              : { ...seen.issue, fix: { screen: issue.fix.screen } },
            occurrences: seen.occurrences + issue.occurrences,
          }
        : { key, issue, occurrences: issue.occurrences },
    );
  }
  return [...groups.values()];
}

const sameRecord = (a: SystemIssue, b: SystemIssue) =>
  (a.fix.record_id ?? "") === (b.fix.record_id ?? "");

/** The rows Home's System tab lists, which every count of system issues gives. */
export function systemIssueCount(data: HomeDeals): number {
  return groupIssues(data.system.issues).length;
}

/** Home's System count from Home's own cached read, never a request of its own. */
export function useCachedSystemIssueCount(): number | undefined {
  const seat = useMe().data?.user?.id;
  const home = useQuery({ ...homeDealsOptions(seat ?? ""), enabled: false });
  return home.data ? systemIssueCount(home.data) : undefined;
}

export function useHomeDeals() {
  const seat = useMe().data?.user?.id;
  return useQuery({
    ...homeDealsOptions(seat ?? ""),
    enabled: seat !== undefined,
  });
}

// The most deals one rows request names, as the contract's `id` parameter caps it.
export const HOME_ROWS_PER_REQUEST = 100;

/** The ids split into the requests that name them, each in id order. */
export function homeRowChunks(dealIds: readonly string[]): string[][] {
  const sorted = [...new Set(dealIds)].sort(stable);
  const chunks: string[][] = [];
  for (let at = 0; at < sorted.length; at += HOME_ROWS_PER_REQUEST) {
    chunks.push(sorted.slice(at, at + HOME_ROWS_PER_REQUEST));
  }
  return chunks;
}

/**
 * Home's rows for the named deals, whoever owns them. The key sits under Home's
 * own, so a write that stales Home stales these rows too.
 */
export function homeDealRowsOptions(seat: string, dealIds: readonly string[]) {
  return queryOptions({
    queryKey: [...homeDealsKey, "rows", seat, dealIds] as const,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/home/deals/rows", {
          params: { query: { id: [...dealIds] } },
          signal,
        }),
      ),
    staleTime: HOME_DAY_FRESH_MS,
    refetchOnWindowFocus: true,
    refetchInterval: (query) =>
      untilNextDue(
        (query.state.data?.deals ?? []).map((row) => row.due?.at),
        Date.now(),
      ),
    // Cards that load later change the ids. The rows read before stay drawn.
    placeholderData: keepPreviousData,
  });
}

/** What the board knows of Home's rows: those read, and the deals a failed read left without. */
export type HomeDealRowsRead = Readonly<{
  rows: ReadonlyMap<string, HomeDealRow>;
  /** Deals named by a request that failed and has no earlier answer. */
  failed: ReadonlySet<string>;
  retry: () => void;
}>;

/**
 * Home's row of each deal the reader may read, by deal id, in one request per
 * hundred deals. A deal with no row is not open, not readable, still loading or
 * in a failed request, which `failed` names.
 */
export function useHomeDealRows(dealIds: readonly string[]): HomeDealRowsRead {
  const seat = useMe().data?.user?.id;
  const chunks = homeRowChunks(dealIds);
  const queries = useQueries({
    queries: chunks.map((chunk) => ({
      ...homeDealRowsOptions(seat ?? "", chunk),
      enabled: seat !== undefined,
    })),
  });
  const rows = new Map<string, HomeDealRow>();
  const failed = new Set<string>();
  queries.forEach((query, at) => {
    for (const row of query.data?.deals ?? []) rows.set(row.id, row);
    if (query.isError && query.data === undefined) {
      for (const id of chunks[at] ?? []) failed.add(id);
    }
  });
  return {
    rows,
    failed,
    retry: () => {
      for (const query of queries) if (query.isError) void query.refetch();
    },
  };
}
