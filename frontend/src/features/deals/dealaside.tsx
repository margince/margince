// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import {
  customFieldHref,
  dealNarrowing,
  useCustomFieldDisplay,
  useObjectCustomFields,
} from "../../components/customfields.form";
import { OwnerName } from "../../components/entityref";
import { type SectionLock, useSectionEdit } from "../../components/sectionedit";
import { useTagsFlow, useTagsRow } from "../../components/tagsflow";
import { AppLink } from "../../design-system/applink";
import { OffsiteLink } from "../../design-system/offsitelink";
import { ProbabilityRing } from "../../design-system/probabilityring";
import { provenanceLabel } from "../../design-system/provenance";
import { provenanceOf, withCreator } from "../../design-system/provenanceof";
import { FieldGuard } from "../../design-system/rbac";
import {
  type DetailRow,
  type DetailSection,
  RecordDetails,
} from "../../design-system/recorddetails";
import { calendarDaysUntil } from "../../format/daysuntil";
import {
  formatDateAbbrev,
  formatDayMonthNearYear,
  formatMoneyWhole,
} from "../../format/format";
import { relativeTimeFormat } from "../../format/formatters";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useAcquisitionSources } from "../../lib/acquisitionsources.queries";
import { closeDayOf } from "../../lib/closeday";
import { customFieldLabel } from "../../lib/customfields.logic";
import { useListsAvailable, useRecordLists } from "../../lib/lists.queries";
import { routeHash } from "../../lib/router";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import {
  MOTION_OPTIONS,
  PRIORITY_OPTIONS,
} from "./deal360/dealcommercialfields";
import { useDealEdit } from "./dealedit";
import { DealOwnerLeft, DealPartner } from "./dealpartner";
import { ProbabilityHint } from "./dealprobabilityhint";
import type { Deal, Stage } from "./deals";
import "./deal360/deal360.css";

type AsideProps = Readonly<{
  deal: Deal;
  // The pipeline's stages, so the details can name the one the deal is on.
  stages: readonly Stage[];
}>;

type ListRef = Readonly<{ id: string; name: string }>;

/**
 * The deal's details under its head: its key facts, the people of ours on it,
 * the lists it is on, and how it reached Margince folded behind More details.
 */
export function DealAside(props: AsideProps) {
  // The server answers no lists for an archived record, so the read is not
  // even asked while lists are off or the deal is archived.
  const listsOn = useListsAvailable() && !props.deal.archived_at;
  return listsOn ? (
    <DealAsideWithLists {...props} />
  ) : (
    <DealAsideBody {...props} />
  );
}

function DealAsideWithLists(props: AsideProps) {
  const lists = useRecordLists("deal", props.deal.id).data?.data ?? [];
  return <DealAsideBody {...props} lists={lists} />;
}

function DealAsideBody({
  deal,
  stages,
  lists = [],
}: AsideProps & Readonly<{ lists?: readonly ListRef[] }>) {
  const t = useT();
  const { locale } = useLocale();
  const viewerId = useViewerId();
  const edit = useDealEdit(deal, viewerId ?? "");
  const facts: Facts = {
    deal,
    t,
    locale,
    zone: useViewerZone(),
    row: rowMaker(deal.masked_fields ?? [], t),
    canEdit: edit.canEdit,
  };
  const tagRows = useTagsRow("deal", deal);
  const change = useSectionEdits(deal, edit, locale, tagRows.length > 0);
  const customRows = useCustomFieldRows(deal, locale);
  const reads = {
    viewerId,
    sources: useAcquisitionSources().data ?? [],
  };
  const sections: DetailSection[] = [
    {
      key: "facts",
      tier: "facts",
      label: t("record.details.about"),
      edit: change.facts,
      rows: keyFactRows(facts, stages),
    },
    {
      key: "people",
      tier: "people",
      label: t("record.details.people"),
      edit: change.people,
      rows: peopleRows(facts),
    },
    {
      key: "more",
      tier: "more",
      label: t("record.details.more"),
      edit: change.more,
      rows: [...moreRows(facts, reads), ...tagRows, ...customRows],
    },
  ];
  return (
    <>
      <DealOwnerLeft
        ownerId={deal.archived_at ? null : deal.owner_id}
        onChoose={change.people?.onEdit}
      />
      <RecordDetails
        sections={sections}
        lists={lists.length > 0 ? <ListChips lists={lists} /> : undefined}
      />
      {change.element}
    </>
  );
}

const MONEY_KEYS = ["amount", "expected_arr", "currency"] as const;

// A closed deal shows the day it closed and the stage's probability, so
// neither is offered.
function useSectionEdits(
  deal: Deal,
  edit: DealEdit,
  locale: Locale,
  tagged: boolean,
) {
  const t = useT();
  const tags = useTagsFlow("deal", deal);
  const closed = deal.status === "won" || deal.status === "lost";
  const locks = moneyLocks(deal, edit, locale, t("record.notShown"));
  const facts = useSectionEdit(edit, {
    label: t("record.details.about"),
    keys: [
      "amount",
      "currency",
      ...(closed ? [] : ["expected_close_date", "win_probability"]),
      "priority",
      "commercial_motion",
      "wait_until",
    ],
    readOnly: locks,
  });
  const people = useSectionEdit(edit, {
    label: t("record.details.people"),
    keys: ["owner_id", "partner_company_id", "partner_attribution"],
  });
  const more = useSectionEdit(edit, {
    label: t("record.details.more"),
    keys: [
      "acquisition_source",
      "expected_arr",
      ...(tagged ? ["tags"] : []),
    ],
    readOnly: locks,
    flows: tags.flow && { tags: tags.flow },
  });
  return {
    facts: facts.edit,
    people: people.edit,
    more: more.edit,
    element: (
      <>
        {facts.element}
        {people.element}
        {more.element}
        {tags.element}
      </>
    ),
  };
}

type DealEdit = ReturnType<typeof useDealEdit>;

// A locked figure reads in its currency, as its row does, never as a bare number.
// Each figure is in its currency's minor units, so nothing changes while any part is withheld.
function moneyLocks(
  deal: Deal,
  edit: DealEdit,
  locale: Locale,
  notShown: string,
): Record<string, SectionLock> {
  const masked = edit.maskedFields.length > 0;
  const figures: Record<string, string | null> = {
    amount: money(deal.amount_minor, deal.currency, locale),
    expected_arr: money(deal.expected_arr_minor, deal.currency, locale),
  };
  return Object.fromEntries(
    MONEY_KEYS.flatMap((key) => {
      const reason = masked ? notShown : edit.readOnlyFields?.[key];
      if (!reason) return [];
      return [[key, { reason, reading: figures[key] ?? undefined }]];
    }),
  );
}

type RowMaker = (
  key: string,
  term: MessageKey,
  value: ReactNode,
  maskKey?: string,
  beside?: ReactNode,
) => DetailRow;

type Facts = Readonly<{
  deal: Deal;
  t: Translator;
  locale: Locale;
  zone: string;
  row: RowMaker;
  canEdit: boolean;
}>;

// A field the reader may not see says so; one nobody filled is not drawn.
function rowMaker(masked: readonly string[], t: Translator): RowMaker {
  return (key, term, value, maskKey = key, beside = undefined) => {
    if (masked.includes(maskKey)) {
      return { key, term: t(term), value: <FieldGuard mode="masked" /> };
    }
    const empty = value === null || value === undefined || value === "";
    return {
      key,
      term: t(term),
      value: beside ? (
        <>
          {value}
          {beside}
        </>
      ) : (
        value
      ),
      empty,
    };
  };
}

function money(
  amountMinor: number | null | undefined,
  currency: string | null | undefined,
  locale: Locale,
): string | null {
  return amountMinor == null || !currency
    ? null
    : formatMoneyWhole(amountMinor, currency, locale);
}

// The figure as a ring. Its source and the stage's figure live in the reason
// beside it, so the row fits one line.
function probabilityReading(deal: Deal): ReactNode {
  return deal.win_probability == null ? null : (
    <ProbabilityRing percent={deal.win_probability} value />
  );
}

function day(value: string | null | undefined, facts: Facts) {
  return value ? formatDateAbbrev(value, facts.locale, facts.zone) : null;
}

// "in 14 days · 16 Dec", or "3 days ago · 29 Nov": how far off first, since
// that is what a reader weighs, then the day itself.
function closeReading({ deal, locale, zone }: Facts): string | null {
  const closeDay = closeDayOf(deal);
  if (!closeDay) {
    return null;
  }
  const now = new Date();
  const days = calendarDaysUntil(closeDay, zone, now);
  const when = relativeTimeFormat(locale, { numeric: "auto" }).format(
    days,
    "day",
  );
  return `${when} · ${formatDayMonthNearYear(closeDay, locale, zone, now)}`;
}

function keyFactRows(facts: Facts, stages: readonly Stage[]): DetailRow[] {
  const { deal, t, locale, row } = facts;
  const stageName = stages.find((stage) => stage.id === deal.stage_id)?.name;
  const closed = deal.status === "won" || deal.status === "lost";
  const probabilityHint = (
    <span className="deal-aside-why">
      <ProbabilityHint
        deal={deal}
        stageName={stageName}
        editable={facts.canEdit && !closed}
      />
    </span>
  );
  return [
    row("stage", "deals.stage", stageName),
    row(
      "value",
      "deals.amount",
      money(deal.amount_minor, deal.currency, locale),
      "amount_minor",
    ),
    row(
      "close",
      // An open deal's day is the forecast field the create form names.
      closed ? "deal.standing.close" : "deals.close",
      closeReading(facts),
      "expected_close_date",
    ),
    row(
      "probability",
      "deal.winProbability",
      probabilityReading(deal),
      "win_probability",
      probabilityHint,
    ),
    row(
      "priority",
      "deal.priority",
      optionLabel(PRIORITY_OPTIONS, deal.priority, t),
    ),
    row(
      "motion",
      "deal.motion",
      optionLabel(MOTION_OPTIONS, deal.commercial_motion, t),
      "commercial_motion",
    ),
    row("wait_until", "deal.waitUntil", day(deal.wait_until, facts)),
  ];
}

function peopleRows({ deal, t, row }: Facts): DetailRow[] {
  const partnerMasked = deal.masked_fields?.includes("partner_company_id");
  return [
    row(
      "owner",
      "list.owner",
      deal.owner_id && (
        <OwnerName ownerId={deal.owner_id} unowned={t("field.unset")} face />
      ),
      "owner_id",
    ),
    {
      key: "partner",
      term: t("deal.aside.partner"),
      value: <DealPartner deal={deal} />,
      empty: !partnerMasked && !deal.partner_company_id,
    },
  ];
}

function moreRows(
  facts: Facts,
  reads: Readonly<{
    viewerId: string | undefined;
    sources: readonly { key: string; label: string }[];
  }>,
): DetailRow[] {
  const { deal, locale, row } = facts;
  const source = deal.acquisition_source;
  return [
    row(
      "source",
      "deal.recordedBy",
      provenanceLabel(
        withCreator(
          provenanceOf(
            deal.captured_by,
            reads.viewerId,
            deal.author,
            deal.source,
            deal.imported_from,
          ),
          deal.created_by,
        ),
        facts.t,
        undefined,
      ),
    ),
    row("created", "list.created", day(deal.created_at, facts)),
    row(
      "acquisition",
      "deal.acquisitionSource",
      source &&
        (reads.sources.find((one) => one.key === source)?.label ?? source),
      "acquisition_source",
    ),
    row(
      "expected_arr",
      "deal.expectedArr",
      money(deal.expected_arr_minor, deal.currency, locale),
      "expected_arr_minor",
    ),
  ];
}

// A custom field with a value; one with none is not drawn.
function useCustomFieldRows(deal: Deal, locale: Locale): DetailRow[] {
  const cf = useObjectCustomFields("deal", "record", dealNarrowing(deal));
  const display = useCustomFieldDisplay();
  const record: Record<string, unknown> = deal;
  return cf.fields.map((field) => {
    const value = display(field, record[field.column_name]);
    const href = value ? customFieldHref(value) : null;
    return {
      key: field.column_name,
      term: customFieldLabel(field, locale),
      value: href ? <OffsiteLink href={href}>{value}</OffsiteLink> : value,
      empty: !value,
    };
  });
}

// A stored option in the reader's words; one this build does not list reads
// as itself.
function optionLabel(
  options: readonly { value: string; label: MessageKey }[],
  value: string | null | undefined,
  t: Translator,
): string | undefined {
  if (!value) {
    return undefined;
  }
  const option = options.find((one) => one.value === value);
  return option ? t(option.label) : value;
}

function ListChips({ lists }: Readonly<{ lists: readonly ListRef[] }>) {
  return (
    <span className="deal-aside-chips">
      {lists.map((list) => (
        <AppLink
          key={list.id}
          className="deal-aside-chip"
          href={routeHash({ screen: "lists", id: list.id })}
        >
          {list.name}
        </AppLink>
      ))}
    </span>
  );
}
