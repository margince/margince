// The leads list: the queue a rep works from, as a table or a board. The
// page a row opens lives in leads.tsx; the presentation both share sits in
// leadpresentation.tsx.

import { Columns3, Table2 } from "lucide-react";
import { useState } from "react";
import type { components } from "../../api/schema";
import { usePageName } from "../../app/pagemeta";
import { useRecordOwnerOptions } from "../../components/assigneepicker";
import { BULK_MAX_ITEMS } from "../../components/bulkchangeapi";
import { CreateAction } from "../../components/create";
import { useObjectCustomFields } from "../../components/customfields.form";
import { useRosterHint, useRosterPartial } from "../../components/entityref";
import {
  ListTable,
  type QuickFilterSpec,
  useListQuery,
} from "../../components/listquery";
import {
  EmptyCreateLink,
  mineEmptyLine,
  ownerColumnUnlessOneOwner,
  recordListOrder,
  standardViews,
  useOwnerTagChips,
} from "../../components/recordlist";
import { RefusedFiltersNote } from "../../components/refusedfiltersnote";
import { SegmentedControl } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { useRowSelection } from "../../design-system/listselection";
import { QueryGate } from "../../design-system/querystates";
import { useOwnToast } from "../../design-system/toast";
import { industryOptions } from "../../format/industry";
import { leadStatusLabel } from "../../format/leadstatus";
import { useLocale, useT } from "../../i18n";
import { useCan, useCanWrite } from "../../lib/capability";
import { salutationField, salutationFilter } from "../../lib/contactsalutation";
import { leadIdentityName } from "../../lib/leadname";
import {
  originFilterOptions,
  originPickOptions,
  useLeadOrigins,
} from "../../lib/leadorigins";
import { leadsOpeningFilters, leadsOpenOnAll } from "../../lib/leads.address";
import { LEADS_INITIAL_SORT } from "../../lib/listopenings";
import { useMe } from "../../lib/session";
import { readStored, STORAGE_KEYS, writeStored } from "../../lib/storage";
import { replaceDial, useUrlParams } from "../../lib/urlstate";
import {
  SavedViewsFailure,
  SaveViewAction,
  useSavedViewTabs,
} from "../lists/savedviews";
import { LeadBulkBar, useBulkDoneMessage } from "./leadbulk";
import { useLeadSettings } from "./leadhandling";
import { LEAD_STATUS_FILTER_OPTIONS, LeadBoard } from "./leadpresentation";
import { leadColumns } from "./leads.columns";
import {
  leadCompanyChips,
  namedRefusedDials,
  refusedDialNames,
  useRefusalOf,
  useWithheldLeadDials,
} from "./leads.companydials";
import { LEAD_IDENTITY_CREATE_FIELDS } from "./leads.form";
import "./leads.css";
import { LEAD_HOT_MIN_SCORE, LEAD_SCORE_BANDS } from "../../lib/leadscorebands";
import { useViewerZone } from "../../lib/viewerzone";
import { leadPartnerCreateFields, useLeadPartnerOptions } from "./leadpartner";
import {
  createLead,
  fetchLeadsPage,
  UNASSIGNED_OWNER,
} from "./leads.list.queries";
import { bulkRefusal } from "./leadstanding";

export { mapLeadBody, UNASSIGNED_OWNER } from "./leads.list.queries";

export type Lead = components["schemas"]["Lead"];

const leadStatusFilterOptions = [
  ...LEAD_STATUS_FILTER_OPTIONS,
  { value: "dormant", label: "lead.assessment.dormant" },
] as const;

// A status is a lifecycle the Status filter and the board's columns already
// cut by, so it is a quick filter rather than a tab. A quick filter whose dial
// the list does not offer (Due soon, without a response target) is not drawn.
const LEAD_QUICK_FILTERS: readonly QuickFilterSpec[] = [
  { label: "lead.quickHot", filters: { min_score: LEAD_HOT_MIN_SCORE } },
  { label: leadStatusLabel("new"), filters: { status: "new" } },
  { label: "lead.sla.atRisk", filters: { sla_state: "at_risk" } },
];

function leadQuickFilters(showDormant: boolean): readonly QuickFilterSpec[] {
  if (!showDormant) return LEAD_QUICK_FILTERS;
  return [
    ...LEAD_QUICK_FILTERS,
    { label: "lead.assessment.dormant", filters: { status: "dormant" } },
  ];
}

const LEAD_SLA_STATES = [
  { value: "breached", label: "lead.sla.breached" },
  { value: "at_risk", label: "lead.sla.atRisk" },
  { value: "within_target", label: "lead.sla.withinTarget" },
] as const;

export function LeadsScreen({
  startCreating = false,
}: Readonly<{ startCreating?: boolean }>) {
  const t = useT();
  const me = useMe();
  return (
    // The page's own root, OUTSIDE the gate: inside it, only the loaded screen
    // carried the gutter and the pending bars drew against the scroller's edge.
    // The queue's classes ride it rather than an element of their own, because
    // `.wrap:has(> .lt)` is what gives a list screen its full height and a div
    // between the two would take that away.
    <div className="wrap lead-surface lead-queue">
      <QueryGate query={me} pendingLabel={t("nav.leads")}>
        {(session) => (
          <LeadsWorkbench
            viewerId={session.user.id}
            opensOnAll={leadsOpenOnAll(session)}
            openingFilters={leadsOpeningFilters(session)}
            startCreating={startCreating}
          />
        )}
      </QueryGate>
    </div>
  );
}

// The queue's own dial: board or table. Not a wire parameter, because /leads
// takes neither — it decides how the same rows are drawn.
const LEAD_VIEW_PARAM = "view";

const LEAD_SCREEN_DIALS: readonly string[] = [LEAD_VIEW_PARAM];

function LeadsWorkbench({
  viewerId,
  opensOnAll,
  openingFilters,
  startCreating,
}: Readonly<{
  viewerId: string;
  opensOnAll: boolean;
  openingFilters: Readonly<Record<string, string>>;
  startCreating: boolean;
}>) {
  const ownerChips = useOwnerTagChips();
  const pageName = usePageName("leads");
  const savedViews = useSavedViewTabs("leads");
  const assignable = useRecordOwnerOptions();
  const ownerHint = useRosterHint(
    assignable.roster,
    useRosterPartial("user", true),
  );
  const t = useT();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  const leadSettings = useLeadSettings();
  const slaOn = leadSettings.data?.first_response_enabled === true;
  const cf = useObjectCustomFields("lead", "create");
  const withheld = useWithheldLeadDials();
  const listQuery = useListQuery<Lead>({
    key: "leads",
    initialSort: LEADS_INITIAL_SORT,
    initialFilters: openingFilters,
    fetchPage: fetchLeadsPage,
    readsAtOffset: { rowKey: (lead) => lead.id },
    // A refused dial the list can name is not asked for; it is named instead.
    enabled: (query) => namedRefusedDials(query, withheld).length === 0,
    // Board or table is this screen's own, so the codec must not read it as a
    // lead filter: unheld it was spread onto `GET /leads?view=board`, counted
    // as a narrowing, and cleared by "clear filters" — which flipped the board
    // back to a table.
    screenDials: LEAD_SCREEN_DIALS,
  });
  const { refused, state } = useRefusalOf(listQuery, withheld);
  const refusedNames = refusedDialNames(refused, t);
  // The segregation notice, said once under the header: it explains a rule,
  // and a rule read once stays read until its reader signs out.
  const [noteDismissed, setNoteDismissed] = useState(
    () => readStored(STORAGE_KEYS.segregationNoteDismissed) === "1",
  );
  // What the last bulk write did, said every time. The moved rows leave the
  // selection, and an assign out of "Mine" leaves the view as well.
  const assignedAway = useOwnToast({ leavesWithCaller: true });
  const bulkDone = useBulkDoneMessage();
  const showingMine = state.query.filters.owner_id === viewerId;
  const canDisqualify = useCanWrite("lead", "delete");
  const readsActivity = useCan("activity", "read");
  const chosen = useRowSelection({
    rows: state.held ?? state.rows,
    keyOf: (lead) => lead.id,
    limit: BULK_MAX_ITEMS,
  });
  const [params] = useUrlParams();
  const view: "table" | "board" =
    params.get(LEAD_VIEW_PARAM) === "board" ? "board" : "table";
  const showDormant = readsActivity && view === "table";
  const setView = (next: "table" | "board") =>
    replaceDial(LEAD_VIEW_PARAM, next === "board" ? next : undefined);
  const origins = useLeadOrigins();
  const partners = useLeadPartnerOptions();
  const ownerOptions = [
    { value: viewerId, label: t("lead.assignToMe") },
    { value: UNASSIGNED_OWNER, label: t("lead.unassigned") },
    ...assignable.options.filter((option) => option.value !== viewerId),
  ];

  // Under the head, so the rows' first line stays where every list has it.
  const segregationNote = !noteDismissed && (
    <Callout
      kind="standing"
      title={t("lead.segregationTitle")}
      dismiss={{
        label: t("lead.segregationDismiss"),
        onDismiss: () => {
          writeStored(STORAGE_KEYS.segregationNoteDismissed, "1");
          setNoteDismissed(true);
        },
      }}
    >
      {t("lead.segregation")}
    </Callout>
  );

  return (
    <ListTable
      customFieldsKind="lead"
      banner={
        state.query.filters.status === "dormant" &&
        canDisqualify &&
        showDormant ? (
          <Callout kind="standing" title={t("lead.assessment.dormant")}>
            {t("lead.archiveHint")}
          </Callout>
        ) : (
          segregationNote
        )
      }
      searchHint="lead.searchHint"
      title={pageName}
      emptyNote={
        refused.length > 0 && (
          <RefusedFiltersNote
            message={t("lead.filterRefused", { dial: refusedNames })}
            dials={refused}
            names={refusedNames}
          />
        )
      }
      emptyLine={
        refused.length > 0
          ? undefined
          : mineEmptyLine({ t, state, viewerId, unit: "unit.leads" })
      }
      // The board renders inside the surface, so the toolbar stays above it:
      // a narrowed answer always shows the way to change what narrowed it.
      body={
        view === "board" && refused.length === 0 ? (
          <LeadBoard
            query={state.query}
            rows={state.rows}
            onMoved={() => state.refetch()}
            hasMore={state.hasMore}
            loadMore={state.loadMore}
            loadingMore={state.loadingMore}
          />
        ) : undefined
      }
      bodyOwnsPaging={view === "board" && refused.length === 0}
      bodyEmpty={!state.isPending && state.rows.length === 0}
      state={state}
      unit="unit.leads"
      order={{ ...recordListOrder(t), unsorted: t("lead.queueOrder") }}
      emptyAction={
        <EmptyCreateLink
          screen="leads"
          requires={{ object: "lead", action: "create" }}
          label={t("create.lead")}
        />
      }
      action={
        <CreateAction
          label={t("create.lead")}
          requires={{ object: "lead", action: "create" }}
          invalidate="leads"
          screen="leads"
          listCreate={{ open: startCreating }}
          create={(values) => createLead(values, cf.toBody(values), t)}
          // A contact holding the lead's email or profile opens as the
          // contact: a new opportunity with them is a deal on that contact.
          resolveExisting={(code, id) =>
            code === "contact_holds_email"
              ? { screen: "contacts", id }
              : { screen: "leads", id }
          }
          fields={[
            ...LEAD_IDENTITY_CREATE_FIELDS,
            salutationField(t),
            {
              key: "industry",
              label: "create.industry",
              type: "select",
              options: industryOptions(t, locale),
            },
            {
              key: "owner_id",
              label: "lead.ownerLabel",
              type: "select",
              required: true,
              options: ownerOptions,
              hint: ownerHint,
            },
            {
              key: "origin",
              label: "lead.origin",
              type: "select",
              // Not required: a lead nobody has classified scores neutral.
              // The active administered list, in the administrator's order.
              options: [
                { value: "", label: t("lead.originNone") },
                ...originPickOptions(origins.data, null),
              ],
            },
            { key: "origin_detail", label: "lead.originDetail" },
            ...leadPartnerCreateFields(partners, t),
            ...cf.formFields,
          ]}
        />
      }
      columns={leadColumns(
        t,
        locale,
        readerZone,
        origins.data,
        partners,
        ownerColumnUnlessOneOwner<Lead>(t, state, viewerId),
      )}
      rowKey={(lead) => lead.id}
      selection={{
        selected: chosen.selected,
        limit: chosen.limit,
        // An archived lead, closed or not, takes no writes (STATE-4a): no
        // checkbox, no verb.
        selectable: (lead) => !lead.archived_at,
        unselectableReason: (lead) => t(bulkRefusal(lead)),
        onChange: chosen.onChange,
        label: (lead) =>
          t("lead.bulkSelectRow", {
            // The id, not the word: this is an accessible NAME, and every
            // unnamed row would otherwise announce as the same control.
            name: leadIdentityName(lead) || lead.id,
          }),
        bar: (
          <LeadBulkBar
            leads={chosen.selectedRows}
            canDisqualify={
              canDisqualify &&
              chosen.selectedRows.every(
                (row) =>
                  row.writable === true &&
                  (row.assessment_status !== "dormant" ||
                    (readsActivity && row.version !== undefined)),
              )
            }
            onDone={(outcomes, action) => {
              chosen.replace(outcomes.filter((o) => o.error).map((o) => o.id));
              // Each run says its own thing; a sentence about the last one
              // must not stand beside this one's rows.
              assignedAway.withdraw();
              const moved = outcomes.filter((o) => !o.error);
              if (moved.length === 0 && action.kind === "assign") return;
              if (
                action.kind === "assign" &&
                showingMine &&
                action.ownerId !== viewerId
              ) {
                const names = moved.map((o) => o.name).join(", ");
                const owner = action.ownerName;
                assignedAway.show(
                  action.ownerId === null
                    ? t("lead.unassignedAway", { names })
                    : t("lead.assignedAway", { names, owner }),
                  {
                    action: {
                      kind: "open",
                      label: t("list.showAll"),
                      onAct: () =>
                        state.setQuery((q) => {
                          const { owner_id: _mine, ...rest } = q.filters;
                          return { ...q, filters: rest };
                        }),
                    },
                  },
                );
              } else {
                assignedAway.show(
                  bulkDone(
                    moved.length,
                    action,
                    outcomes.length - moved.length,
                  ),
                );
              }
            }}
          />
        ),
      }}
      rowRoute={(lead) => ({ screen: "leads", id: lead.id })}
      chips={[
        salutationFilter(),
        {
          key: "status",
          label: "lead.filterStatus",
          allLabel: "lead.filterStatusAll",
          options: leadStatusFilterOptions.map((option) => ({ ...option })),
        },
        {
          key: "min_score",
          label: "lead.filterScore",
          allLabel: "lead.filterScoreAll",
          options: LEAD_SCORE_BANDS.map((band) => ({ ...band })),
        },
        ...(slaOn
          ? [
              {
                key: "sla_state",
                label: "lead.filterSla" as const,
                allLabel: "lead.filterSlaAll" as const,
                options: LEAD_SLA_STATES.map((state) => ({ ...state })),
              },
            ]
          : []),
        {
          key: "origin",
          label: "lead.filterOrigin",
          allLabel: "lead.filterOriginAll",
          options: originFilterOptions(
            origins.data,
            t("lead.filterOriginRetired"),
          ),
        },
      ]}
      // The one ownership dial every record list carries (DM-VOCAB-OWN-1):
      // mine, my team's, the unowned queue.
      dataChips={[...ownerChips, ...leadCompanyChips(t, locale, withheld)]}
      quickFilters={leadQuickFilters(showDormant)}
      views={[
        ...standardViews(viewerId, { sort: "", mineFirst: !opensOnAll }),
        // The unassigned queue as a VIEW, not only a chip: a lead nobody
        // owns is the one a queue exists to surface. Oldest first, since
        // what makes it urgent is how long it has waited.
        {
          label: "lead.viewUnassigned",
          sort: "created_at",
          filters: { unassigned: "true" },
        },
        // The overdue queue exists only while the installation tracks a
        // first-response target. Without one, the view would be a tab that
        // can never hold a row.
        ...(slaOn
          ? [
              {
                label: "list.viewOverdue" as const,
                sort: "-score",
                filters: { sla_state: "breached" },
              },
            ]
          : []),
      ]}
      // The reader's own saved narrowings, beside the presets above. Leads
      // was the one record list without them, while the contract has
      // carried `leads` in the saved-view vocabulary all along.
      dataViews={savedViews}
      layout={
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
      }
      saveView={<SaveViewAction resource="leads" state={state} />}
      notice={<SavedViewsFailure resource="leads" />}
    />
  );
}
