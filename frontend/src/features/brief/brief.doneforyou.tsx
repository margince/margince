// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What Margince finished for the reader, as one section on Home, read from
// GET /home/done. The deals it changed come first, each change with what moved,
// when and why, and its Undo. Closed deals keep their receipts after leaving the open list.
//
// The first five deals show here and every one shows in the drawer of all.
// Both draw the same rows, so a sixth deal loses nothing a third one had.

import { type ComponentProps, useEffect, useId, useState } from "react";
import {
  BundleUndo,
  UndoSettlesFromHome,
} from "../../components/marginchanges";
import { AppLink } from "../../design-system/applink";
import { Button, Card, Checkbox, Modal } from "../../design-system/atoms";
import { Disclosure } from "../../design-system/disclosure";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { useJumpTo } from "../../design-system/jumpbar";
import { SurfaceState } from "../../design-system/surfacestate";
import { VoicePaper } from "../../design-system/voice";
import { stable } from "../../format/collate";
import { formatDateTime, formatNumber } from "../../format/format";
import { calendarDaysBetween } from "../../format/format.dates";
import { useLocale, usePlural, useT } from "../../i18n";
import {
  type HomeDone,
  type HomeDoneDeal,
  useHomeDone,
} from "../../lib/homedone";
import { useRememberedUndoRun } from "../../lib/undorun";
import {
  replaceDial,
  useAddressWriters,
  useUrlParams,
} from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { subjectHref } from "../../lib/worklistcopy";
import { ChangeRow, CLOSE_LOST } from "./brief.doneforyou.change";
import { DealCard, undoableBundle } from "./brief.doneforyou.deal";
import { DailyDone, DoneLines } from "./daily.done";
import { DONE_DEAL_PARAM } from "./daily.pages";
import { useSourceNames } from "./home.currency";

/** How many changed deals Home shows before "See all". */
export const DONE_PREVIEW_DEALS = 5;

export function DoneForYou({
  compact = false,
}: Readonly<{ compact?: boolean }>) {
  return (
    <UndoSettlesFromHome>
      <DoneSection compact={compact} />
    </UndoSettlesFromHome>
  );
}

// Keep undo bundles intact. The Deals page and history still include older changes.
function recentChanges(data: HomeDone, zone: string): HomeDone {
  const today = new Date(data.as_of);
  const recent = (stamp: string) =>
    calendarDaysBetween(new Date(stamp), today, zone) < 7;
  return {
    ...data,
    deals: data.deals.filter((row) => recent(row.latest_at)),
    other_deal_changes: data.other_deal_changes?.filter((row) =>
      recent(row.occurred_at),
    ),
  };
}

function DoneSection({ compact }: Readonly<{ compact: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const query = useHomeDone();
  const zone = useViewerZone();
  const data =
    compact && query.data ? recentChanges(query.data, zone) : query.data;
  const sources = useSourceNames(
    data?.sources_unavailable.map((entry) => entry.source) ?? [],
  );
  // The last Undo of many keeps the section up after it emptied the list.
  const lastRun = useRememberedUndoRun() !== null;
  const state = doneState(query.isError, query.isRefetchError, data);
  if (query.isPending || (state === "empty" && (compact || !lastRun)))
    return null;
  const content = state !== "empty" && (
    <SurfaceState
      state={state}
      emptyLabel=""
      loadingLabel={t("worklist.handled.loading")}
      detail={{
        onRetry: () => void query.refetch(),
        sources: state === "partial" ? sources : undefined,
        staleAsOf: formatDateTime(
          new Date(query.dataUpdatedAt).toISOString(),
          locale,
          zone,
        ),
      }}
    >
      {data &&
        (compact ? <DoneLines data={data} /> : <FullChanges data={data} />)}
    </SurfaceState>
  );
  return (
    <DailyDone>
      {content}
      {query.data &&
        query.data.deals_total > 0 &&
        (!compact || query.data.truncated) && <AllChanges data={query.data} />}
      {state === "empty" && <BundleUndo bundles={[]} remember label="" />}
    </DailyDone>
  );
}

function FullChanges({ data }: Readonly<{ data: HomeDone }>) {
  const [params] = useUrlParams();
  const { replaceDial } = useAddressWriters();
  const [selected] = useState(params.get(DONE_DEAL_PARAM));
  const target = useId();
  const jump = useJumpTo();
  useEffect(() => {
    if (!selected || params.get(DONE_DEAL_PARAM) !== selected) return;
    jump(target);
    replaceDial(DONE_DEAL_PARAM, undefined);
  }, [selected, params, jump, target, replaceDial]);
  const deal = data.deals.find((row) => row.deal_id === selected);
  const changes = data.other_deal_changes ?? [];
  const linked = changes.filter((row) => row.subject?.id === selected);
  const others = changes.filter((row) => row.subject?.id !== selected);
  const ordered = deal
    ? [deal, ...data.deals.filter((row) => row !== deal)]
    : data.deals;
  return (
    <div className="daily-change-cards" id={target} tabIndex={-1}>
      {linked.length > 0 && (
        <OtherDealChanges
          data={data}
          changes={linked}
          linked={deal ? "related" : "selected"}
        />
      )}
      {ordered.length > 0 && (
        <DealChangeList
          initialOpen={selected}
          deals={ordered.slice(0, DONE_PREVIEW_DEALS)}
          currency={data.base_currency}
          asOf={data.as_of}
        />
      )}
      <OtherDealChanges data={data} changes={others} />
    </div>
  );
}

// A refresh that failed keeps the rows it had, empty or not, and says so.
function doneState(
  failed: boolean,
  refreshFailed: boolean,
  data: HomeDone | undefined,
): "failed" | "stale" | "partial" | "empty" | "ready" {
  if (refreshFailed && data) return "stale";
  if (failed) return "failed";
  if (!data) return "ready";
  if (data.sources_unavailable.length > 0) return "partial";
  return data.deals.length === 0 && !data.other_deal_changes?.length
    ? "empty"
    : "ready";
}

function OtherDealChanges({
  data,
  changes,
  linked,
}: Readonly<{
  data: HomeDone;
  changes: NonNullable<HomeDone["other_deal_changes"]>;
  linked?: "related" | "selected";
}>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const t = useT();
  const rows = changes.map((receipt, index) => {
    const href = receipt.subject?.label && subjectHref(receipt);
    return (
      <Card as="article" key={receipt.id} className="brief-done-deal">
        {href ? (
          <AppLink
            className="brief-done-name"
            aria-current={(linked === "selected" && index === 0) || undefined}
            href={href}
          >
            {receipt.subject?.label}
          </AppLink>
        ) : (
          <p className="brief-done-name">
            {receipt.subject?.label || t("worklist.handled.hiddenRecord")}
          </p>
        )}
        <ol className="brief-done-changes">
          <ChangeRow receipt={receipt} asOf={data.as_of} />
        </ol>
      </Card>
    );
  });
  if (linked) return rows;
  const rest = rows.slice(2);
  const more = changes
    .slice(2)
    .every(
      (r) => r.kind === CLOSE_LOST && !r.review?.reversed && !r.undo?.reversed,
    )
    ? "brief.done.moreClosures"
    : "brief.done.moreDeals";
  return (
    <>
      {rows.slice(0, 2)}
      {rest.length > 0 && (
        <Disclosure
          summary={plural(more, rest.length, {
            count: formatNumber(rest.length, locale),
          })}
        >
          {rest}
        </Disclosure>
      )}
    </>
  );
}

/** The address dial that holds the drawer of all open, so Back reopens it. */
export const DONE_REVIEW_PARAM = "done_review";

/** The way into the drawer with the changed deals. */
function AllChanges({ data }: Readonly<{ data: HomeDone }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const triggerId = useId();
  const [params] = useUrlParams();
  const count = data.deals_total;
  return (
    <>
      <Button
        id={triggerId}
        variant="link"
        onClick={() => replaceDial(DONE_REVIEW_PARAM, "1")}
      >
        {data.truncated
          ? plural("brief.done.seeSome", data.deals.length, {
              count: formatNumber(data.deals.length, locale),
              total: formatNumber(count, locale),
            })
          : plural("brief.done.seeAll", count, {
              count: formatNumber(count, locale),
            })}
      </Button>
      {params.get(DONE_REVIEW_PARAM) === "1" && (
        <AllChangesDrawer data={data} triggerId={triggerId} />
      )}
    </>
  );
}

/**
 * The drawer with the changed deals, each ticked for the Undo at its foot. The
 * snapshot freezes when it opens: the deals, their count, the cut flag, the
 * currency and the time. The list drawn is the list the Undo sends. New changes
 * wait for the reader's own refresh, which replaces the whole snapshot.
 */
function AllChangesDrawer({
  data,
  triggerId,
}: Readonly<{ data: HomeDone; triggerId: string }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const titleId = useId();
  const [snap, setSnap] = useState(data);
  const [chosen, setChosen] = useState(() => undoableBundles(data.deals));
  // The deals the reader unticked. A deal shown later starts ticked.
  const [left, setLeft] = useState<ReadonlySet<string>>(new Set());
  const remembered = useRememberedUndoRun() !== null;
  const ticked = chosen.filter((bundle) => !left.has(bundle.deal_id));
  const offered = new Set(chosen.map((bundle) => bundle.deal_id));
  const tick = (dealId: string, on: boolean) =>
    setLeft((last) => {
      const next = new Set(last);
      if (on) next.delete(dealId);
      else next.add(dealId);
      return next;
    });
  const count = snap.deals_total;
  return (
    <Modal
      open
      intent="drawer"
      labelledBy={titleId}
      returnFocusTo={() => document.getElementById(triggerId)}
      onClose={() => replaceDial(DONE_REVIEW_PARAM, undefined)}
    >
      <VoicePaper>
        <DrawerHead>
          <Heading id={titleId} size="medium" as="h2" className="modal-title">
            {snap.truncated
              ? plural("brief.done.drawerSome", snap.deals.length, {
                  count: formatNumber(snap.deals.length, locale),
                  total: formatNumber(count, locale),
                })
              : plural("brief.done.drawerTitle", count, {
                  count: formatNumber(count, locale),
                })}
          </Heading>
        </DrawerHead>
        <DrawerBody>
          {changedSince(snap.deals, data.deals) && (
            <Button
              variant="link"
              onClick={() => {
                setChosen(undoableBundles(data.deals));
                setSnap(data);
              }}
            >
              {t("brief.done.showNew")}
            </Button>
          )}
          <DealChangeList
            deals={snap.deals}
            currency={snap.base_currency}
            asOf={snap.as_of}
            pick={(dealId) =>
              offered.has(dealId)
                ? { on: !left.has(dealId), onChange: (on) => tick(dealId, on) }
                : undefined
            }
          />
          {snap.truncated && (
            <p className="t-caption">{t("worklist.handled.truncated")}</p>
          )}
        </DrawerBody>
        {(chosen.length > 0 || remembered) && (
          <DrawerFoot className="brief-done-foot">
            {chosen.length > 1 && (
              <Checkbox
                label={t("bulk.selectAll")}
                checked={ticked.length === chosen.length}
                indeterminate={
                  ticked.length > 0 && ticked.length < chosen.length
                }
                onChange={(event) =>
                  setLeft(event.target.checked ? new Set() : offered)
                }
              />
            )}
            <BundleUndo
              bundles={ticked}
              remember
              label={plural("changes.undoDeals", ticked.length, {
                count: formatNumber(ticked.length, locale),
              })}
            />
          </DrawerFoot>
        )}
      </VoicePaper>
    </Modal>
  );
}

// Each deal's Undo names only the changes the list shows and the server still
// allows.
function undoableBundles(deals: readonly HomeDoneDeal[]): HomeDoneDeal[] {
  return deals.flatMap((deal) => undoableBundle(deal) ?? []);
}

/** The changed deals as previews, with one open at a time. */
function DealChangeList({
  initialOpen = null,
  deals,
  currency,
  asOf,
  pick,
}: Readonly<{
  initialOpen?: string | null;
  deals: readonly HomeDoneDeal[];
  currency: string;
  asOf: string;
  pick?: (dealId: string) => ComponentProps<typeof DealCard>["pick"];
}>) {
  const t = useT();
  const [openId, choose] = useState(initialOpen);
  return (
    <ul className="brief-done-deals" aria-label={t("brief.done.dealsLabel")}>
      {deals.map((deal) => (
        <DealCard
          key={deal.deal_id}
          deal={deal}
          currency={currency}
          current={initialOpen === deal.deal_id}
          open={openId === deal.deal_id}
          onOpen={(open) => choose(open ? deal.deal_id : null)}
          asOf={asOf}
          pick={pick?.(deal.deal_id)}
        />
      ))}
    </ul>
  );
}

// Whether the live list holds changes the frozen one does not, or lost some.
function changedSince(
  shown: readonly HomeDoneDeal[],
  live: readonly HomeDoneDeal[],
): boolean {
  const ids = (deals: readonly HomeDoneDeal[]) =>
    deals
      .flatMap((deal) => deal.receipts.map((receipt) => receipt.id))
      .sort(stable)
      .join(",");
  return ids(shown) !== ids(live);
}
