import {
  type Dispatch,
  type ReactNode,
  type SetStateAction,
  useMemo,
} from "react";
import { searchCompanies } from "../../components/filterreference";
import {
  type FilterGroup,
  type FilterSpec,
  isNarrowed,
  type ListQuery,
  listPageOf,
  listQueryFromParams,
  mergeScreenDials,
  paramsFromListQuery,
  type QuickFilterSpec,
  type SavedViewTab,
  type ViewSpec,
  withListPage,
  withoutScreenDials,
} from "../../components/listquery";
import { standardViews } from "../../components/recordlist";
import { SegmentedControl } from "../../design-system/atoms";
import { Columns3, Table2 } from "../../design-system/icons";
import type { RowSelection } from "../../design-system/listselection";
import type { ListChip } from "../../design-system/listsurface";
import type { ListSelection } from "../../design-system/listtable";
import { type Translator, useLocale, useT } from "../../i18n";
import type { AcquisitionSource } from "../../lib/acquisitionsources.queries";
import { useCan } from "../../lib/capability";
import {
  BEFORE_TODAY,
  CLOSE_DAY_DIAL,
  roleRefusedDealDials,
  THIS_MONTH,
  VALUE_DIAL,
  WIN_PROBABILITY_DIAL,
  withheldDealDials,
  withoutWithheldDials,
} from "../../lib/dealranges";
import {
  DEAL_SCREEN_DIALS,
  PIPELINE_PARAM,
  VIEW_PARAM,
} from "../../lib/deals.queries";
import { useLeadingCurrencies } from "../../lib/leadingcurrencies";
import { defaultPipelineOf } from "../../lib/pipelines.queries";
import { heldRefusedDials } from "../../lib/refusedfilters";
import { useMe } from "../../lib/session";
import { useInstallationSettings } from "../../lib/uploadlimit";
import { currentParams, replaceDial, useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { usePhoneViewport } from "../../lib/viewport";
import { dealSurfaceChips } from "./deal360/dealfilterchips";
import { DealBulkBar } from "./dealbulk";
import { admittedDealFilters, useAppliedCompanyName } from "./dealdials";
import type { Deal, Pipeline, Stage } from "./deals";
import { DEAL_LIST_OPENING, dealFiltersOf } from "./deals.opening";
import { PipelinePicker } from "./deals.pipelinepicker";
import { dealRangeChips } from "./deals.rangefilters";
import { useLinkTypes } from "./recordlinks.queries";

// Bespoke selects for the filters whose option labels are runtime strings
// (pipeline/stage/company names). A chip's option label is a MessageKey, so
// these three cannot go through ListTable's chips. Each writes into the
// ListQuery.filters bag the table's chips read. It deletes the key on a blank
// choice, so the two stay in one coherent query state.
function setOrClearFilter(
  setQuery: Dispatch<SetStateAction<ListQuery>>,
  key: string,
  value: string,
) {
  setQuery((q) => {
    const next = { ...q.filters };
    if (value) {
      next[key] = value;
    } else {
      delete next[key];
    }
    return { ...q, filters: next };
  });
}

// The stage and company filters. The stage list is loaded whole already (a
// pipeline has few stages), so it stays a fixed chip. The company filter
// searches rather than listing (see searchCompanies in filterreference.ts).
// Both are still filters, so they read as the same chip as every other one
// instead of as a native select sitting among them.
export function dealFilterChips(
  stages: Stage[],
  t: ReturnType<typeof useT>,
  companyName: string | undefined,
): ListChip[] {
  return [
    {
      key: "stage_id",
      label: t("deals.stage"),
      allLabel: t("deals.filterStageAll"),
      options: stages.map((stage) => ({ value: stage.id, label: stage.name })),
    },
    {
      key: "company_id",
      label: t("create.relatedCompany"),
      allLabel: t("deals.filterCompanyAll"),
      options: [],
      search: searchCompanies,
      appliedName: companyName,
    },
  ];
}

// The deal list's Filters step, a filter of each kind at a glance. The groups
// are the deal's place in the pipeline, who works it, its account and source.
export const DEAL_FILTER_GROUPS: readonly FilterGroup[] = [
  {
    label: "deals.filterGroupPipeline",
    keys: [
      "stage_id",
      CLOSE_DAY_DIAL,
      VALUE_DIAL,
      WIN_PROBABILITY_DIAL,
      "status",
      "stalled",
      "currency",
      "commercial_motion",
      "priority",
    ],
  },
  { label: "deals.filterGroupOwnership", keys: ["owner", "owner_team"] },
  {
    label: "deals.filterGroupAccount",
    keys: ["company_id", "country", "tag_id"],
  },
  {
    label: "deals.filterGroupOrigin",
    keys: [
      "acquisition_source",
      "partner_company_id",
      "partner_sourced",
      "link_type",
    ],
  },
];

/**
 * The deal list's one-press narrowings, each a shortcut into its own dials. An
 * overdue deal is an open one whose expected close has passed: a won or lost
 * deal's close day is the day it closed.
 */
export const DEAL_QUICK_FILTERS: readonly QuickFilterSpec[] = [
  {
    label: "deals.quickClosingThisMonth",
    filters: { [CLOSE_DAY_DIAL]: THIS_MONTH },
  },
  {
    label: "deals.quickOverdue",
    filters: { status: "open", [CLOSE_DAY_DIAL]: BEFORE_TODAY },
  },
  { label: "deals.filterStalled", filters: { stalled: "true" } },
];

/**
 * The Deals screen's view tabs: All and Mine. Stalled is a quick filter, so a
 * link that carries `stalled=true` lands with it pressed.
 */
export function dealViews(viewerId: string | undefined): readonly ViewSpec[] {
  return standardViews(viewerId, { sort: "" });
}

// One pipeline is no choice, so it gets no picker. Two or more lead the
// toolbar as a button naming the pipeline the board is drawn for.
export function dealViewDials({
  view,
  setView,
  pipelines,
  pipelineId,
  setPipelineId,
  setQuery,
  t,
}: Readonly<{
  view: "board" | "table";
  setView: (v: "board" | "table") => void;
  pipelines: Pipeline[];
  pipelineId: string;
  setPipelineId: (id: string) => void;
  setQuery: Dispatch<SetStateAction<ListQuery>>;
  t: Translator;
}>): { layout: ReactNode; lead?: ReactNode } {
  const layout = (
    <SegmentedControl
      options={["board", "table"] as const}
      value={view}
      onChange={setView}
      labels={{
        board: t("deals.viewBoard"),
        table: t("deals.viewTable"),
      }}
      icons={{
        board: <Columns3 strokeWidth={1.5} aria-hidden="true" />,
        table: <Table2 strokeWidth={1.5} aria-hidden="true" />,
      }}
    />
  );
  if (pipelines.length < 2) {
    return { layout };
  }
  const pick = (next: string) => {
    // A stage belongs to one pipeline, so switching pipeline strands any
    // stage_id filter, which would then match no deal at all.
    setPipelineId(next);
    setOrClearFilter(setQuery, "stage_id", "");
  };
  return {
    layout,
    lead: (
      <PipelinePicker
        pipelines={pipelines}
        pipelineId={pipelineId}
        onPick={pick}
      />
    ),
  };
}

// Every dial on this screen, read from and written to the ADDRESS.
//
// A hook of its own, because this screen hand-rolls what
// components/listquery.tsx does for every other list. It drives a board as
// well as a table. It uses the same codec, so a narrowed list's URL has one
// answer. The hand-rolled part is worth reading in one piece.
//
// `pipeline_id` and `view` sit beside the query's own dials. The first is
// already a wire parameter name. The second is the one dial here about drawing
// rather than about which deals exist.
export function useDealScreenDials({
  pipelines,
}: Readonly<{ pipelines?: Pipeline[] }>) {
  const [params, setParams] = useUrlParams();
  const baseCurrency = useInstallationSettings().data?.base_currency;
  const readsCompanies = useCan("company", "read");
  const refused = useMe().data?.authorization?.refused_deal_filters;
  const withheld = useMemo(
    () =>
      withheldDealDials({
        baseCurrency,
        readsCompanies,
        refused: refused ?? [],
      }),
    [baseCurrency, readsCompanies, refused],
  );
  const { query, refusedDials } = useMemo(() => {
    const read = listQueryFromParams(
      withoutScreenDials(params, DEAL_SCREEN_DIALS),
      DEAL_LIST_OPENING,
      true,
    );
    const admitted = admittedDealFilters(read.filters);
    const roleRefused = roleRefusedDealDials({
      readsCompanies,
      refused: refused ?? [],
    });
    // The role's refusals stay, to be named here or refused by the server. Other
    // withheld dials are dropped, and apply again once readable.
    const quiet = new Set([...withheld].filter((d) => !roleRefused.has(d)));
    const filters = withoutWithheldDials(admitted, quiet);
    return {
      query: filters === read.filters ? read : { ...read, filters },
      refusedDials: heldRefusedDials(admitted, roleRefused),
    };
  }, [params, withheld, readsCompanies, refused]);
  const setQuery = (update: SetStateAction<ListQuery>) => {
    const live = currentParams();
    const next =
      typeof update === "function"
        ? update(
            listQueryFromParams(
              withoutScreenDials(live, DEAL_SCREEN_DIALS),
              DEAL_LIST_OPENING,
              true,
            ),
          )
        : update;
    setParams(
      mergeScreenDials(
        // The rendered page is carried across rather than dropped, as
        // useListQuery carries it. The codec does not compute it, so rebuilding
        // the address from the query alone would drop the page from a link a
        // reader was sent. A narrowing write still resets it: the table's own
        // reset fires next.
        withListPage(
          paramsFromListQuery(next, DEAL_LIST_OPENING),
          listPageOf(live),
        ),
        live,
        DEAL_SCREEN_DIALS,
      ),
    );
  };
  const pipelineId = params.get(PIPELINE_PARAM) ?? "";
  const setPipelineId = (next: string) => replaceDial(PIPELINE_PARAM, next);
  const effectivePipeline: Pipeline | undefined =
    pipelines?.find((p) => p.id === pipelineId) ??
    defaultPipelineOf(pipelines ?? []);
  const dealFilters = dealFiltersOf(effectivePipeline, query);

  // A phone opens on the table: a board of stage columns shows one stage at a
  // time there, and the rows show the deals. The address names the view only
  // where it is not this width's own.
  const fallback = usePhoneViewport() ? "table" : "board";
  const asked = params.get(VIEW_PARAM);
  const view: "board" | "table" =
    asked === "table" || asked === "board" ? asked : fallback;
  const setView = (next: "board" | "table") =>
    replaceDial(VIEW_PARAM, next === fallback ? undefined : next);

  return {
    query,
    refusedDials,
    setQuery,
    baseCurrency,
    withheld,
    pipelineId,
    setPipelineId,
    effectivePipeline,
    dealFilters,
    view,
    setView,
  };
}

// The bulk-selection contract the table is handed, and the board is not.
//
// The row checkboxes live inside the grid's identity cell, and the board draws
// no rows to put one in. Offered while the board is showing, the bulk bar would
// name rows the reader can neither see nor deselect.
export function dealRowSelection({
  view,
  chosen,
  stages,
  t,
}: Readonly<{
  view: "board" | "table";
  chosen: RowSelection<Deal>;
  stages: Stage[];
  t: ReturnType<typeof useT>;
}>): ListSelection<Deal> | undefined {
  return view === "board"
    ? undefined
    : {
        selected: chosen.selected,
        limit: chosen.limit,
        // A closed or archived deal takes no bulk write. Archiving it is done
        // or meaningless. Moving it between open stages would be the unannounced
        // reopen the stepper already refuses.
        selectable: (deal) =>
          deal.archived_at == null && deal.status === "open",
        unselectableReason: (deal) =>
          t(deal.archived_at ? "deals.archivedNoBulk" : "deals.closedNoBulk"),
        onChange: chosen.onChange,
        label: (deal) => t("bulk.selectRow", { name: deal.name }),
        bar: (
          <DealBulkBar
            deals={chosen.selectedRows}
            stages={stages}
            onDone={chosen.clear}
          />
        ),
      };
}

// A saved view of this list, with the pipeline folded in.
//
// The pipeline goes in as a filter: it is the strongest dial on this screen,
// and it lives in its own state, outside `query`. Left out, a view saved on one
// pipeline would restore against whichever pipeline was showing. That is a
// different list under the saved name.
//
// Folded in only once the reader has narrowed something else. A pipeline is
// always selected. Folding it in every time would make every list look narrowed
// and offer to save the default view, the clutter SaveViewAction's check prevents.
export function savableDealQuery(
  query: ListQuery,
  pipelineId: string,
): ListQuery {
  return isNarrowed(query)
    ? { ...query, filters: { ...query.filters, [PIPELINE_PARAM]: pipelineId } }
    : query;
}

// A saved view as the tab rail matches it against this screen's list.
//
// savableDealQuery stores the pipeline in the view's filters. The list query
// never holds it, so it is matched against the pipeline dial instead. On another
// pipeline the view lights nothing, and pressing it switches there. A view that
// names no pipeline holds on every one.
export function railDealView(
  view: SavedViewTab,
  pipelineId: string,
): SavedViewTab {
  const { [PIPELINE_PARAM]: pipeline, ...rest } = view.filters;
  return pipeline === pipelineId ? { ...view, filters: rest } : view;
}

// The refused dials a chip names, with those names. A dial no chip names is
// left to the list's own refusal; a stripped partner dial still finds its chip.
function refusedDealLabel(
  dials: readonly (string | undefined)[],
  {
    dataChips,
    surfaceOf,
    t,
  }: Readonly<{
    dataChips: readonly ListChip[];
    surfaceOf: (partnerApplied: string | undefined) => readonly FilterSpec[];
    t: Translator;
  }>,
): { dials: string[]; names: string } | undefined {
  const held = dials.filter((dial): dial is string => Boolean(dial));
  const chips = surfaceOf(held.find((dial) => dial === "partner_company_id"));
  const named = held.flatMap((dial) => {
    const chip = dataChips.find((each) => each.key === dial);
    if (chip) return [{ dial, name: chip.label }];
    const spec = chips.find((each) => each.key === dial);
    return spec ? [{ dial, name: t(spec.label) }] : [];
  });
  if (named.length === 0) return undefined;
  return {
    dials: named.map((each) => each.dial),
    names: [...new Set(named.map((each) => each.name))].join(", "),
  };
}

// The filter chips this list offers, and the names it gives a refused dial. A
// withheld dial gets no chip, yet its chip still names it when it is refused.
export function useDealChips({
  stages,
  query,
  withheld,
  baseCurrency,
  partnerOptions,
  acquisitionSources,
}: Readonly<{
  stages: Stage[];
  query: ListQuery;
  withheld: ReadonlySet<string>;
  baseCurrency: string | undefined;
  partnerOptions: { value: string; label: string }[];
  acquisitionSources: AcquisitionSource[] | undefined;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  // A company this reader may not search for is not looked up either.
  const companyName = useAppliedCompanyName(
    withheld.has("company_id") ? undefined : query.filters.company_id,
  );
  const leading = useLeadingCurrencies();
  const linkTypes = useLinkTypes().data;
  const offered = (chip: { key: string }) => !withheld.has(chip.key);
  const everyDealChip = dealFilterChips(stages, t, companyName);
  const rangeOf = (held: ReadonlySet<string>) =>
    dealRangeChips({
      words: { t, locale, zone },
      filters: query.filters,
      baseCurrency,
      withheld: held,
      leading,
    });
  const surfaceOf = (partnerApplied: string | undefined) =>
    dealSurfaceChips({
      partnerOptions,
      partnerApplied,
      acquisitionSources,
      linkTypes,
      retiredSuffix: t("deal.acquisitionRetired"),
    });
  return {
    dealChips: everyDealChip.filter(offered),
    rangeChips: rangeOf(withheld),
    surfaceChips: surfaceOf(query.filters.partner_company_id).filter(offered),
    nameRefusal: (dials: readonly (string | undefined)[]) =>
      refusedDealLabel(dials, {
        dataChips: [...everyDealChip, ...rangeOf(new Set())],
        surfaceOf,
        t,
      }),
  };
}
