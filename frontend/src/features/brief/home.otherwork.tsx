// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { useMe } from "../../lib/session";
import { subjectByMargince } from "../../lib/systemdisplay";
import { itemTitle } from "../../lib/worklistcopy";
import { noticeDetail } from "../../lib/worklistreader";
import { detailWords, titleByMargince } from "../../lib/worklistvoice";
import { openQueue } from "./brief.queue";
import { kindWord } from "./home.kind";
import { rowKey, useWhen } from "./home.otherdue";
import { useOtherVerbs } from "./home.otherverbs";
import { HomeRow } from "./home.row";

type WorklistItem = components["schemas"]["WorklistItem"];

/**
 * A row of Other work: its title, its sentence and the verbs it shares with the
 * queue drawer's panel (home.otherverbs.tsx).
 */
export function OtherRow({
  item,
  onHold,
}: Readonly<{
  item: WorklistItem;
  /** Keeps this row mounted while its write is out, so its receipt can show. */
  onHold: (item: WorklistItem, held: boolean) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const due = useWhen()(item, now);
  const show = () => openQueue(rowKey(item));
  const { action, aside } = useOtherVerbs(item, show, onHold);
  const viewer = useMe(false).data?.user;
  const mail = item.source_record?.label;
  const why = item.why?.text;
  const detail =
    item.source === "task" && subjectByMargince(item) && mail?.includes("@")
      ? why?.replace(mail, mail.replace(/\s*\([^()\s]+@[^()\s]+\)/gu, ""))
      : why;
  const title = itemTitle(item, t, locale);
  const served = noticeDetail(item, viewer, t);
  const { said, quote } = served
    ? detailWords(item, served, t)
    : { said: detail, quote: undefined };
  return (
    <HomeRow
      mark="other"
      title={title}
      titleVoice={titleByMargince(item, title)}
      onTitle={show}
      context={t(kindWord(item))}
      sentence={said}
      quote={quote}
      due={due}
      urgent={item.overdue}
      action={action}
      aside={aside}
    />
  );
}

/**
 * The rows, and with them those whose write is still out and which the read no
 * longer lists. A row whose write has not answered stays mounted, because the
 * receipt and the Undo belong to the press that is still waiting.
 */
export function withHeld(
  rows: readonly WorklistItem[],
  held: ReadonlyMap<string, Readonly<{ item: WorklistItem; at: number }>>,
): WorklistItem[] {
  const shown = [...rows];
  const here = new Set(rows.map(rowKey));
  for (const [key, { item, at }] of held) {
    if (!here.has(key))
      shown.splice(Math.min(Math.max(at, 0), shown.length), 0, item);
  }
  return shown;
}
