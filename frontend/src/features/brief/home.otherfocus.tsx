// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { DealSay } from "../../components/dealsay";
import { useItemHead } from "../../components/itemhead";
import { WorkDetailDue, WorkDetailHead } from "../../components/workdetail";
import { useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import type { DealWords } from "../../lib/homedealrow";
import type { WorklistItem } from "../../lib/worklisttypes";
import { titleByMargince } from "../../lib/worklistvoice";
import { entryWait, useWorkWords } from "../../lib/workrow";
import { itemTime } from "../../lib/worktime";
import { Quiet } from "./brief.deferred";
import { loadTaskPanes } from "./home.focus";
import { kindWord } from "./home.kind";
import { useWhen } from "./home.otherdue";
import { useOtherVerbs } from "./home.otherverbs";
import type { QueueEntry } from "./home.queue";

const WorklistDetailPane = lazy(
  async () => ({ default: (await loadTaskPanes()).WorklistDetailPane }),
  "complete",
  Quiet,
);

// A legal duty is a fact, and a typed title is somebody's own words.
function titleWords(
  item: WorklistItem,
  title: string,
  said: string | undefined,
): DealWords {
  if (item.source === "notice_case") return { plain: said };
  return titleByMargince(item, title) ? { said } : { quote: said };
}

/** A row that is no deal, lead or task: its record, why now, then its own detail. */
export function OtherItemFocus({
  entry,
}: Readonly<{ entry: Extract<QueueEntry, { kind: "other" }> }>) {
  const words = useWorkWords();
  const t = useT();
  const { item } = entry;
  const when = useWhen()(item, words.now);
  // A quiet deal's date is its close, and its time counts the silence.
  const time =
    item.due_at && item.source !== "deal_at_risk"
      ? itemTime(item, words)
      : undefined;
  const { aside } = useOtherVerbs(item, () => {});
  // The other kinds are what the list's heading says; a notice has kinds of its own.
  const { head, title, who } = useItemHead(
    item,
    item.source === "notice" ? t(kindWord(item)) : undefined,
  );
  const wait = entryWait(entry, words);
  // The list's own clock where it draws one, else a date that is no deadline.
  const due =
    wait ??
    (time && { text: time.spoken, late: time.late === true }) ??
    (when ? { text: when, late: item.overdue === true } : undefined);
  // An open message carries its own subject.
  const said =
    title !== who && !(wait && item.email_summary) ? title : undefined;
  return (
    <>
      <WorkDetailHead {...head} />
      <DealSay
        words={titleWords(item, title, said)}
        label={due && <WorkDetailDue due={due} />}
      />
      <WorklistDetailPane item={item} beside={aside} />
    </>
  );
}
