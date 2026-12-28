import { useInfiniteQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { EntityRef } from "../../components/entityref";
import { Button, EmptyState, SearchField } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { DateInput, type ISODate } from "../../design-system/dateinput";
import { useSettledValue } from "../../design-system/debouncedsearch";
import { WriteRefused } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { formatNumber } from "../../format/format";
import { startOfDayInZone } from "../../format/timezone";
import { useLocale, usePlural, useT } from "../../i18n";
import {
  CAPTURE_CONTACT_PARAM,
  withoutCaptureContact,
} from "../../lib/capturereview";
import { useOpenEmail } from "../../lib/openemail";
import { problemCodeOf, unwrap } from "../../lib/problem";
import { useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { OpenEmailDrawer } from "../mail/openemaildrawer";
import {
  HELD_STATUSES,
  type HeldStatus,
  heldStatusLabel,
} from "./held-threads.counts";
import { useHeldDecision } from "./held-threads.decide";
import { HeldReview } from "./held-threads.review";
import "./held-threads.css";

import { kindLabel } from "./held-threads.cells";
import { HeldThreadTable } from "./held-threads.table";
// What this mailbox is holding back from the team, and the one press that
// releases a thread.
//
// An owner could already do this from a record's timeline, one thread at a
// time. What they could not do is ask "what am I holding" — and during a
// classifier outage that is the only question worth asking, because every new
// thread lands pending and stays there until the model answers again.
//
// The caller's own mailbox and nobody else's. The endpoint has no admin view
// for the same reason this card has no filter by colleague: the rows name
// threads judged legal, personnel or personal, so a shared list would disclose
// exactly what holding them prevents.

export type HeldThread = components["schemas"]["HeldThread"];

/** What the list is narrowed to. Every filter runs on the server. */
export type HeldFilters = Readonly<{
  q?: string;
  status?: HeldStatus;
  from?: string;
  to?: string;
  reason?: string;
  [CAPTURE_CONTACT_PARAM]?: string;
}>;

/** One seat's held threads, a page at a time, narrowed on the server. */
export function useHeldThreads(filters: HeldFilters = {}) {
  // One key for one question: an empty search is no search, so the card and
  // the unfiltered drawer share a read.
  const narrowed = { ...filters, q: filters.q || undefined };
  const contact = narrowed[CAPTURE_CONTACT_PARAM] ?? null;
  return useInfiniteQuery({
    queryKey: ["held-threads", contact, narrowed],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/capture/held-threads", {
          params: {
            query: {
              cursor: pageParam,
              ...narrowed,
            },
          },
        }),
      ),
    // A server older than paging sent the whole list and no page.
    getNextPageParam: (last) => last.page?.next_cursor ?? undefined,
    // The drawer opens over the card's own read, so opening it is not a
    // second read of the same list.
    staleTime: 30_000,
    // A new search keeps the rows it replaces until its answer lands, so the
    // table never reads as empty while the server is still looking. Another
    // contact's rows never stand in under this contact's name.
    placeholderData: (previous, previousQuery) =>
      previousQuery?.queryKey[1] === contact ? previous : undefined,
  });
}

/** The held list with its search and status filter, read on the server. */
export function HeldThreads() {
  const t = useT();
  const zone = useViewerZone();
  const [openEmail, setOpenEmail] = useOpenEmail();
  const [params, setParams] = useUrlParams();
  const contact = params.get(CAPTURE_CONTACT_PARAM);
  const [typed, setTyped] = useState("");
  const [status, setStatus] = useState<HeldStatus | "">("");
  const [reason, setReason] = useState("");
  const [from, setFrom] = useState<ISODate | "">("");
  const [to, setTo] = useState<ISODate | "">("");
  const [browse, setBrowse] = useState(false);
  const [reviewing, setReviewing] = useState(false);
  const q = useSettledValue(typed.trim());
  const narrowed = [q, status, reason, from, to, contact].some(Boolean);
  const active = narrowed || browse;
  const held = useHeldThreads(
    heldFilters({ q, status, reason, from, to, contact }, zone),
  );
  const loadMore = held.hasNextPage
    ? () => void held.fetchNextPage()
    : undefined;
  const first = held.data?.pages[0];
  const contactRefused = problemCodeOf(held.error) === "not_found";
  const decide = useHeldDecision();
  const rows = [
    ...new Map(
      (held.data?.pages ?? [])
        .flatMap((page) => page.data)
        .filter((row) => row.has_message && row.activity_id)
        .filter((row) => !decide.decided.has(row.thread_key))
        .map((row) => [row.thread_key, row]),
    ).values(),
  ];
  // Both failures show in the review too. A refused answer or a page that did
  // not load is then never hidden behind the end of the queue.
  const readFailure = (
    <WriteRefused
      titleKey="heldThreads.notLoaded"
      error={held.error}
      actions={
        <Button pending={held.isRefetching} onClick={() => void held.refetch()}>
          {t("common.retry")}
        </Button>
      }
    />
  );
  const writeFailure = (
    <WriteRefused titleKey="heldThreads.notSaved" error={decide.error} />
  );
  if (reviewing) {
    return (
      <div className="form-stack">
        {readFailure}
        {writeFailure}
        <HeldReview
          rows={rows}
          decide={decide}
          loading={held.isFetching}
          failed={held.isError}
          stale={held.isPlaceholderData}
          onLoadMore={loadMore}
          onClose={() => setReviewing(false)}
        />
      </div>
    );
  }
  return (
    <div className="form-stack">
      <div className="held-threads-lead">
        <p>{t("heldThreads.sub")}</p>
        {rows.length > 0 && !held.isPlaceholderData && (
          <Button
            variant="primary"
            disabled={decide.running !== null}
            onClick={() => setReviewing(true)}
          >
            {t("heldThreads.review")}
          </Button>
        )}
      </div>
      <SearchField
        aria-label={t("heldThreads.search")}
        placeholder={t("heldThreads.search")}
        value={typed}
        onChange={(event) => setTyped(event.target.value)}
      />
      <div className="held-threads-filters">
        <Select
          aria-label={t("heldThreads.statusFilter")}
          value={status}
          options={[
            { value: "", label: t("heldThreads.statusAll") },
            ...HELD_STATUSES.map((value) => ({
              value,
              label: t(heldStatusLabel[value]),
            })),
          ]}
          onChange={(value) =>
            setStatus(HELD_STATUSES.find((status) => status === value) ?? "")
          }
        />
        <Select
          aria-label={t("heldThreads.reasonFilter")}
          value={reason}
          options={[
            { value: "", label: t("heldThreads.anyReason") },
            ...Object.entries(kindLabel).map(([value, key]) => ({
              value,
              label: t(key),
            })),
          ]}
          onChange={setReason}
        />
        <DateInput
          aria-label={t("heldThreads.from")}
          value={from}
          onChange={(event) => setFrom(event.target.value)}
        />
        <DateInput
          aria-label={t("heldThreads.to")}
          value={to}
          onChange={(event) => setTo(event.target.value)}
        />
      </div>
      {first && <BacklogCallout stalled={first.counts.stalled} />}
      {contact && (
        <ContactFilter
          contactId={contact}
          refused={contactRefused}
          onClear={() => setParams(withoutCaptureContact(params))}
        />
      )}
      {!contactRefused && readFailure}
      {!contactRefused && (
        <HeldListBody
          rows={rows}
          active={active}
          pending={held.isPending}
          failed={held.isError}
          onBrowse={() => setBrowse(true)}
          table={
            <HeldThreadTable
              rows={rows}
              decide={decide}
              failed={held.isError}
              stale={held.isPlaceholderData}
              onLoadMore={loadMore}
              onOpenMail={setOpenEmail}
            />
          }
        />
      )}
      <OpenEmailDrawer
        activityId={openEmail}
        zone={zone}
        onClose={() => setOpenEmail(null)}
      />
      {writeFailure}
      {active && held.hasNextPage && (
        <Button
          pending={held.isFetchingNextPage}
          onClick={() => void held.fetchNextPage()}
        >
          {t("heldThreads.loadMore")}
        </Button>
      )}
    </div>
  );
}

// The list's narrowing as the server reads it: an empty control narrows
// nothing, and a day runs from midnight to midnight in the reader's zone.
function heldFilters(
  picked: Readonly<{
    q: string | undefined;
    status: HeldStatus | "";
    reason: string;
    from: ISODate | "";
    to: ISODate | "";
    contact: string | null | undefined;
  }>,
  zone: string,
): HeldFilters {
  return {
    q: picked.q,
    status: picked.status || undefined,
    reason: picked.reason || undefined,
    [CAPTURE_CONTACT_PARAM]: picked.contact ?? undefined,
    from: picked.from
      ? new Date(startOfDayInZone(picked.from, zone)).toISOString()
      : undefined,
    to: picked.to
      ? new Date(startOfDayInZone(picked.to, zone, 1)).toISOString()
      : undefined,
  };
}

// A failed next page keeps the rows already read, beside the error and the
// retry. Only a read with no rows at all leaves the error alone.
function HeldListBody({
  rows,
  active,
  pending,
  failed,
  onBrowse,
  table,
}: Readonly<{
  rows: HeldThread[];
  active: boolean;
  pending: boolean;
  failed: boolean;
  onBrowse: () => void;
  table: ReactNode;
}>) {
  const t = useT();
  if (failed && rows.length === 0) return null;
  if (!active) {
    return <Button onClick={onBrowse}>{t("heldThreads.browse")}</Button>;
  }
  if (pending) return <p role="status">{t("common.loading")}</p>;
  if (rows.length === 0) {
    return <EmptyState>{t("heldThreads.noMatch")}</EmptyState>;
  }
  return table;
}

// The list a contact's timeline opened. The server answers 404 for a contact
// the reader may not read or one that is archived, which is not an empty list.
function ContactFilter({
  contactId,
  refused,
  onClear,
}: Readonly<{ contactId: string; refused: boolean; onClear: () => void }>) {
  const t = useT();
  const clear = (
    <Button variant="link" onClick={onClear}>
      {t("heldThreads.allThreads")}
    </Button>
  );
  if (refused) {
    return (
      <WriteRefused
        titleKey="heldThreads.contactNotLoaded"
        message={t("heldThreads.contactUnavailable")}
        actions={clear}
      />
    );
  }
  return (
    <div className="held-threads-contact">
      <span>
        {t("heldThreads.withContact")}{" "}
        <EntityRef kind="contact" id={contactId} newTab />
      </span>
      {clear}
    </div>
  );
}

/**
 * Whether the classifier is answering at all, derived from the rows already
 * fetched rather than read from a lane the reader may not query.
 *
 * `/ai/health` is the obvious source and the wrong one: it is admin-only, and
 * the closed RBAC object set carries no AI-runtime entry, so opening it to reps
 * is a closed-set change plus a product decision. This is also the truer answer
 * for the reader in front of it — their own backlog, not a global lane that may
 * be healthy while their mail sits.
 */
function BacklogCallout({ stalled }: Readonly<{ stalled: number }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  if (stalled === 0) {
    // Pending but not yet at the ceiling is ordinary latency, and saying "your
    // mail is stuck" about it would cry wolf every time a thread arrives.
    return null;
  }
  return (
    <Callout
      tone="warning"
      kind="event"
      title={t("heldThreads.backlogStalledTitle")}
    >
      {plural("heldThreads.backlogStalled", stalled, {
        count: formatNumber(stalled, locale),
      })}
    </Callout>
  );
}
