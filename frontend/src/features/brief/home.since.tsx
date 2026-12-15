// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useState,
} from "react";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { useViewerId } from "../../lib/session";
import { readStoredJson, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { openQueue } from "./brief.queue";
import { useEditionWhen } from "./home.edition";
import { dealQueueKey } from "./home.glance";
import { rowKey } from "./home.otherdue";
import { isNotice } from "./home.queue";

/** One record as the reader last saw it: its state, and a print of what it says. */
type Seen = Readonly<{ at: number; marks: Readonly<Record<string, string>> }>;

type Change = "added" | "reply" | "changed";

/** What changed on Home since the reader last looked, by record key. */
export type SinceLook = Readonly<{
  /** When the reader last looked; absent on a first look in this browser. */
  since?: number;
  changes: ReadonlyMap<string, Change>;
  /** The drawer entry each changed record opens on. */
  opens: ReadonlyMap<string, string>;
}>;

const FreshKeys = createContext<ReadonlySet<string>>(new Set());

/** Whether the record under this key changed since the reader last looked. */
export const useFresh = (key: string): boolean =>
  useContext(FreshKeys).has(key);

export function FreshProvider({
  look,
  children,
}: Readonly<{ look: SinceLook | undefined; children: ReactNode }>) {
  const keys = new Set(look?.changes.keys() ?? []);
  return <FreshKeys.Provider value={keys}>{children}</FreshKeys.Provider>;
}

// A short print of a record's words, so the store holds a hundred records in a few kilobytes.
function print(text: string): string {
  let hash = 5381;
  for (let at = 0; at < text.length; at++) {
    hash = (hash * 33 + text.charCodeAt(at)) | 0;
  }
  return (hash >>> 0).toString(36);
}

type Printed = Readonly<{
  key: string;
  state: string;
  words: string;
  opens: string;
  reply: boolean;
}>;

/** The records Home prints, each with what would show the reader it moved. Notices are left out: they are no work. */
function recordsOf(data: HomeDeals): Printed[] {
  return [
    ...data.deals.map((deal) => ({
      key: `deal:${deal.id}`,
      state: deal.state,
      words: [
        deal.source.ref?.id,
        deal.source.kind,
        deal.action?.kind,
        deal.due?.at,
      ].join("|"),
      opens: dealQueueKey(deal),
      reply: deal.source.is_reply === true,
    })),
    ...data.leads.rows.map((lead) => ({
      key: `lead:${lead.id}`,
      state: lead.state,
      words: [lead.reply?.state, lead.next_attempt?.at].join("|"),
      opens: `lead:${lead.id}`,
      reply: lead.state === "answered",
    })),
    ...data.other_work
      .filter((item) => !isNotice(item))
      .map((item) => ({
        key: rowKey(item),
        state: item.category,
        words: [item.due_at, item.title, item.detail].join("|"),
        opens: rowKey(item),
        reply: false,
      })),
  ];
}

const marksOf = (records: readonly Printed[]) =>
  Object.fromEntries(
    records.map((record) => [
      record.key,
      `${record.state}~${print(record.words)}`,
    ]),
  );

function parseSeen(value: unknown): Seen | null {
  if (typeof value !== "object" || value === null) return null;
  if (!("at" in value) || !("marks" in value)) return null;
  const { at, marks } = value;
  if (typeof at !== "number" || typeof marks !== "object" || marks === null) {
    return null;
  }
  const kept = Object.entries(marks).filter(
    (entry): entry is [string, string] => typeof entry[1] === "string",
  );
  return { at, marks: Object.fromEntries(kept) };
}

function compare(records: readonly Printed[], seen: Seen): Map<string, Change> {
  const changes = new Map<string, Change>();
  for (const record of records) {
    const was = seen.marks[record.key];
    const now = `${record.state}~${print(record.words)}`;
    if (was === undefined) changes.set(record.key, "added");
    else if (was !== now)
      changes.set(record.key, record.reply ? "reply" : "changed");
  }
  return changes;
}

/**
 * What changed since this reader's last look in this browser. The last look is
 * read once, when Home first has its answer, and every answer after it is
 * kept as the next last look. A first look falls back on the deals the server
 * marks as new since the edition was printed.
 */
const storeKey = (user: string) =>
  ({ family: STORAGE_KEYS.homeLastSeen, member: user }) as const;

export function useSinceLastLook(
  data: HomeDeals | undefined,
): SinceLook | undefined {
  const user = useViewerId();
  const [last, setLast] = useState<Readonly<{ seen: Seen | null }>>();
  if (last === undefined && user !== undefined && data) {
    setLast({ seen: readStoredJson(storeKey(user), parseSeen) });
  }
  const read = last !== undefined;
  useEffect(() => {
    if (user === undefined || !data || !read) return;
    const marks = marksOf(recordsOf(data));
    writeStored(storeKey(user), JSON.stringify({ at: Date.now(), marks }));
  }, [data, read, user]);
  const records = data ? recordsOf(data) : [];
  if (!data || last === undefined) return undefined;
  const opens = new Map(records.map((record) => [record.key, record.opens]));
  if (last.seen) {
    return { since: last.seen.at, changes: compare(records, last.seen), opens };
  }
  const changes = new Map<string, Change>(
    data.deals
      .filter((deal) => deal.new_since_brief)
      .map((deal) => [`deal:${deal.id}`, "added"]),
  );
  return { changes, opens };
}

/**
 * "Since 09:40: 2 replies, 1 changed · Show", under the index. With no earlier
 * look in this browser it says what the edition can tell, or that it cannot.
 */
export function SinceLine({ look }: Readonly<{ look: SinceLook }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const when = useEditionWhen();
  const count = (change: Change) =>
    [...look.changes.values()].filter((kind) => kind === change).length;
  const parts = (
    [
      ["added", "home.since.added"],
      ["reply", "home.since.replies"],
      ["changed", "home.since.changed"],
    ] as const
  ).flatMap(([change, base]) => {
    const n = count(change);
    return n > 0 ? [plural(base, n, { count: formatNumber(n, locale) })] : [];
  });
  const first = [...look.changes.keys()][0];
  const opens = first === undefined ? undefined : look.opens.get(first);
  const head =
    look.since === undefined
      ? t("home.since.edition")
      : t("home.since.at", { when: when(look.since) });
  if (parts.length === 0) {
    return (
      <p className="home-since">
        {look.since === undefined
          ? t("home.since.firstLook")
          : t("home.since.nothing", { when: when(look.since) })}
      </p>
    );
  }
  return (
    <p className="home-since">
      <span>{`${head} ${parts.join(", ")}`}</span>
      {opens && (
        <button
          type="button"
          className="quiet-link"
          onClick={() => openQueue(opens)}
        >
          {t("home.since.show")}
        </button>
      )}
    </p>
  );
}
