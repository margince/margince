import { type ComponentProps, useRef } from "react";
import { useSuggestionGhosts } from "../../components/dealsuggestion";
import { rosterOwnerNaming } from "../../components/entityref";
import { EmptyCreateLink } from "../../components/recordlist";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { Plus } from "../../design-system/icons";
import { TallyLine } from "../../design-system/listhead";
import type {
  BoardColumn,
  BoardDeal,
  PipelineBoard,
} from "../../design-system/pipelineboard";
import {
  LoadMoreButton,
  QueryGate,
  QueryStates,
} from "../../design-system/querystates";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { translate, translatePlural, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { CREATE_IN_STAGE_PARAM } from "../../lib/createpage";
import { probabilityReason } from "../../lib/dealprobability";
import {
  type DealFilters,
  ownerDialParams,
  type useStageTotals,
} from "../../lib/deals.queries";
import { useHomeDealRows } from "../../lib/homedeals";
import { useMemberAvatars, useMemberNames } from "../../lib/membernames";
import {
  inPositionOrder,
  type usePipelines,
} from "../../lib/pipelines.queries";
import { routeHash } from "../../lib/router";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import type { AdvanceInput, PendingAdvance } from "./deal360/confirmadvance";
import { ReopenModal } from "./deal360/reopenmodal";
import type { useAdvanceDeal } from "./dealadvance";
import { HomeNarrowNone, useBoardNarrow } from "./dealboard.homefilter";
import type { StageColumnRead, useStageColumns } from "./dealboard.queries";
import { useCompanyMarks } from "./dealcompanymarks";
import { DealPipelineBoard } from "./dealpipelineboard";
import type { Company, Deal, Pipeline, Stage } from "./deals";
import { boardDealCount, buildColumns } from "./deals.columns";

// Under a column's cards: its first read's wait or failure, then its "Load more".
// A failed later read keeps the cards and is named, with Retry once no page is left.
export function StageColumnFoot({ read }: Readonly<{ read: StageColumnRead }>) {
  const t = useT();
  return (
    <QueryStates query={read} pendingLabel={t("nav.deals")} pendingLines={3}>
      <ErrorLine
        error={read.loadMoreError}
        actions={
          !read.hasNextPage && (
            <Button variant="ghost" onClick={() => read.refetch()}>
              {t("common.retry")}
            </Button>
          )
        }
      />
      <LoadMoreButton query={read} />
    </QueryStates>
  );
}

// Stages whose first read has not answered with cards, so their count is unknown.
function uncountedStages(columns: ReadonlyMap<string, StageColumnRead>) {
  return new Set(
    [...columns].flatMap(([stageId, read]) =>
      read.isPending || read.isError ? [stageId] : [],
    ),
  );
}

// Every column read answered with no card. No column yet is a board still
// waiting on its pipeline, not an empty one.
export function boardIsEmpty(stageColumns: ReturnType<typeof useStageColumns>) {
  return (
    stageColumns.columns.size > 0 &&
    !stageColumns.isPending &&
    stageColumns.error === null &&
    stageColumns.deals.length === 0
  );
}

// The board's count beside the page's name, once its pipeline and figures are in.
// A sum of loaded cards that misses a column's deals says it counts the loaded.
export function BoardHeadCount({
  pipeline,
  stageColumns,
  stageTotalsQuery,
}: Readonly<{
  pipeline?: Pipeline;
  stageColumns: ReturnType<typeof useStageColumns>;
  stageTotalsQuery: ReturnType<typeof useStageTotals>;
}>) {
  const { locale } = useLocale();
  const totals = stageTotalsQuery.data;
  // isLoading, not isPending: a withheld report is a disabled query, pending for good.
  // An answered report counts every stage, so no column read is waited for.
  if (
    !pipeline ||
    stageTotalsQuery.isLoading ||
    (!totals && stageColumns.isPending)
  ) {
    return null;
  }
  const count = boardDealCount(
    pipeline.stages ?? [],
    totals,
    stageColumns.deals,
  );
  const loadedOnly =
    !totals &&
    [...stageColumns.columns.values()].some(
      (read) => read.hasNextPage || read.isError || read.loadMoreError !== null,
    );
  return loadedOnly ? (
    <TallyLine
      total={count}
      unit={translate(locale, "unit.deals")}
      more
      scope={pipeline.name}
    />
  ) : (
    translatePlural(locale, "deals.countInPipeline", count, {
      count: formatNumber(count, locale),
      pipeline: pipeline.name,
    })
  );
}

// The board surface's body, drawn only while the board is showing.
//
// Its own component because the choice it makes is two deep: a pipeline to
// draw in, then the board. Each column states its own wait and failure.
export function DealBoardBody({
  stageColumns,
  pipelinesQuery,
  effectivePipeline,
  dealFilters,
  stageTotalsQuery,
  companies,
  moveCard,
  requestAdvance,
  totalsWithheld,
}: Readonly<{
  stageColumns: ReturnType<typeof useStageColumns>;
  pipelinesQuery: ReturnType<typeof usePipelines>;
  effectivePipeline?: Pipeline;
  dealFilters: DealFilters;
  stageTotalsQuery: ReturnType<typeof useStageTotals>;
  // Why no stage total is coming, or undefined when one is. Decided by
  // totalsWithheldBecause where the query's own `enabled` reads it, so the
  // column's explanation and the query's absence cannot disagree.
  totalsWithheld?: MessageKey;
  companies: Company[];
  moveCard: ComponentProps<typeof PipelineBoard>["onMove"];
  requestAdvance: (dealId: string, stageId: string) => Promise<boolean>;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const viewerId = useViewerId();
  const readerZone = useViewerZone();
  const loadedDeals = stageColumns.deals;
  // A card is not where the figure changes, so its reason says no verb.
  const cardReason = (deal: Deal, stageName: string) =>
    probabilityReason(deal, {
      stageName,
      t,
      locale,
      viewerId,
      editable: false,
    });
  // Named by id, batched into one request for every card's owner at once.
  // An unowned deal contributes no id, so a board of them asks nothing.
  const ownerIds = loadedDeals.flatMap((deal) =>
    deal.owner_id ? [deal.owner_id] : [],
  );
  const ownerNames = useMemberNames(ownerIds);
  const ownerPhotos = useMemberAvatars(ownerIds);
  // Every company the cards name. The picker's capped page answers most of
  // them for free. The rest are resolved by id (useCompanyMarks), so no card
  // stands over a company the board failed to look up.
  //
  // Only the board asks. The table names its companies through the per-record
  // reference every other cross-record cell uses, and handing it this map too
  // would read each company twice.
  const companyMarks = useCompanyMarks(loadedDeals, companies);
  // Home's row for every open card, read in one request per hundred cards.
  const homeRead = useHomeDealRows(
    loadedDeals
      .filter((deal) => deal.status === "open" && !deal.archived_at)
      .map((deal) => deal.id),
  );
  const suggestionGhosts = useSuggestionGhosts(
    effectivePipeline?.id,
    ownerDialParams(dealFilters.filters),
  );
  const homeRows = homeRead.rows;
  // The cuts by Home's row narrow the cards drawn. The server's stage totals
  // count every deal, so they stand aside while a cut is on.
  const board = useBoardNarrow(loadedDeals, homeRows);
  const totals = board.narrowed
    ? new Map()
    : (stageTotalsQuery.data ?? new Map());
  const totalsWords = board.narrowed
    ? t("deals.totalsNoHomeFilter")
    : totalsWithheld && t(totalsWithheld);
  const openStages = new Set(
    (effectivePipeline?.stages ?? [])
      .filter((stage) => stage.semantic === "open")
      .map((stage) => stage.id),
  );
  const columnExtras = (column: BoardColumn) => {
    const read = stageColumns.columns.get(column.stage);
    // A deal is born open, so only an open stage that answered empty offers one.
    const offersCreate =
      read?.isPending === false &&
      !read.isError &&
      column.deals.length === 0 &&
      openStages.has(column.stage);
    return (
      <>
        {read && <StageColumnFoot read={read} />}
        {suggestionGhosts(column)}
        {offersCreate && (
          <EmptyCreateLink
            screen="deals"
            requires={{ object: "deal", action: "create" }}
            className="board-add"
            asks={{ [CREATE_IN_STAGE_PARAM]: column.stage }}
            label={
              <>
                <Plus strokeWidth={1.5} aria-hidden="true" />
                {t("create.deal")}
              </>
            }
          />
        )}
      </>
    );
  };
  return (
    <QueryGate query={pipelinesQuery} pendingLabel={t("nav.deals")}>
      {() =>
        effectivePipeline ? (
          <>
            {homeRead.failed.size > 0 && (
              <ErrorLine
                actions={
                  <Button variant="ghost" onClick={homeRead.retry}>
                    {t("common.retry")}
                  </Button>
                }
              >
                {t("deals.homeRowsFailed")}
              </ErrorLine>
            )}
            <HomeNarrowNone board={board} />
            <DealPipelineBoard
              cardHref={(deal) => routeHash({ screen: "deals", id: deal.id })}
              zone={readerZone}
              columns={buildColumns(
                effectivePipeline.stages ?? [],
                board.shown,
                totals,
                companyMarks,
                totalsWords || undefined,
                rosterOwnerNaming(ownerNames),
                uncountedStages(stageColumns.columns),
                ownerPhotos,
                cardReason,
              )}
              // The stage totals follow the stalled dial, so the band says whose
              // money it now sums.
              valueLabel={
                dealFilters.filters.stalled === "true"
                  ? t("board.needsAttention")
                  : undefined
              }
              onMove={moveCard}
              columnExtras={columnExtras}
              homeRows={homeRows}
              menu={{
                deals: loadedDeals,
                stages: inPositionOrder(effectivePipeline.stages ?? []),
                onAdvance: requestAdvance,
                reading: stageColumns.reading,
              }}
            />
          </>
        ) : null
      }
    </QueryGate>
  );
}

// The Reopen question a closed card dropped on an open column asks. It closes
// once the write settles; a refusal is named on the board behind it.
export function BoardReopenModal({
  asked,
  onClose,
  openStages,
  advance,
}: Readonly<{
  asked: PendingAdvance | null;
  onClose: () => void;
  openStages: readonly Stage[];
  advance: ReturnType<typeof useAdvanceDeal>;
}>) {
  return (
    <ReopenModal
      open={asked !== null}
      onClose={onClose}
      openStages={openStages}
      proposedStageId={asked?.toStage.id}
      pending={advance.isPending}
      onConfirm={(toStage) => {
        if (asked) {
          advance.mutate(
            { ...asked, toStage, reopens: true },
            { onSettled: onClose },
          );
        }
      }}
    />
  );
}

// What the board asks of the screen when a card moves. A carried card requests
// an advance, which may raise the confirm or Reopen question first.
export function useBoardInteractions({
  stages,
  loadedDeals,
  advance,
  setPending,
  setReopening,
}: Readonly<{
  stages: Stage[];
  loadedDeals: Deal[];
  advance: ReturnType<typeof useAdvanceDeal>;
  setPending: (pending: PendingAdvance | null) => void;
  // A closed deal dropped on an open column, asked about before it reopens.
  setReopening: (reopening: PendingAdvance) => void;
}>) {
  const toast = useToast();
  const t = useT();
  // Answers the last request once it settles: saved, or refused or put away.
  const landing = useRef<((landed: boolean) => void) | null>(null);
  const settle = (landed: boolean) => {
    landing.current?.(landed);
    landing.current = null;
  };

  const requestAdvance = (dealId: string, stageId: string) => {
    settle(false);
    const toStage = stages.find((stage) => stage.id === stageId);
    // The version the reader saw. The cards and this lookup read the one deal
    // array this render was handed. So the precondition names the row as drawn
    // on the board, not as it has become since: the claim optimistic
    // concurrency makes. Text dropped on a column names no card here.
    const drawn = loadedDeals.find((deal) => deal.id === dealId);
    if (!toStage || !drawn || drawn.stage_id === stageId) {
      return Promise.resolve(false);
    }
    const version = drawn.version;
    if (drawn.status !== "open") {
      // Leaving Won or Lost clears how the deal closed, so it is the record
      // page's Reopen question. A closed deal never moves to the other close.
      if (toStage.semantic === "open") {
        setReopening({ dealId, version, toStage });
      } else {
        toast.show(t("deal.closedTakesNoStage"), { tone: "warning" });
      }
      return Promise.resolve(false);
    }
    if (toStage.semantic === "open" && !toStage.asks_for_billing) {
      const fromStage = stages.find((stage) => stage.id === drawn.stage_id);
      return advance.mutateAsync({ dealId, version, toStage, fromStage }).then(
        () => true,
        () => false,
      );
    }
    // Terminal-stage advance is a 🟡 confirm (AC-deal-6).
    setPending({ dealId, version, toStage });
    return new Promise<boolean>((resolve) => {
      landing.current = resolve;
    });
  };
  const confirmPending = (input: AdvanceInput) =>
    advance.mutateAsync(input).then((deal) => {
      settle(true);
      return deal;
    });
  const dismissPending = () => {
    setPending(null);
    settle(false);
  };

  // A card carried to a column asks for the same advance the card's menu does.
  const moveCard = (deal: BoardDeal, column: BoardColumn) =>
    requestAdvance(deal.id, column.stage);

  return {
    moveCard,
    requestAdvance,
    confirmPending,
    dismissPending,
  };
}
