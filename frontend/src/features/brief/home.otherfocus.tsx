// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { DealSay } from "../../components/dealsay";
import { WorkDetailDue, WorkDetailHead } from "../../components/workdetail";
import { AppLink } from "../../design-system/applink";
import { lazy } from "../../i18n/lazy";
import { itemTitle, subjectHref } from "../../lib/worklistcopy";
import { titleByMargince } from "../../lib/worklistvoice";
import { entryWait, itemWorkWords, useWorkWords } from "../../lib/workrow";
import { Quiet } from "./brief.deferred";
import { loadTaskPanes } from "./home.focus";
import { kindWord } from "./home.kind";
import { useWhen } from "./home.otherdue";
import { useOtherVerbs } from "./home.otherverbs";
import type { QueueEntry } from "./home.queue";

type WorklistItem = components["schemas"]["WorklistItem"];
type Subject = components["schemas"]["AttentionSubject"];

const WorklistDetailPane = lazy(
  async () => ({ default: (await loadTaskPanes()).WorklistDetailPane }),
  "complete",
  Quiet,
);

/** The records the row can link: what it is filed under, and the one at the other end. */
function linkedRecords({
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

function RecordLink({ record }: Readonly<{ record: Subject }>) {
  const href = subjectHref({ subject: record });
  return href ? <AppLink href={href}>{record.label}</AppLink> : record.label;
}

/** A row that is no deal, lead or task: its record, why now, then its own detail. */
export function OtherItemFocus({
  entry,
}: Readonly<{ entry: Extract<QueueEntry, { kind: "other" }> }>) {
  const words = useWorkWords();
  const { t, locale } = words;
  const { item } = entry;
  const when = useWhen()(item, words.now);
  const { aside } = useOtherVerbs(item, () => {});
  // The list's own words, so the row and its pane name the same record.
  const { who, mark, recordId } = itemWorkWords(item, words);
  const linked = linkedRecords(item);
  // The head names the records, so the title leaves their names out.
  const title = itemTitle(item, t, locale, linked.length > 0);
  const record = linked.find(({ id }) => id === recordId);
  const above: ReactNode[] = linked
    .filter((other) => other !== record)
    .map((other) => <RecordLink key={other.id} record={other} />);
  // The other kinds are what the list's heading says; a notice has kinds of its own.
  if (item.source === "notice")
    above.unshift(<span key="kind">{t(kindWord(item))}</span>);
  const wait = entryWait(entry, words);
  const due =
    wait ?? (when ? { text: when, late: item.overdue === true } : undefined);
  // An open message carries its own subject, and a privacy duty its own heading.
  const titledBelow =
    (wait && item.email_summary) || item.source === "notice_case";
  const said = mark && title !== who && !titledBelow ? title : undefined;
  return (
    <>
      <WorkDetailHead
        above={above.length > 0 && above}
        title={record ? <RecordLink record={record} /> : mark ? who : title}
      />
      <DealSay
        words={titleByMargince(item, title) ? { said } : { quote: said }}
        label={due && <WorkDetailDue due={due} />}
      />
      <WorklistDetailPane item={item} beside={aside} />
    </>
  );
}
