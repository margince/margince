// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The head of a row that is no deal or lead of Home's own. It names each record
// once, and the one the row is filed under is the title.

import type { ComponentProps, ReactNode } from "react";
import type { components } from "../api/schema";
import { AppLink } from "../design-system/applink";
import { formatMoneyWhole } from "../format/format";
import { useLocale } from "../i18n";
import { dealAmountWithheld } from "../lib/dealamount";
import { useDeal } from "../lib/dealread";
import { useRecordHref } from "../lib/recordhref";
import { itemTitle, subjectHref } from "../lib/worklistcopy";
import { itemWorkWords, useWorkWords } from "../lib/workrow";
import type { TaskHomeLook } from "./taskdetail.home";
import type { WorkDetailHead } from "./workdetail";

type WorklistItem = components["schemas"]["WorklistItem"];
type Subject = components["schemas"]["AttentionSubject"];

/** The records the row can link: what it is filed under, and the one at the other end. */
export function linkedRecords({
  subject,
  contact,
  deal_company: dealCompany,
}: WorklistItem): readonly Subject[] {
  const employer = contact?.employer;
  const records: readonly (Subject | undefined)[] = [
    employer && {
      type: "company",
      id: employer.company_id,
      label: employer.company_name,
    },
    dealCompany && {
      type: "company",
      id: dealCompany.id,
      label: dealCompany.name,
    },
    subject,
    contact && { type: "contact", id: contact.id, label: contact.label },
  ];
  return records.filter(
    (record, at): record is Subject =>
      Boolean(record?.label) &&
      records.findIndex((other) => other?.id === record?.id) === at,
  );
}

/** The record a task's row is named by, and its company, before the task is read. */
export function listedRecord({
  subject,
  contact,
  deal_company: dealCompany,
}: WorklistItem): Pick<TaskHomeLook, "subject" | "company"> {
  const named = subject?.label && subject.type !== "activity";
  const record =
    !named && contact?.label
      ? { type: "contact" as const, id: contact.id, label: contact.label }
      : subject;
  const employer = contact?.employer && {
    id: contact.employer.company_id,
    name: contact.employer.company_name,
  };
  const company = dealCompany ?? employer;
  return {
    subject: record,
    company: company && company.id !== record?.id ? company : undefined,
  };
}

function RecordLink({ record }: Readonly<{ record: Subject }>) {
  const listed = useRecordHref();
  const href = subjectHref({ subject: record });
  return href ? (
    <AppLink href={listed(href)}>{record.label}</AppLink>
  ) : (
    record.label
  );
}

/** Who or what the row is about, and its title once the records are named. */
export function useItemNames(item: WorklistItem) {
  const words = useWorkWords();
  // The list's own words, so the row and its pane name the same record.
  const { who, mark, recordId } = itemWorkWords(item, words);
  const linked = linkedRecords(item);
  // The head names the records, so the title leaves their names out.
  const title = itemTitle(item, words.t, words.locale, linked.length > 0);
  const record = linked.find(({ id }) => id === recordId);
  return {
    title,
    who: mark ? who : title,
    record,
    linked,
    /** The deal the head names, whose value stands beside it. */
    dealId: record?.type === "deal" ? record.id : undefined,
  };
}

/** What `WorkDetailHead` draws for a row: its records, each once, and its deal's value. */
export function useItemHead(
  item: WorklistItem,
  /** What kind of row it is, where the host's list does not say. */
  kind?: string,
): Pick<ComponentProps<typeof WorkDetailHead>, "above" | "title" | "mark"> {
  const { who, record, linked, dealId } = useItemNames(item);
  const above: ReactNode[] = linked
    .filter((other) => other !== record)
    .map((other) => <RecordLink key={other.id} record={other} />);
  if (kind) above.unshift(<span key="kind">{kind}</span>);
  return {
    above: above.length > 0 && above,
    title: record ? <RecordLink record={record} /> : who,
    mark: dealId && <DealAmount id={dealId} item={item} />,
  };
}

// The row's own figure stands until the deal is read.
function DealAmount({
  id,
  item,
}: Readonly<{ id: string; item: WorklistItem }>) {
  const { locale } = useLocale();
  const { data } = useDeal(id);
  const { amount_minor: minor, currency } = data ?? item.deal ?? {};
  if (minor == null || !currency || (data && dealAmountWithheld(data)))
    return null;
  return (
    <span className="work-detail-amount t-num">
      {formatMoneyWhole(minor, currency, locale)}
    </span>
  );
}
