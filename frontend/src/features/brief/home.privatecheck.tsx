// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Button, Textarea } from "../../design-system/atoms";
import { useClipboardCopy } from "../../design-system/clipboardcopy";
import { type Translator, useT } from "../../i18n";
import { openDealTab } from "../../lib/dealtab";
import { dealHref, readersOwn } from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { conciseDealName } from "./daily.pipeline";
import { colleague } from "./home.check";
import { DealTasks } from "./home.detail";
import type { QueueEntry } from "./home.queue";

function question(row: HomeDealRow, name: string, t: Translator) {
  const deal = conciseDealName(row.name);
  if (row.sentence.made_by === "model") {
    const question = row.sentence.text
      .split("\n", 2)[1]
      ?.trim()
      .match(/^[“"„«]([^“”"„«»]+\?)[”"“»]/u)?.[1];
    if (question) return [deal, question.trim()].join(" — ");
  }
  const task = row.source.task_title?.trim();
  if (task && row.source.task_assignee_id)
    return t("daily.check.task", { name, deal, task });
  return t("daily.check.question", { name, deal });
}

function CopyCheck({ text, label }: Readonly<{ text: string; label: string }>) {
  const t = useT();
  const copy = useClipboardCopy(text, {
    copy: label,
    copied: t("daily.check.copied"),
    remedy: t("daily.check.failed"),
  });
  if (!text) return null;
  return (
    <div>
      <Button disabled={copy.pending} onClick={copy.copy}>
        {copy.label}
      </Button>
      {copy.notice}
    </div>
  );
}

function Questions({
  draft,
  row,
  open,
  related,
  second,
}: Readonly<{
  row: HomeDealRow;
  open: (id: string) => void;
  draft: string;
  related?: HomeDealRow;
  second?: string;
}>) {
  const t = useT();
  const [text, setText] = useState(draft);
  const [extra, setExtra] = useState(second ?? "");
  return (
    <>
      <Textarea
        aria-label={t("daily.check.copy")}
        value={text}
        onChange={(e) => setText(e.currentTarget.value)}
      />
      <CopyCheck text={text.trim()} label={t("daily.check.copy")} />
      <div className="home-verbs">
        <DealTasks row={row} open={open} check question={text.trim()} />
      </div>
      {related && second && (
        <div>
          <AppLink href={dealHref(related)}>{related.name}</AppLink>
          <Textarea
            aria-label={t("daily.check.both")}
            value={extra}
            onChange={(e) => setExtra(e.currentTarget.value)}
          />
          <CopyCheck
            text={
              text.trim() && extra.trim()
                ? [text.trim(), extra.trim()].join("\n\n")
                : ""
            }
            label={t("daily.check.both")}
          />
        </div>
      )}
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
  const draft = who && question(row, who.name, t);
  const related =
    who &&
    queue?.find(
      (entry) =>
        entry.kind === "deal" &&
        entry.reviewAction === "check" &&
        entry.deal.id !== row.id &&
        colleague(entry.deal)?.id === who.id,
    );
  const other = related?.kind === "deal" ? related.deal : undefined;
  const second = other && who ? question(other, who.name, t) : undefined;
  return (
    <>
      {!draft && (
        <div className="home-verbs">
          <Button onClick={() => openDealTab(row.id, "history")}>
            {t("daily.check.history")}
          </Button>
          <DealTasks
            key={row.id}
            row={row}
            open={onOpenTask}
            check={!readersOwn(row)}
          />
        </div>
      )}
      {draft && (
        <Questions
          key={JSON.stringify([row.id, draft, other?.id, second])}
          row={row}
          open={onOpenTask}
          draft={draft}
          related={other}
          second={second}
        />
      )}
    </>
  );
}
