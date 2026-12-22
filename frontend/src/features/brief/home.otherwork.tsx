// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { useNow } from "../../format/now";
import { type Translator, useLocale, useT } from "../../i18n";
import { useMe } from "../../lib/session";
import { subjectByMargince } from "../../lib/systemdisplay";
import { itemTitle, type Viewer } from "../../lib/worklistcopy";
import { noticeDetail } from "../../lib/worklistreader";
import { openQueue } from "./brief.queue";
import { kindWord } from "./home.kind";
import { rowKey, useWhen } from "./home.otherdue";
import { useOtherVerbs } from "./home.otherverbs";
import { HomeRow } from "./home.row";

type WorklistItem = components["schemas"]["WorklistItem"];

/** The sentence under a row's title: what the notice says, or why the task exists. */
export function otherSentence(
  item: WorklistItem,
  viewer: Viewer | undefined,
  t: Translator,
): string | undefined {
  const mail = item.source_record?.label;
  const why = item.why?.text;
  const generated = item.source === "task" && subjectByMargince(item);
  return (
    noticeDetail(item, viewer, t) ??
    (generated && mail?.includes("@")
      ? why?.replace(mail, mail.replace(/\s*\([^()\s]+@[^()\s]+\)/gu, ""))
      : why)
  );
}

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
  const generated = item.source === "task" && subjectByMargince(item);
  return (
    <HomeRow
      mark="other"
      title={itemTitle(item, t, locale)}
      titleVoice={generated}
      onTitle={show}
      context={t(kindWord(item))}
      sentence={otherSentence(item, viewer, t)}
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
