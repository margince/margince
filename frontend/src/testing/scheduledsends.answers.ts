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

/** How the engine answers one message, given everyone it names. */
export type PreviewFor = (
  addresses: readonly string[],
) => ReturnType<typeof allowedPreview>;

const finished = ({ status }: Row) =>
  status === "sent" || status === "cancelled";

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
  const from = Number(query.get("cursor") ?? 0);
  const to = from + Number(query.get("limit") ?? 50);
  const more = to < closed.length;
  return {
    data: closed.slice(from, to),
    page: { has_more: more, next_cursor: more ? String(to) : null },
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

const json = (body: unknown) =>
  new Response(JSON.stringify(body), {
    headers: { "Content-Type": "application/json" },
  });

/** The three reads as fetch-stub routes. `rows` is read on each request. */
export function scheduledRoutes(
  rows: () => readonly Row[],
  preview?: PreviewFor,
) {
  return {
    "GET /scheduled-sends": (_: unknown, url: URL) =>
      json(listAnswer(rows(), url.searchParams)),
    "GET /scheduled-sends/history": (_: unknown, url: URL) =>
      json(historyAnswer(rows(), url.searchParams)),
    "GET /scheduled-sends/send-checks": () =>
      json(checksAnswer(rows(), preview)),
  };
}
