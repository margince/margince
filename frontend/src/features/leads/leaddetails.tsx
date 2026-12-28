// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { AddedBy } from "../../components/addedby";
import { ConversationSuggestionsCard } from "../../components/conversationsuggestions";
import { EntityRef, OwnerName } from "../../components/entityref";
import { useEntityName } from "../../components/entityref.queries";
import { LinkedInLink } from "../../components/linkedinchip";
import type { RailEdit } from "../../components/railfield";
import { RecordCustomFields } from "../../components/recordcustomfields";
import { type SectionLock, useSectionEdit } from "../../components/sectionedit";
import { LeadStops } from "../../components/stops";
import { useTagsRow } from "../../components/tagsflow";
import { Badge } from "../../design-system/atoms";
import { ContactLink } from "../../design-system/contactlink";
import { InfoTip } from "../../design-system/infotip";
import { ProviderMark } from "../../design-system/provider-mark";
import { RecordedDate } from "../../design-system/readonlyvalue";
import {
  type DetailRow,
  type DetailSection,
  RecordDetails,
} from "../../design-system/recorddetails";
import { formatDayMonthNearYear } from "../../format/format";
import { industryWords } from "../../format/industry";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { salutationLabel } from "../../lib/contactsalutation";
import { originLabelFor, useLeadOrigins } from "../../lib/leadorigins";
import { useListsAvailable, useRecordLists } from "../../lib/lists.queries";
import { useViewerZone } from "../../lib/viewerzone";
import { useLeadCompanyFactsSection } from "./leadcompany";
import { useLeadPickerFlows } from "./leaddetailsflows";
import { useLeadEdit } from "./leadedit";
import { statusSetBy, useLeadOwnerFlow } from "./leadheader";
import { leadIndustry } from "./leadindustry";
import {
  LeadPartnerName,
  useLeadPartnerOptions,
  useLeadPartnerRow,
} from "./leadpartner";
import { LeadProductName } from "./leadproduct";
import { EmailValue, isBlank, reachRows } from "./leadreach";
import type { Lead, LeadWriter } from "./leads";

type TextKey = "origin_detail" | "candidate_company_key";

// The About dialog reads a linked company's name from this one read.
function useLinkedCompanyName(lead: Lead) {
  const linked = useEntityName("company", lead.company_id);
  const settling =
    linked.name === null && (linked.reading === "pending" || linked.fetching);
  return { name: linked.name, settling };
}

type RowText = (key: TextKey, label: MessageKey) => DetailRow;

function useRowText(lead: Lead): RowText {
  const t = useT();
  return (key, label) => ({
    key,
    term: t(label),
    empty: isBlank(lead[key]),
    value: lead[key],
  });
}

// The linked company's industry speaks for the lead, and shows under More
// details with the company's other facts.
function ownIndustry(lead: Lead): boolean {
  return leadIndustry(lead)?.from !== "company";
}

/** Where the lead stands, how it arrived, and what it asks about. */
function useKeyFactRows(lead: Lead): DetailRow[] {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const received = formatDayMonthNearYear(
    lead.created_at,
    locale,
    zone,
    new Date(),
  );
  return [
    {
      key: "status",
      term: t("lead.status"),
      // The head's pill names the rung; the row is drawn only to say who set it.
      empty: !lead.status_set_by,
      value: statusSetBy(lead, t),
    },
    {
      key: "source",
      term: t("trust.addedBy"),
      value: (
        <>
          <AddedBy record={lead} />
          {"\u00a0·\u00a0"}
          <RecordedDate>{received}</RecordedDate>
        </>
      ),
    },
    {
      key: "product_id",
      term: t("lead.product"),
      empty: !lead.product_id,
      value: <LeadProductName lead={lead} />,
    },
    {
      key: "project_id",
      term: t("lead.project"),
      empty: !lead.project_id,
      value: lead.project_id && (
        <EntityRef kind="project" id={lead.project_id} />
      ),
    },
    {
      key: "industry",
      term: t("create.industry"),
      empty: !lead.industry || !ownIndustry(lead),
      value: lead.industry && industryWords(t, lead.industry),
    },
  ];
}

/** The ways to reach the lead: address, number, then the profile it came with. */
function useReachRows(lead: Lead): DetailRow[] {
  const t = useT();
  return [
    ...reachRows(lead, t, {
      email: <EmailValue lead={lead} />,
      // The number dials, as on a contact.
      phone: lead.phone && (
        <ContactLink
          kind="phone"
          value={lead.phone}
          record={{ entityType: "lead", entityId: lead.id }}
        />
      ),
    }),
    {
      key: "linkedin_url",
      term: t("create.linkedinUrl"),
      icon: <ProviderMark providerKey="linkedin" />,
      empty: isBlank(lead.linkedin_url),
      value: lead.linkedin_url && <LinkedInLink href={lead.linkedin_url} />,
    },
  ];
}

/** How the lead is filed: reference data, folded under More details. */
function useMoreRows(lead: Lead): DetailRow[] {
  const t = useT();
  const origins = useLeadOrigins();
  const tags = useTagsRow("lead", lead);
  const text = useRowText(lead);
  const partner = useLeadPartnerRow(lead);
  return [
    {
      key: "salutation",
      term: t("create.salutation"),
      empty: !lead.salutation,
      value: salutationLabel(lead.salutation, t),
    },
    {
      key: "origin",
      term: t("lead.origin"),
      empty: !lead.origin,
      value: lead.origin && (originLabelFor(lead, origins.data) ?? lead.origin),
    },
    text("origin_detail", "lead.originDetail"),
    ...(partner ? [partner] : []),
    {
      ...text("candidate_company_key", "record.companyRoutingKey"),
      term: (
        <>
          {t("record.companyRoutingKey")}
          <InfoTip
            label={t("record.companyRoutingKeyWhy")}
            text={t("record.companyRoutingKeyHelp")}
            mark="help"
          />
        </>
      ),
    },
    ...tags,
  ];
}

/** How a section's dialog reads a locked field. The reason is the edit's own. */
function useDetailLocks(
  lead: Lead,
  edit: RailEdit,
): Record<string, SectionLock> {
  const t = useT();
  const partners = useLeadPartnerOptions();
  const linked = useLinkedCompanyName(lead);
  const companyReason = edit.readOnlyFields?.company_name;
  const partnerReason = edit.readOnlyFields?.partner_company_id;
  return {
    ...(lead.company_id && companyReason
      ? {
          company_name: {
            reason: companyReason,
            reading: linked.settling
              ? t("common.loading")
              : (linked.name ?? t("field.unset")),
          },
        }
      : {}),
    ...(lead.partner_company_id && partnerReason
      ? {
          partner_company_id: {
            reason: partnerReason,
            reading: (
              <LeadPartnerName
                partners={partners}
                id={lead.partner_company_id}
              />
            ),
          },
        }
      : {}),
  };
}

type DetailsProps = Readonly<{
  lead: Lead;
  writer: LeadWriter;
}>;

/** The lead's details under its head. The deal and project cards live on the Deals tab. */
export function LeadDetails(props: DetailsProps) {
  // The server answers no lists for an archived record. So the read sits
  // in a component that only a lead it can answer for mounts.
  return useListsAvailable() && !props.lead.archived_at ? (
    <ListedLeadDetails {...props} />
  ) : (
    <LeadDetailsBody {...props} />
  );
}

function ListedLeadDetails(props: DetailsProps) {
  const found = useRecordLists("lead", props.lead.id).data?.data ?? [];
  return (
    <LeadDetailsBody
      {...props}
      lists={
        found.length > 0 && (
          <ul className="lead-aside-chips">
            {found.map((list) => (
              <li key={list.id}>
                <Badge>{list.name}</Badge>
              </li>
            ))}
          </ul>
        )
      }
    />
  );
}

function LeadDetailsBody({
  lead,
  writer,
  lists,
}: DetailsProps & Readonly<{ lists?: ReactNode }>) {
  const t = useT();
  const keyFacts = useKeyFactRows(lead);
  const reach = useReachRows(lead);
  const more = useMoreRows(lead);
  const companyFacts = useLeadCompanyFactsSection(lead);
  // Alone in More details, the section takes the disclosure's own name.
  const moreLabel = t(
    companyFacts ? "record.registration" : "record.details.more",
  );
  const edits = useSectionEdits(lead, writer, {
    shown: more.some((row) => !row.empty),
    label: moreLabel,
  });
  const addReach = edits.reach?.onEdit;
  const quickAdd = addReach
    ? ADDABLE_REACH.filter((key) => isBlank(lead[key])).map((key) => ({
        key,
        label: t(key === "email" ? "field.addEmail" : "field.addPhone"),
        onAdd: addReach,
      }))
    : [];
  const sections: DetailSection[] = [
    {
      key: "about",
      label: t("record.details.about"),
      edit: edits.about,
      rows: keyFacts,
    },
    {
      key: "reach",
      tier: "reach",
      label: t("record.reach.label"),
      edit: edits.reach,
      rows: reach,
      quickAdd,
      empty: t("record.reach.empty"),
    },
    {
      key: "team",
      tier: "team",
      label: t("record.details.team"),
      edit: edits.team,
      rows: [
        {
          key: "owner",
          term: t("lead.ownerLabel"),
          value: (
            <OwnerName
              ownerId={lead.owner_id}
              unowned={t("lead.unassigned")}
              face
            />
          ),
        },
      ],
    },
    ...(companyFacts ? [{ ...companyFacts, tier: "more" as const }] : []),
    {
      key: "registration",
      tier: "more",
      label: moreLabel,
      edit: edits.more,
      rows: more,
    },
  ];
  return (
    <>
      {!lead.archived_at && (
        <ConversationSuggestionsCard
          key={lead.id}
          record={{ type: "lead", id: lead.id }}
        />
      )}
      <RecordDetails sections={sections} lists={lists || undefined} />
      <RecordCustomFields kind="lead" record={lead} />
      {edits.element}
      <LeadStops leadId={lead.id} />
    </>
  );
}

// The reach a lead without it can add from the head of its details.
const ADDABLE_REACH = ["email", "phone"] as const;

const MORE_KEYS = [
  "salutation",
  "origin",
  "origin_detail",
  "partner_company_id",
  "candidate_company_key",
  "tags",
];

// Each tier's Edit. The head's title and company have no row of their own, so
// About offers them, and the filing fields too while More details draws none.
function useSectionEdits(
  lead: Lead,
  writer: LeadWriter,
  more: Readonly<{ shown: boolean; label: string }>,
) {
  const t = useT();
  const edit = useLeadEdit(lead, writer);
  const pickers = useLeadPickerFlows(lead, writer);
  const locks = useDetailLocks(lead, edit);
  const owner = useLeadOwnerFlow(lead, writer);
  const shared = { flows: pickers.flows, readOnly: locks };
  const about = useSectionEdit(edit, {
    ...shared,
    label: t("record.details.about"),
    keys: [
      ...(isBlank(lead.full_name) ? ["full_name"] : []),
      "company_name",
      "title",
      ...(ownIndustry(lead) ? ["industry"] : []),
      "project_id",
      "product_id",
      ...(more.shown ? [] : MORE_KEYS),
    ],
  });
  const reach = useSectionEdit(edit, {
    ...shared,
    label: t("record.reach.label"),
    keys: [...ADDABLE_REACH, "linkedin_url"],
  });
  const team = useSectionEdit(edit, {
    label: t("record.details.team"),
    keys: ["owner"],
    flows: owner.flow && { owner: owner.flow },
    readOnly: locks,
  });
  const moreEdit = useSectionEdit(edit, {
    ...shared,
    label: more.label,
    keys: MORE_KEYS,
  });
  return {
    about: about.edit,
    reach: reach.edit,
    team: team.edit,
    more: moreEdit.edit,
    element: (
      <>
        {about.element}
        {reach.element}
        {team.element}
        {moreEdit.element}
        {pickers.element}
        {owner.element}
      </>
    ),
  };
}
