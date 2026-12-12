import { useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import { usePageName } from "../../app/pagemeta";
import { useBulkSelection } from "../../components/bulkverbs";
import {
  companyCreateFields,
  createCompany,
  RELATIONSHIP_TYPE_OPTIONS,
} from "../../components/companyform";
import {
  formatSizeBand,
  LIFECYCLE_LABELS,
  LIFECYCLE_OPTIONS,
  RELATIONSHIP_TYPE_LABELS,
  SIZE_BAND_OPTIONS,
} from "../../components/companylookups";
import { CreateAction } from "../../components/create";
import { useObjectCustomFields } from "../../components/customfields.form";
import {
  type ListPage,
  type ListQuery,
  type ListReach,
  ListTable,
  listFetchLimit,
  type QuickFilterSpec,
  useListQuery,
  useTagChips,
} from "../../components/listquery";
import { useOwnerChips } from "../../components/ownerdials";
import {
  EmptyCreateLink,
  mineEmptyLine,
  ownerColumnUnlessOneOwner,
  standardViews,
} from "../../components/recordlist";
import { Button } from "../../design-system/atoms";
import type { ListChip } from "../../design-system/listsurface";
import { useListRefusal } from "../../design-system/listtable";
import { useToast } from "../../design-system/toast";
import { industryOptions } from "../../format/industry";
import { useLocale, useT } from "../../i18n";
import { useCan } from "../../lib/capability";
import { useCompanyZone } from "../../lib/companyzone";
import { labelFor } from "../../lib/labelfor";
import { COMPANIES_INITIAL_SORT } from "../../lib/listopenings";
import {
  KIND_LABELS,
  MEANING_LABELS,
  PARTNER_KINDS,
  PARTNER_STAGE_MEANINGS,
  usePartnerStages,
} from "../../lib/partnerstages.queries";
import { unwrap } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { useViewerId } from "../../lib/session";
import { listQueryParams } from "../../lib/tagfilter";
import { useViewerZone } from "../../lib/viewerzone";
import { useActionRefusal } from "../../lib/writerefusal";
import {
  SavedViewsFailure,
  SaveViewAction,
  useSavedViewTabs,
} from "../lists/savedviews";
import type { Company } from "./companies";
import { companyColumns } from "./companies.columns";
import { DORMANCY_LABELS, DORMANCY_RUNGS } from "./companyactivity";
import { offerDomainContacts } from "./companycontacts/domaincontacts";
import { announceCompanyDuplicates } from "./companyduplicates";
import { useCompanyTypeDirectory } from "./companytypes";

// The stages of an account we deliver for, in funnel order. The Customers tab and
// the Lifecycle option hold this value under one name, so the two agree.
const DELIVERING = ["onboarding", "live", "customer"].join(",");

const COMPANY_QUICK_FILTERS: readonly QuickFilterSpec[] = [
  {
    label: labelFor(DORMANCY_LABELS, "dormant"),
    filters: { dormancy: "dormant" },
  },
  { label: "company.quickPartners", filters: { relationship_type: "partner" } },
  { label: "list.filterOwnerUnassigned", filters: { unassigned: "true" } },
];

// The address holds one stage, or several comma-joined. One goes as `status`,
// several as `status_any`. A value that names no stage is dropped, not sent.
function statusParams(joined: string | undefined) {
  const named = joined?.split(",") ?? [];
  const stages = LIFECYCLE_OPTIONS.filter((stage) => named.includes(stage));
  if (stages.length > 1) {
    return { status_any: stages };
  }
  return { status: stages[0] };
}

async function fetchCompaniesPage(
  query: ListQuery,
  cursor: string | null,
  signal?: AbortSignal,
  reach?: ListReach,
): Promise<ListPage<Company>> {
  const { status, ...filters } = query.filters;
  const data = unwrap(
    await api.GET("/companies", {
      signal,
      params: {
        query: {
          q: query.q || undefined,
          sort: query.sort || undefined,
          include_archived: query.includeArchived || undefined,
          cursor: cursor || undefined,
          limit: listFetchLimit(query.perPage, reach),
          offset: reach?.offset,
          ...listQueryParams(filters),
          ...statusParams(status),
        },
      },
    }),
  );
  return {
    data: data.data,
    page: {
      next_cursor: data.page.next_cursor ?? null,
      has_more: data.page.has_more,
      total: data.page.total,
    },
  };
}

export function CompaniesScreen({
  startCreating = false,
}: Readonly<{ startCreating?: boolean }>) {
  const t = useT();
  const queryClient = useQueryClient();
  const toast = useToast();
  const pageName = usePageName("companies");
  const refusal = useListRefusal(
    useActionRefusal({ object: "company", action: "create" }),
  );
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  const companyZone = useCompanyZone();
  const cf = useObjectCustomFields("company", "create");
  const state = useListQuery<Company>({
    key: "companies",
    initialSort: COMPANIES_INITIAL_SORT,
    fetchPage: fetchCompaniesPage,
    readsAtOffset: { rowKey: (company) => company.id },
  });
  const selection = useBulkSelection({
    rows: state.held,
    recordType: "company",
    labelOf: (company) => company.display_name,
  });
  // The owner dials name the reader, so they are offered only once /me has
  // answered. The table reads a chip valued "" as "clear this filter", so "My
  // companies" mid-load would narrow nothing. The deal list's owner chip
  // follows the same rule.
  const viewerId = useViewerId();
  const ownerChips = useOwnerChips();
  const tagChips = useTagChips();
  const extensionTypes = useCompanyTypeDirectory().data?.data ?? [];
  const savedViews = useSavedViewTabs("companies");
  // The partner dials read the partner register, which the server refuses a
  // seat without the partner grant.
  const readsPartners = useCan("partner", "read");
  const stages = usePartnerStages(readsPartners).data ?? [];
  const partnerChips: readonly ListChip[] = readsPartners
    ? [
        {
          key: "partner_kind",
          label: t("partner.kinds"),
          allLabel: t("partner.kindsAll"),
          options: PARTNER_KINDS.map((kind) => ({
            value: kind,
            label: t(labelFor(KIND_LABELS, kind)),
          })),
        },
        {
          key: "partner_stage",
          label: t("partner.stage"),
          allLabel: t("partner.stageAll"),
          options: stages.map((stage) => ({
            value: stage.key,
            label: stage.label,
          })),
        },
        {
          key: "partner_stage_meaning",
          label: t("partner.stageMeaning"),
          allLabel: t("partner.stageMeaningAll"),
          options: PARTNER_STAGE_MEANINGS.map((meaning) => ({
            value: meaning,
            label: t(labelFor(MEANING_LABELS, meaning)),
          })),
        },
      ]
    : [];
  // Beside the owner dial rather than in `chips`, because of the option labels.
  // A `chips` entry runs every label through `t()`, so its options must be
  // message keys. A size band is a numeral range that reads the same in
  // English, German and Vietnamese. Seven keys whose three translations all
  // coincide would be noise standing in for meaning. The dial's own name still
  // needs translating, which is what `t()` is doing here.
  const sizeChip: readonly ListChip[] = [
    {
      key: "size_band",
      label: t("company.sizeBand"),
      allLabel: t("company.filterSizeBandAll"),
      options: SIZE_BAND_OPTIONS.map((value) => ({
        value,
        label: formatSizeBand(t, value),
      })),
    },
    {
      key: "industry",
      label: t("company.industry"),
      allLabel: t("company.filterIndustryAll"),
      options: industryOptions(t, locale),
    },
  ];

  return (
    <div className="wrap">
      <ListTable
        customFieldsKind="company"
        title={pageName}
        state={state}
        unit="unit.companies"
        emptyLine={mineEmptyLine({
          t,
          state,
          viewerId,
          unit: "unit.companies",
        })}
        emptyAction={
          <EmptyCreateLink
            screen="companies"
            requires={{ object: "company", action: "create" }}
            label={t("create.company")}
          />
        }
        refusal={refusal}
        more={
          <Button
            action="open"
            onClick={() => navigate({ screen: "partners" })}
          >
            {t("nav.partners")}
          </Button>
        }
        searchHint="companies.searchHint"
        action={
          <CreateAction
            label={t("create.company")}
            requires={{ object: "company", action: "create" }}
            refusalId={refusal?.id}
            invalidate="companies"
            screen="companies"
            listCreate={{ open: startCreating }}
            create={(values, rows, key) =>
              createCompany(values, rows, cf.toBody(values), t, key)
            }
            resolveExisting={(_code, id) => ({ screen: "companies", id })}
            onCreated={(company) => {
              offerDomainContacts(queryClient, company);
              void announceCompanyDuplicates(queryClient, toast, t, company.id);
            }}
            fields={[...companyCreateFields(t, locale), ...cf.formFields]}
          />
        }
        columns={companyColumns({
          t,
          locale,
          recordZone: readerZone,
          ladderZone: companyZone,
          extensionTypes,
          owner: ownerColumnUnlessOneOwner<Company>(t, state, viewerId),
        })}
        saveView={<SaveViewAction resource="companies" state={state} />}
        notice={<SavedViewsFailure resource="companies" />}
        rowKey={(company) => company.id}
        rowRoute={(company) => ({ screen: "companies", id: company.id })}
        selection={selection}
        dataChips={[...ownerChips, ...sizeChip, ...partnerChips, ...tagChips]}
        chips={[
          {
            key: "status",
            label: "company.lifecycle",
            allLabel: "company.filterLifecycleAll",
            options: [
              ...LIFECYCLE_OPTIONS.map((value) => ({
                value,
                label: labelFor(LIFECYCLE_LABELS, value),
              })),
              {
                value: DELIVERING,
                label: "company.filterLifecycleDelivering" as const,
              },
            ],
          },
          {
            key: "relationship_type",
            label: "company.relationshipTypes",
            allLabel: "company.filterRelTypeAll",
            options: [
              ...RELATIONSHIP_TYPE_OPTIONS.map((value) => ({
                value,
                label: labelFor(RELATIONSHIP_TYPE_LABELS, value),
              })),
              // An option value holding a colon reads as `param:value`. The
              // extension filter is its own parameter, so naming it keeps the
              // whole `ext:<unit>:<type>` value.
              ...extensionTypes.map(({ value, label }) => ({
                value: `extension_relationship_type:${value}`,
                text: label,
              })),
            ],
          },
          {
            // The server's dormancy ladder, read from each company's last
            // activity by the rule the company page uses.
            key: "dormancy",
            label: "company.dormancy",
            allLabel: "company.filterDormancyAll",
            options: DORMANCY_RUNGS.map((value) => ({
              value,
              label: labelFor(DORMANCY_LABELS, value),
            })),
          },
        ]}
        quickFilters={COMPANY_QUICK_FILTERS}
        dataViews={savedViews}
        // The two cuts carry no sort, so the reader's own order survives the
        // change of tab.
        views={[
          ...standardViews(viewerId),
          { label: "list.viewCustomers", filters: { status: DELIVERING } },
          { label: "list.viewProspects", filters: { status: "prospect" } },
        ]}
      />
    </div>
  );
}
