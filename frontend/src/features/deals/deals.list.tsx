import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api } from "../../api/client";
import { BULK_MAX_ITEMS } from "../../components/bulkchangeapi";
import { useObjectCustomFields } from "../../components/customfields.form";
import { usePartnerOptions } from "../../components/dealpartnerfields";
import {
  type ListQuery,
  type ListState,
  ListTable,
  useTagChips,
} from "../../components/listquery";
import { useOwnerChips } from "../../components/ownerdials";
import {
  EmptyCreateLink,
  mineEmptyLine,
  ownerColumnUnlessOneOwner,
  recordListOrder,
} from "../../components/recordlist";
import { RefusedFiltersNote } from "../../components/refusedfiltersnote";
import {
  SavedViewsFailure,
  SaveViewAction,
  useSavedViewTabs,
} from "../../components/savedviews";
import { ErrorLine } from "../../design-system/errorline";
import { useRowSelection } from "../../design-system/listselection";
import { useLocale, useT } from "../../i18n";
import { useAcquisitionSources } from "../../lib/acquisitionsources.queries";
import { useCan } from "../../lib/capability";
import { maskRefusedDialOf } from "../../lib/dealranges";
import {
  totalsRefusedBecause,
  totalsWithheldBecause,
} from "../../lib/deals.queries";
import { useHealthScope } from "../../lib/healthscope";
import { useListPageName } from "../../lib/listpagename";
import { usePipelines } from "../../lib/pipelines.queries";
import { unwrap } from "../../lib/problem";
import { useReReadMeWhen } from "../../lib/refusedfilters";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import {
  LegalReviewQueueLink,
  useLegalReviewQueueOffered,
} from "../privacy/legalreviews";
import {
  type ClosedDeal,
  CloseReviewOffer,
  closedDealOf,
} from "./deal360/closereviewoffer";
import {
  advanceErrorBehind,
  ConfirmAdvanceModal,
  type PendingAdvance,
} from "./deal360/confirmadvance";
import { useAdvanceDeal } from "./dealadvance";
import {
  narrows,
  useHomeCutFilters,
  useHomeNarrow,
} from "./dealboard.homefilter";
import type { StageColumnRead } from "./dealboard.queries";
import type { Deal, Stage } from "./deals";
import {
  BoardHeadCount,
  BoardReopenModal,
  boardIsEmpty,
  DealBoardBody,
  useBoardInteractions,
} from "./deals.board";
import { dealColumns } from "./deals.columns";
import { DealCreateAction, useCreateRefusal } from "./deals.createaction";
import {
  DEAL_FILTER_GROUPS,
  DEAL_QUICK_FILTERS,
  dealRowSelection,
  dealViewDials,
  dealViews,
  railDealView,
  savableDealQuery,
  useDealChips,
  useDealScreenDials,
} from "./deals.listtools";
import { useSurfaceReads } from "./deals.surfacereads";

// The board names its cards' companies from this page, and a reader without
// company.read is refused it.
function useBoardCompanies() {
  const readsCompanies = useCan("company", "read");
  const readerScope = useHealthScope();
  return useQuery({
    queryKey: ["companies", readerScope ?? ""],
    enabled: readsCompanies && readerScope !== undefined,
    queryFn: async () => {
      return unwrap(
        await api.GET("/companies", {
          params: { query: { limit: 50 } },
        }),
      );
    },
  });
}

export function DealsScreen({
  startCreating = false,
}: Readonly<{ startCreating?: boolean }>) {
  const t = useT();
  const pageName = useListPageName("deals");
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  const pipelinesQuery = usePipelines();
  const ownerChips = useOwnerChips();
  const viewerId = useViewerId();
  const savedViews = useSavedViewTabs("deals");
  const {
    query,
    setQuery,
    baseCurrency,
    withheld,
    setPipelineId,
    effectivePipeline,
    dealFilters,
    view,
    setView,
    refusedDials,
  } = useDealScreenDials({ pipelines: pipelinesQuery.data });
  const cf = useObjectCustomFields("deal", "create", {
    pipelineId: effectivePipeline?.id,
  });
  const stages = effectivePipeline?.stages ?? [];
  const companiesQuery = useBoardCompanies();

  const partnerOptions = usePartnerOptions(companiesQuery.data?.data ?? []);
  // The channel catalog for the filter chip. Shared cache with the edit form's
  // own read, so opening one after the other costs a single request.
  const acquisitionSources = useAcquisitionSources().data;
  const { dealChips, rangeChips, surfaceChips, nameRefusal } = useDealChips({
    stages,
    query,
    withheld,
    baseCurrency,
    partnerOptions,
    acquisitionSources,
  });
  // A refused dial the list can name is named, and no wider list is asked for.
  const roleRefusal = nameRefusal(refusedDials);
  // A link to a stage this pipeline does not hold matches no deal. It is named
  // like a refused dial, and no chip shows the id.
  const staleStage = isStaleStage(stages, query.filters.stage_id);
  const { stageColumns, stageTotalsQuery, readError, tableRead } =
    useSurfaceReads(
      dealFilters,
      stages,
      view,
      Boolean(roleRefusal) || staleStage,
      pipelinesQuery,
      query.perPage,
    );
  // A dial the role's mask refused, which a current snapshot would have
  // withheld. Reading /me again withholds it and the list reloads without it.
  const maskRefused = maskRefusedDialOf(readError);
  useReReadMeWhen(Boolean(maskRefused));
  const refusal = nameRefusal([...refusedDials, maskRefused]);
  // The same answer the query keys its `enabled` on, so the column explains the
  // absence by the rule that caused it.
  const totalsWithheld =
    totalsWithheldBecause(dealFilters) ??
    totalsRefusedBecause(stageTotalsQuery.data);
  const homeNarrow = useHomeNarrow().narrow;
  const homeCuts = useHomeCutFilters(t, view === "board");
  const [pending, setPending] = useState<PendingAdvance | null>(null);
  // The deal that just closed, while the review is on offer for it. Separate
  // from `pending`, which is the question before the close; this is the offer
  // after one landed, and the close dialog is already gone by then.
  const [closed, setClosed] = useState<ClosedDeal | null>(null);
  const [reopening, setReopening] = useState<PendingAdvance | null>(null);

  const advance = useAdvanceDeal();

  const stageLabels = pipelinesQuery.isPending
    ? undefined
    : new Map(stages.map((stage) => [stage.id, stage]));
  // Cleared after any bulk run except for the rows that refused, since every
  // other row's version has moved.
  const chosen = useRowSelection({
    rows: tableRead.held,
    keyOf: (deal) => deal.id,
    limit: BULK_MAX_ITEMS,
  });

  const dealsListState: ListState<Deal> = {
    query,
    setQuery,
    ...tableRead,
  };

  // Open-stage targets only: a deal is born open (INV-CLOSE-PAST twin rule);
  // won/lost are reached through the confirmed advance, never at create.
  const openStages = stages.filter((stage) => stage.semantic === "open");

  const { moveCard, requestAdvance, confirmPending, dismissPending } =
    useBoardInteractions({
      stages,
      loadedDeals: stageColumns.deals,
      advance,
      setPending,
      setReopening: (asked) => {
        advance.reset();
        setReopening(asked);
      },
    });

  // Shared between the board and the table surface: whichever view is
  // showing, the action lives in the surface's own header, not a wrap sibling.
  const createRefusal = useCreateRefusal(openStages.length > 0);
  const createAction = openStages.length > 0 && (
    <DealCreateAction
      pipeline={effectivePipeline}
      cf={cf}
      openStages={openStages}
      partnerOptions={partnerOptions}
      startOpen={startCreating}
      refusalId={createRefusal?.id}
    />
  );

  const pipelineId = effectivePipeline?.id ?? "";
  // The board/table switch and the pipeline picker are shared, so the reader
  // sees the same dials either way.
  const { layout, lead } = dealViewDials({
    view,
    setView,
    pipelines: pipelinesQuery.data ?? [],
    pipelineId,
    setPipelineId,
    setQuery,
    t,
  });
  // Saving is not shared. A view holds a sort as well as its filters. The
  // board offers no way to see or change one: its order is the pipeline's
  // stage order. Saving from there would pin an ordering the reader never
  // chose into a view they will restore on the table.
  const saveView = view === "table" && (
    <SaveViewAction
      resource="deals"
      state={{ query: savableDealQuery(dealsListState.query, pipelineId) }}
    />
  );
  const held = Boolean(refusal) || staleStage;
  const listState = shownListState({
    dealsListState,
    held,
    staleStage,
    boardColumns: view === "board" ? stageColumns.columns : undefined,
  });
  const tagChips = useTagChips();
  const legalQueue = useLegalReviewQueueOffered();
  const rowSelection = dealRowSelection({
    view,
    chosen,
    stages,
    t,
  });

  // The board is the surface's body, so the dials that narrow it stay in view.
  // Each column pages itself, so `bodyOwnsPaging` withholds the grid's pager.
  const boardBody = boardBodyOf(view, held, () => (
    <DealBoardBody
      stageColumns={stageColumns}
      pipelinesQuery={pipelinesQuery}
      effectivePipeline={effectivePipeline}
      dealFilters={dealFilters}
      stageTotalsQuery={stageTotalsQuery}
      totalsWithheld={totalsWithheld}
      companies={companiesQuery.data?.data ?? []}
      moveCard={moveCard}
      requestAdvance={requestAdvance}
    />
  ));

  return (
    <div className="wrap">
      <ListTable
        customFieldsKind="deal"
        title={pageName}
        state={listState}
        unit="deals.unit"
        order={recordListOrder(t)}
        columns={dealColumns(
          t,
          locale,
          readerZone,
          stageLabels,
          ownerColumnUnlessOneOwner<Deal>(t, listState, viewerId),
        )}
        rowKey={(deal) => deal.id}
        rowRoute={(deal) => ({ screen: "deals", id: deal.id })}
        refusal={createRefusal}
        action={createAction}
        more={legalQueue && <LegalReviewQueueLink />}
        searchHint="deals.searchHint"
        layout={layout}
        lead={lead}
        saveView={saveView}
        notice={<SavedViewsFailure resource="deals" />}
        body={boardBody}
        bodyOwnsPaging={boardBody !== undefined}
        bodyEmpty={held || boardIsEmpty(stageColumns)}
        countScope={effectivePipeline?.name}
        bodyCount={
          boardBody &&
          !narrows(homeNarrow) && (
            <BoardHeadCount
              pipeline={effectivePipeline}
              stageColumns={stageColumns}
              stageTotalsQuery={stageTotalsQuery}
            />
          )
        }
        // The pipeline picker is screen state, not a filter, so switching it
        // changes every row without touching `filters`. Naming it here is
        // what puts the reader back on page 1.
        scopeKey={effectivePipeline?.id ?? ""}
        dataChips={[...ownerChips, ...dealChips, ...tagChips, ...rangeChips]}
        dataViews={savedViews.map((view) => railDealView(view, pipelineId))}
        selection={rowSelection}
        chips={surfaceChips}
        quickFilters={DEAL_QUICK_FILTERS}
        filterGroups={DEAL_FILTER_GROUPS}
        filterDrawer={{ pinned: ["owner"], own: homeCuts }}
        views={dealViews(viewerId)}
        {...dealsEmptyWords({
          t,
          refusal,
          staleStage,
          dealsListState,
          viewerId,
          creates: openStages.length > 0,
        })}
      />
      <ErrorLine error={advanceErrorBehind(advance.error, pending !== null)} />
      <BoardReopenModal
        asked={reopening}
        onClose={() => setReopening(null)}
        openStages={openStages}
        advance={advance}
      />
      <ConfirmAdvanceModal
        pending={pending}
        onClose={dismissPending}
        onConfirm={confirmPending}
        onClosed={(deal, reason) => setClosed(closedDealOf(deal, reason))}
      />
      {/* Offered the moment a deal closes, from the list as from the record
          page: the reader who just said why is the one who can answer the
          rest. */}
      <CloseReviewOffer closed={closed} onDismiss={() => setClosed(null)} />
    </div>
  );
}

// A held board is an empty body, so its sentence stands without table heads.
function boardBodyOf(
  view: "board" | "table",
  held: boolean,
  board: () => ReactNode,
): ReactNode | undefined {
  if (view !== "board") return undefined;
  return held ? "" : board();
}

function isStaleStage(stages: readonly Stage[], stageId: string | undefined) {
  return (
    stages.length > 0 &&
    Boolean(stageId) &&
    !stages.some((stage) => stage.id === stageId)
  );
}

function withoutStage(query: ListQuery): ListQuery {
  const { stage_id: _stale, ...filters } = query.filters;
  return { ...query, filters };
}

// The state the surface draws. A dial the list will not apply empties it. A
// board whose every column failed its first read says so once, not per column.
function shownListState({
  dealsListState,
  held,
  staleStage,
  boardColumns,
}: Readonly<{
  dealsListState: ListState<Deal>;
  held: boolean;
  staleStage: boolean;
  boardColumns?: ReadonlyMap<string, StageColumnRead>;
}>): ListState<Deal> {
  if (held) {
    return {
      ...dealsListState,
      query: staleStage
        ? withoutStage(dealsListState.query)
        : dealsListState.query,
      rows: [],
      held: [],
      jumped: undefined,
      isPending: false,
      isError: false,
      hasMore: false,
      total: undefined,
    };
  }
  const columns = [...(boardColumns?.values() ?? [])];
  const first = columns[0];
  if (
    first === undefined ||
    !columns.every((read) => read.isError && read.deals.length === 0)
  ) {
    return dealsListState;
  }
  return {
    ...dealsListState,
    isError: true,
    error: first.error,
    refetch: () => {
      for (const read of columns) read.refetch();
    },
  };
}

// What the empty list says: the dial it may not apply, or the Mine view's line
// and the create verb.
function dealsEmptyWords({
  t,
  refusal,
  staleStage,
  dealsListState,
  viewerId,
  creates,
}: Readonly<{
  t: ReturnType<typeof useT>;
  refusal: ReturnType<ReturnType<typeof useDealChips>["nameRefusal"]>;
  staleStage: boolean;
  dealsListState: ListState<Deal>;
  viewerId: string | undefined;
  creates: boolean;
}>): Readonly<{
  emptyLine?: ReactNode;
  emptyNote?: ReactNode;
  emptyAction?: ReactNode;
}> {
  if (staleStage) {
    return {
      emptyLine: (
        <RefusedFiltersNote
          message={t("deals.stageFilterStale")}
          dials={["stage_id"]}
          names={t("deals.stage")}
        />
      ),
    };
  }
  if (refusal) {
    return {
      emptyNote: (
        <RefusedFiltersNote
          message={t("deals.filterRefused", { dial: refusal.names })}
          dials={refusal.dials}
          names={refusal.names}
        />
      ),
    };
  }
  return {
    emptyLine: mineEmptyLine({
      t,
      state: dealsListState,
      viewerId,
      unit: "unit.deals",
    }),
    emptyAction: creates && (
      <EmptyCreateLink
        screen="deals"
        requires={{ object: "deal", action: "create" }}
        label={t("create.deal")}
      />
    ),
  };
}
