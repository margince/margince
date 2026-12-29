// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { allowedPreview } from "./sendpermission.testkit";

// The scheduled-message reads as the server answers them, over one set of rows.
// Stories and tests share it, so neither shows a row on a tab the server would not.

/** What the fake reads of a message; a row may carry more. */
export type Row = Readonly<{
  id: string;
  status: string;
  version: number;
  to: readonly string[];
  cc?: readonly string[];
  bcc?: readonly string[];
  activity_id?: string | null;
  channel_provider?: string;
  timed?: boolean;
  delivery_status?: string | null;
  sent_at?: string | null;
  updated_at: string;
}>;

/** How the engine answers one message, given everyone it names; undefined for not checked. */
export type PreviewFor = (
  addresses: readonly string[],
) => ReturnType<typeof allowedPreview> | undefined;

const finished = ({ status, delivery_status }: Row) =>
  status === "sent" ||
  status === "cancelled" ||
  delivery_status === "sent_by_hand" ||
  delivery_status === "privacy_stopped";

/** `GET /scheduled-sends`, narrowed by `open` and `activity_id`. */
export function listAnswer<R extends Row>(
  rows: readonly R[],
  query: URLSearchParams,
): R[] {
  const activityId = query.get("activity_id");
  return rows.filter(
    (row) =>
      !(query.get("open") === "true" && finished(row)) &&
      (activityId === null || row.activity_id === activityId),
  );
}

/** `GET /scheduled-sends/history`: the last closed first, cut by `cursor` and `limit`. */
export function historyAnswer<R extends Row>(
  rows: readonly R[],
  query: URLSearchParams,
) {
  const closedAt = (row: Row) => Date.parse(row.sent_at ?? row.updated_at);
  const closed = rows
    .filter(
      (row) =>
        finished(row) &&
        (row.timed !== false || row.delivery_status === "parked"),
    )
    .sort((a, b) => closedAt(b) - closedAt(a));
  // As on the server, a cursor names a row, so a page repeats none when one closes.
  const cursor = query.get("cursor");
  const from = closed.findIndex(({ id }) => id === cursor) + 1;
  const data = closed.slice(from, from + Number(query.get("limit") ?? 50));
  const more = from + data.length < closed.length;
  return {
    data,
    page: { has_more: more, next_cursor: more ? data.at(-1)?.id : null },
  };
}

/** `GET /scheduled-sends/send-checks`, for every message that waits. */
export function checksAnswer(
  rows: readonly Row[],
  preview: PreviewFor = allowedPreview,
) {
  return {
    data: rows
      .filter((row) => row.status === "scheduled" && !row.channel_provider)
      .map(({ id, version, to, cc = [], bcc = [] }) => ({
        id,
        version,
        preview: preview([...to, ...cc, ...bcc]),
      })),
  };
}

/** The three reads as fetch-stub routes. `rows` is read on each request. */
export function scheduledRoutes(
  rows: () => readonly Row[],
  preview?: PreviewFor,
) {
  return {
    "GET /scheduled-sends": (_: unknown, url: URL) =>
      Response.json(listAnswer(rows(), url.searchParams)),
    "GET /scheduled-sends/history": (_: unknown, url: URL) =>
      Response.json(historyAnswer(rows(), url.searchParams)),
    "GET /scheduled-sends/send-checks": () =>
      Response.json(checksAnswer(rows(), preview)),
  };
}
