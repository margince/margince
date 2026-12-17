// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { useClipboardCopy } from "../../design-system/clipboardcopy";
import { useT } from "../../i18n";
import { dealHref } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { colleague } from "./home.check";
import { DealTasks } from "./home.detail";
import type { QueueEntry } from "./home.queue";

function CopyCheck({
  rows,
  label,
}: Readonly<{ rows: HomeDealRow[]; label: string }>) {
  const t = useT();
  const copy = useClipboardCopy(
    rows.map((row) => `${row.name}\n${row.sentence.text}`).join("\n\n"),
    {
      copy: label,
      copied: t("daily.check.copied"),
      remedy: t("daily.check.failed"),
    },
  );
  return (
    <>
      <Button onClick={copy.copy}>{copy.label}</Button>
      {copy.notice}
    </>
  );
}

export function PrivateCheck({
  row,
  queue,
  onOpenTask,
}: Readonly<{
  row: HomeDealRow;
  queue?: readonly QueueEntry[];
  onOpenTask: (id: string) => void;
}>) {
  const t = useT();
  const who = colleague(row);
  const related =
    who &&
    queue?.find(
      (entry) =>
        entry.kind === "deal" &&
        entry.reviewAction === "check" &&
        entry.deal.id !== row.id &&
        colleague(entry.deal)?.id === who.id,
    );
  return (
    <>
      <div className="form-actions">
        <AppLink href={dealHref(row)}>{t("compose.why.openDeal")}</AppLink>
        {row.sentence.text.trim() && (
          <CopyCheck rows={[row]} label={t("daily.check.copy")} />
        )}
        <DealTasks key={row.id} row={row} open={onOpenTask} check />
      </div>
      {related?.kind === "deal" && (
        <div>
          <AppLink href={dealHref(related.deal)}>{related.deal.name}</AppLink>
          <p className="t-voice-lead">{related.deal.sentence.text}</p>
          <CopyCheck rows={[row, related.deal]} label={t("daily.check.both")} />
        </div>
      )}
    </>
  );
}
