// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { openCitation } from "../../components/citationroute";
import type { OpenReceipt } from "../../components/citations";
import { mapCompanyUpdate } from "../../components/companyform";
import {
  formatSizeBand,
  LIFECYCLE_LABELS,
  LIFECYCLE_OPTIONS,
  SIZE_BAND_OPTIONS,
} from "../../components/companylookups";
import { type RailEdit, RailField } from "../../components/railfield";
import { RecordCustomFields } from "../../components/recordcustomfields";
import { useSectionEdit } from "../../components/sectionedit";
import { Badge } from "../../design-system/atoms";
import { InlineChoice } from "../../design-system/inlinechoice";
import { InlineText } from "../../design-system/inlinetext";
import { FieldGuard } from "../../design-system/rbac";
import {
  type DetailRow,
  type DetailSection,
  RecordDetails,
} from "../../design-system/recorddetails";
import type { RecordRename } from "../../design-system/recordview";
import { CERT_LABELS, MARGIN_TIER_LABELS } from "../../format/partnervocab";
import { type Translator, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useIndustryOptions } from "../../lib/industryoptions";
import { labelFor } from "../../lib/labelfor";
import { useListsAvailable, useRecordLists } from "../../lib/lists.queries";
import {
  partnerKindsLabel,
  partnerStageLabel,
} from "../../lib/partnerstages.queries";
import { AssistantPanel } from "./companyassistant";
import { useCompanyVerbRefusal } from "./companyheader";
import { CompanyLeads } from "./companyleads";
import { useCompanyEdit, useCompanyFieldSave } from "./companyrailedit";
import { useMoreSection, useTeamSection } from "./companyrailgroups";
import { useReachSection } from "./companyrailreach";

// Ask, then the company's details under its head: lifecycle, industry and size
// (and a partner's programme), then reach, the team and More details.

type Company = components["schemas"]["Company"];
type Company360 = components["schemas"]["Company360"];

type RailProps = Readonly<{
  company: Company;
  view?: Company360;
  // The composite read is still in flight, so Linked leads waits for it.
  loading: boolean;
  // Why an archived account takes no change, for the head's verbs that point
  // at it by `id`. The head's Archived mark says it on screen.
  refusal?: Readonly<{ id: string; text: string }>;
  // The drawers an answer's citations open are the page's.
  onOpenReceipt?: OpenReceipt;
  onOpenEmail?: (activityId: string) => void;
}>;

export function CompanyRail(props: RailProps) {
  // The lists read answers 404 while lists are switched off, and the server
  // refuses an archived account's lists, so it is asked for only otherwise.
  const lists = useListsAvailable();
  return (
    <>
      {/* Keyed, so one account's answer never stays on another. */}
      {!props.company.archived_at && (
        <AssistantPanel
          key={props.company.id}
          companyId={props.company.id}
          projects={props.view?.projects}
          onOpenRecord={openCitation}
          onOpenReceipt={props.onOpenReceipt}
          onOpenEmail={props.onOpenEmail}
        />
      )}
      {lists && !props.company.archived_at ? (
        <ListedRail {...props} />
      ) : (
        <RailBody {...props} />
      )}
      <RecordCustomFields kind="company" record={props.company} />
      {!props.company.archived_at && (
        <CompanyLeads
          companyId={props.company.id}
          view={props.view}
          loading={props.loading}
        />
      )}
    </>
  );
}

function ListedRail(props: RailProps) {
  const lists = useRecordLists("company", props.company.id);
  const found = lists.data?.data ?? [];
  return (
    <RailBody
      {...props}
      lists={
        found.length > 0 && (
          <ul className="co-aside-chips">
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

function RailBody({
  company,
  refusal,
  lists,
}: RailProps & Readonly<{ lists?: ReactNode }>) {
  const t = useT();
  const gate = useCompanyEditGate(company);
  const edit = useCompanyEdit(company, gate.canEdit);
  const about = useAboutSection(company, edit);
  const reach = useReachSection(company, edit);
  const team = useTeamSection(company, edit);
  const more = useMoreSection(company, edit, gate);
  const sections: DetailSection[] = [
    about.section,
    ...partnerSection(company, t),
    reach.section,
    team.section,
    more.section,
  ];
  return (
    <>
      <RecordDetails sections={sections} lists={lists || undefined} />
      {refusal && (
        <span className="sr-only" id={refusal.id}>
          {refusal.text}
        </span>
      )}
      {about.element}
      {reach.element}
      {team.element}
      {more.element}
    </>
  );
}

export type Edit = Readonly<{ canEdit: boolean; reason?: string }>;

/**
 * Whether this reader may change the account's own fields, and if not, why.
 * Every surface that edits them (the rail, the Profile tab, the growth-fit
 * checklist) refuses with this one answer.
 */
export function useCompanyEditGate(company: Company): Edit {
  const reason = useCompanyVerbRefusal(company);
  return { canEdit: !reason, reason };
}

/** The account's name as the record's head renames it, with the rail's gate. */
export function useCompanyRename(company: Company): RecordRename {
  const t = useT();
  const edit = useCompanyEditGate(company);
  const save = useCompanyFieldSave(company);
  return {
    label: t("create.displayName"),
    value: company.display_name,
    canEdit: edit.canEdit,
    readOnlyReason: edit.reason,
    onSave: (next) => save(mapCompanyUpdate({ display_name: next }, {})),
  };
}

function isBlank(value: string | null | undefined): boolean {
  return !value?.trim();
}

// One details row per kind of field. Each opens its edit in a dialog (the
// record's edit form, for a field of several inputs) and folds while empty.
export function useRowBuilders(company: Company, edit: Edit) {
  const t = useT();
  const save = useCompanyFieldSave(company);
  // Every write goes through the form's one mapper, which trims, clears an
  // erased value to null and leaves untouched fields out of the patch.
  const write = (key: string) => (next: string) =>
    save(mapCompanyUpdate({ [key]: next }, {}));
  const text = (
    key: "industry" | "legal_name" | "linkedin_url",
    label: MessageKey,
    shape: Readonly<{ type?: "email"; link?: ReactNode }> = {},
  ): DetailRow => ({
    key,
    term: t(label),
    empty: isBlank(company[key]),
    value: (
      <InlineText
        label={t(label)}
        value={company[key] ?? ""}
        type={shape.type}
        link={shape.link}
        placeholder={t("field.unset")}
        canEdit={edit.canEdit}
        readOnlyReason={edit.reason}
        onSave={write(key)}
      />
    ),
  });
  const choice = (
    key: "size_band" | "status" | "industry",
    label: MessageKey,
    listed: readonly { value: string; label: string }[],
  ): DetailRow => {
    // Industry and size band may be cleared, which the mapper sends as null;
    // status has its own "unknown" stage instead.
    const options =
      key === "status"
        ? listed
        : [{ value: "", label: t("field.unset") }, ...listed];
    return {
      key,
      term: t(label),
      empty: !company[key] || company[key] === "unknown",
      value: (
        <InlineChoice
          label={t(label)}
          hideLabel
          value={company[key] ?? ""}
          options={options}
          render={(value) =>
            options.find((option) => option.value === value)?.label ??
            t("field.unset")
          }
          canEdit={edit.canEdit}
          readOnlyReason={edit.reason}
          onSave={write(key)}
        />
      ),
    };
  };
  // The Profile tab's grouped fields, each opening the record's edit form.
  const companyEdit = useCompanyEdit(company, edit.canEdit);
  const compound = (
    key: "parent_company_id" | "relationship_types",
    label: string,
    reading: ReactNode | undefined,
    shape: Readonly<{ link?: boolean }> = {},
  ): DetailRow => ({
    key,
    term: label,
    empty: !reading,
    value: (
      <RailField
        edit={companyEdit}
        keys={[key]}
        label={label}
        reading={reading ?? (edit.canEdit ? undefined : t("field.unset"))}
        link={shape.link && Boolean(reading)}
      />
    ),
  });
  return { text, choice, compound };
}

const ABOUT_KEYS = ["status", "industry", "size_band"];

function useAboutSection(company: Company, edit: RailEdit) {
  const t = useT();
  const label = t("record.details.about");
  const about = useSectionEdit(edit, { label, keys: ABOUT_KEYS });
  const section: DetailSection = {
    key: "about",
    label,
    rows: useAboutRows(company),
    edit: about.edit,
  };
  return { section, element: about.element };
}

// The lifecycle, then industry and size as one line. The account's other
// fields live on the Profile tab (companyprofiledetails.tsx).
function useAboutRows(company: Company): DetailRow[] {
  const t = useT();
  const { locale } = useLocale();
  const industries = useIndustryOptions(company.industry);
  const optionLabel = (
    options: readonly { value: string; label: string }[],
    value: string | null | undefined,
  ) =>
    value && value !== "unknown"
      ? options.find((option) => option.value === value)?.label
      : undefined;
  const lifecycle = optionLabel(
    LIFECYCLE_OPTIONS.map((value) => ({
      value,
      label: t(labelFor(LIFECYCLE_LABELS, value)),
    })),
    company.status,
  );
  const industry = optionLabel(industries, company.industry);
  const size = optionLabel(
    SIZE_BAND_OPTIONS.map((band) => ({
      value: band,
      label: formatSizeBand(t, band, locale),
    })),
    company.size_band,
  );
  return [
    {
      key: "status",
      term: t("company.lifecycle"),
      empty: !lifecycle,
      value: lifecycle,
    },
    {
      key: "industry",
      term: t(industrySizeTerm(Boolean(industry), Boolean(size))),
      empty: !industry && !size,
      value: [industry, size].filter(Boolean).join(" · "),
    },
  ];
}

function industrySizeTerm(industry: boolean, size: boolean): MessageKey {
  if (industry && size) return "co.aside.industrySize";
  return industry ? "create.industry" : "co.aside.size";
}

type Partner = NonNullable<Company["partner"]>;

// A partner's programme as key facts; the head's Partner mark names it. The
// programme changes on the Partner tab, so the section offers no Edit.
function partnerSection(company: Company, t: Translator): DetailSection[] {
  const partner = company.partner;
  if (!partner) {
    return [];
  }
  return [
    {
      key: "partner",
      label: t("tab.partner"),
      rows: [
        {
          key: "kinds",
          term: t("partner.kinds"),
          empty: (partner.partner_kinds ?? []).length === 0,
          value: partnerKindsLabel(partner.partner_kinds, t),
        },
        {
          key: "stage",
          term: t("partner.stage"),
          value: partnerStageLabel(partner, t),
        },
        {
          key: "cert",
          term: t("partner.certStatus"),
          value: t(labelFor(CERT_LABELS, partner.cert_status)),
        },
        marginTierRow(partner, t),
      ],
    },
  ];
}

// A tier withheld from this reader says so; one nobody agreed is not drawn.
function marginTierRow(partner: Partner, t: Translator): DetailRow {
  const masked = partner.masked_fields?.includes("margin_tier") ?? false;
  const tier = partner.margin_tier;
  return {
    key: "margin",
    term: t("partner.marginTier"),
    empty: !masked && !tier,
    value: masked ? (
      <FieldGuard mode="masked" />
    ) : (
      tier && t(labelFor(MARGIN_TIER_LABELS, tier))
    ),
  };
}
