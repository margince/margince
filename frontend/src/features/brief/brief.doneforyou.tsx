// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What Margince finished for the reader, as the Overnight section on Home, read
// from GET /home/done: one sentence naming the changes and the way into the
// drawer of every changed deal, each with what moved, when and why, and its Undo.

import {
  type ComponentProps,
  type ReactNode,
  type RefObject,
  useId,
  useRef,
  useState,
} from "react";
import {
  BundleUndo,
  UndoSettlesFromHome,
} from "../../components/marginchanges";
import { AppLink } from "../../design-system/applink";
import { Button, Checkbox, Modal } from "../../design-system/atoms";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { SheetSection } from "../../design-system/sheetsection";
import { SheetStory } from "../../design-system/sheetstory";
import { SurfaceState } from "../../design-system/surfacestate";
import { stable } from "../../format/collate";
import { formatDateTime, formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCan } from "../../lib/capability";
import {
  type HomeDone,
  type HomeDoneDeal,
  useHomeDone,
} from "../../lib/homedone";
import { useRememberedUndoRun } from "../../lib/undorun";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { worklistHistoryHref } from "../../lib/worklistrouting";
import { DealCard, undoableBundle } from "./brief.doneforyou.deal";
import { doneSentence } from "./brief.doneforyou.sentence";
import "./brief.feed.css";
import { useSourceNames } from "./home.currency";

export function DoneForYou() {
  return useOvernightSection();
}

/** The Overnight section of Home, or null while Margince changed nothing. */
export function useOvernightSection(): ReactNode {
  // What Margince changed is deal history, so a role without deal read asks nothing.
  const readsDeals = useCan("deal", "read");
  const query = useHomeDone(readsDeals);
  // The last Undo of many keeps the section up after it emptied the list.
  const lastRun = useRememberedUndoRun() !== null;
  const state = doneState(query.isError, query.isRefetchError, query.data);
  if (!readsDeals || query.isPending || (state === "empty" && !lastRun)) {
    return null;
  }
  return (
    <UndoSettlesFromHome>
      <DoneSection query={query} state={state} lastRun={lastRun} />
    </UndoSettlesFromHome>
  );
}

function DoneSection({
  query,
  state,
  lastRun,
}: Readonly<{
  query: ReturnType<typeof useHomeDone>;
  state: ReturnType<typeof doneState>;
  lastRun: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const openerRef = useRef("");
  const sentenceId = useId();
  const data = query.data;
  const sources = useSourceNames(
    data?.sources_unavailable.map((entry) => entry.source) ?? [],
  );
  const zone = useViewerZone();
  const changed = data?.deals_total ?? 0;
  return (
    <SheetSection
      title={t("brief.done.title")}
      action={
        <AppLink className="quiet-link" href={worklistHistoryHref()}>
          {t("brief.done.history")}
        </AppLink>
      }
    >
      {state !== "empty" && (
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
          {data && (
            <DoneSummary
              data={data}
              openerRef={openerRef}
              id={sentenceId}
              all={
                changed > 0 ? (
                  <AllChanges data={data} openerRef={openerRef} />
                ) : undefined
              }
            />
          )}
        </SurfaceState>
      )}
      {state === "empty" && lastRun && (
        <BundleUndo bundles={[]} remember label="" />
      )}
    </SheetSection>
  );
}

/**
 * The night as a brief: what Margince did as its kicker, the sentence naming
 * the changes as its headline, which opens the change list (or the history
 * when no deal holds a change), and the way to every changed deal under it.
 */
function DoneSummary({
  data,
  openerRef,
  id,
  all,
}: Readonly<{
  data: HomeDone;
  openerRef: RefObject<string>;
  id: string;
  all?: ReactNode;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const sentence = doneSentence(data, { t, plural, locale });
  if (!sentence) return null;
  return (
    <SheetStory
      size="brief"
      kicker={t("brief.done.sub")}
      headline={
        data.deals_total > 0 ? (
          <button
            id={id}
            type="button"
            onClick={() => {
              openerRef.current = id;
              replaceDial(DONE_REVIEW_PARAM, "1");
            }}
          >
            {sentence}
          </button>
        ) : (
          <AppLink href={worklistHistoryHref()}>{sentence}</AppLink>
        )
      }
      action={all}
    />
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
  return data.deals.length === 0 && data.maintenance.count === 0
    ? "empty"
    : "ready";
}

/** The address dial that holds the drawer of all open, so Back reopens it. */
export const DONE_REVIEW_PARAM = "done_review";

/** The way into the drawer with the changed deals. */
function AllChanges({
  data,
  openerRef,
}: Readonly<{ data: HomeDone; openerRef: RefObject<string> }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const triggerId = useId();
  const [params] = useUrlParams();
  const count = data.deals_total;
  return (
    <>
      <button
        id={triggerId}
        type="button"
        className="quiet-link brief-done-all"
        onClick={() => {
          openerRef.current = triggerId;
          replaceDial(DONE_REVIEW_PARAM, "1");
        }}
      >
        {data.truncated
          ? plural("brief.done.seeSome", data.deals.length, {
              count: formatNumber(data.deals.length, locale),
              total: formatNumber(count, locale),
            })
          : plural("brief.done.seeAll", count, {
              count: formatNumber(count, locale),
            })}
      </button>
      {params.get(DONE_REVIEW_PARAM) === "1" && (
        <AllChangesDrawer
          data={data}
          openerRef={openerRef}
          fallbackId={triggerId}
        />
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
  openerRef,
  fallbackId,
}: Readonly<{
  data: HomeDone;
  openerRef: RefObject<string>;
  fallbackId: string;
}>) {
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
      returnFocusTo={() =>
        document.getElementById(openerRef.current || fallbackId)
      }
      onClose={() => replaceDial(DONE_REVIEW_PARAM, undefined)}
    >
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
              indeterminate={ticked.length > 0 && ticked.length < chosen.length}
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
  deals,
  currency,
  asOf,
  pick,
}: Readonly<{
  deals: readonly HomeDoneDeal[];
  currency: string;
  asOf: string;
  pick?: (dealId: string) => ComponentProps<typeof DealCard>["pick"];
}>) {
  const t = useT();
  const [openId, choose] = useState<string | null>(null);
  return (
    <ul className="brief-done-deals" aria-label={t("brief.done.dealsLabel")}>
      {deals.map((deal) => (
        <DealCard
          key={deal.deal_id}
          deal={deal}
          currency={currency}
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
