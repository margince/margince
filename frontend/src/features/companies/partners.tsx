// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import { ArchivedBadge } from "../../components/archivedbadge";
import { EntityRef } from "../../components/entityref";
import { companyReferenceQuery } from "../../components/entityref.queries";
import {
  type ListPage,
  type ListQuery,
  type ListReach,
  ListTable,
  listFetchLimit,
  useListQuery,
} from "../../components/listquery";
import { recordListOrder } from "../../components/recordlist";
import { Badge } from "../../design-system/atoms";
import type { ListChip } from "../../design-system/listsurface";
import {
  CellStrip,
  ListName,
  WithheldCell,
} from "../../design-system/listtable";
import { useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import { useListPageName } from "../../lib/listpagename";
import { isOption } from "../../lib/options";
import {
  KIND_LABELS,
  MEANING_LABELS,
  PARTNER_KINDS,
  PARTNER_STAGE_MEANINGS,
  partnerKindsLabel,
  partnerStageLabel,
  usePartnerStages,
} from "../../lib/partnerstages.queries";
import { unwrap } from "../../lib/problem";
import {
  CERT_LABELS,
  CERT_STATUSES,
  MARGIN_TIER_LABELS,
  type Partner,
} from "./partners.vocab";

// #/partners (PartnersScreen) is the flat list, reached from the Companies
// list header. The Partner tab on a company is in partners.tab.tsx.

export { PartnerTab } from "./partners.tab";

/**
 * One page of partners, in the server's own order: newest first. No column
 * offers a sort yet, so the list sends none.
 */
export async function fetchPartnersPage(
  query: ListQuery,
  cursor: string | null,
  signal?: AbortSignal,
  reach?: ListReach,
): Promise<ListPage<Partner>> {
  const kind = query.filters.partner_kind ?? query.filters.partner_role ?? "";
  const meaning = query.filters.stage_meaning ?? "";
  const cert = query.filters.cert_status ?? "";
  const data = unwrap(
    await api.GET("/partners", {
      signal,
      params: {
        query: {
          cursor: cursor || undefined,
          limit: listFetchLimit(query.perPage, reach),
          partner_kind: isOption(kind, PARTNER_KINDS) ? kind : undefined,
          relationship_stage: query.filters.relationship_stage || undefined,
          stage_meaning: isOption(meaning, PARTNER_STAGE_MEANINGS)
            ? meaning
            : undefined,
          cert_status: isOption(cert, CERT_STATUSES) ? cert : undefined,
        },
      },
    }),
  );
  return {
    data: data.data,
    page: {
      next_cursor: data.page.next_cursor ?? null,
      has_more: data.page.has_more,
    },
  };
}

/**
 * The Partner payload carries only `company_id`, so the name and logo come off
 * the company read `EntityRef` shares. Until it names the company, `EntityRef`
 * says why not, as text: the row's own link already goes to this company.
 */
function PartnerName({ companyId }: Readonly<{ companyId: string }>) {
  const reference = useQuery(companyReferenceQuery(companyId)).data;
  const name = reference?.name?.trim();
  if (!reference || !name) {
    return <EntityRef kind="company" id={companyId} asText />;
  }
  return (
    <ListName
      kind="company"
      identity={companyId}
      name={name}
      logo={reference.logo}
    >
      {reference.archived && <ArchivedBadge />}
    </ListName>
  );
}

export function PartnersScreen() {
  const t = useT();
  const pageName = useListPageName("partners");
  const state = useListQuery<Partner>({
    key: "partners",
    fetchPage: fetchPartnersPage,
  });
  // The stage names are the installation's own, so the dial carries words
  // rather than message keys.
  const stageChip: readonly ListChip[] = [
    {
      key: "relationship_stage",
      label: t("partner.stage"),
      allLabel: t("partner.stageAll"),
      options: (usePartnerStages().data ?? []).map((stage) => ({
        value: stage.key,
        label: stage.label,
      })),
    },
  ];

  return (
    <div className="wrap">
      <ListTable
        title={pageName}
        state={state}
        unit="unit.partners"
        order={recordListOrder(t)}
        emptyAction={t("partner.listEmptyNote", {
          more: t("record.moreActions"),
          setUp: t("company.partnerSetUp"),
        })}
        searchable={false}
        showArchivedToggle={false}
        columns={[
          {
            key: "company",
            header: t("partner.company"),
            cell: (partner: Partner) => (
              <PartnerName companyId={partner.company_id} />
            ),
            fixed: true,
          },
          {
            key: "kinds",
            header: t("partner.kinds"),
            cell: (partner: Partner) =>
              partner.partner_kinds?.length ? (
                <CellStrip>
                  {PARTNER_KINDS.filter((kind) =>
                    partner.partner_kinds?.includes(kind),
                  ).map((kind) => (
                    <Badge key={kind} job="category">
                      {t(labelFor(KIND_LABELS, kind))}
                    </Badge>
                  ))}
                </CellStrip>
              ) : null,
            phone: "caption",
            folded: (partner: Partner) =>
              partnerKindsLabel(partner.partner_kinds, t) || null,
          },
          {
            key: "cert",
            header: t("partner.certStatus"),
            cell: (partner: Partner) =>
              t(labelFor(CERT_LABELS, partner.cert_status)),
            phone: "caption",
          },
          {
            key: "tier",
            header: t("partner.marginTier"),
            // A withheld tier is not an empty one.
            cell: (partner: Partner) => {
              if (partner.masked_fields?.includes("margin_tier")) {
                return <WithheldCell />;
              }
              return partner.margin_tier
                ? t(labelFor(MARGIN_TIER_LABELS, partner.margin_tier))
                : null;
            },
          },
          {
            key: "stage",
            header: t("partner.stage"),
            cell: (partner: Partner) => partnerStageLabel(partner, t),
            phone: "end",
          },
        ]}
        rowKey={(partner) => partner.company_id}
        rowRoute={(partner) => ({
          screen: "companies",
          id: partner.company_id,
        })}
        dataChips={stageChip}
        chips={[
          {
            key: "partner_kind",
            label: "partner.kinds",
            allLabel: "partner.kindsAll",
            options: PARTNER_KINDS.map((kind) => ({
              value: kind,
              label: labelFor(KIND_LABELS, kind),
            })),
          },
          {
            key: "stage_meaning",
            label: "partner.stageMeaning",
            allLabel: "partner.stageMeaningAll",
            options: PARTNER_STAGE_MEANINGS.map((meaning) => ({
              value: meaning,
              label: labelFor(MEANING_LABELS, meaning),
            })),
          },
          {
            key: "cert_status",
            label: "partner.certStatus",
            allLabel: "partner.certStatusAll",
            options: CERT_STATUSES.map((status) => ({
              value: status,
              label: labelFor(CERT_LABELS, status),
            })),
          },
        ]}
      />
    </div>
  );
}
