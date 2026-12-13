// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ChevronLeft } from "lucide-react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { approvalHref } from "../../lib/approvalhref";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle, subjectHref } from "../../lib/worklistcopy";
import { DealAction } from "./home.dealaction";
import {
  amountOf,
  colleagueNotes,
  dueText,
  heldText,
  isUrgent,
  sourceText,
  stateWord,
  whenText,
} from "./home.dealrow";
import { kindWord } from "./home.kind";
import { useWhen } from "./home.otherdue";
import type { Commitment, QueueEntry } from "./home.queue";

type WorklistItem = components["schemas"]["WorklistItem"];

type Props = Readonly<{
  entry: QueueEntry;
  onBack: () => void;
  onOpenTask: (id: string) => void;
}>;

/** The selected item: who and what, the sentence Margince wrote, its source, the main action. */
export function HomeFocus({ entry, onBack, onOpenTask }: Props) {
  const t = useT();
  return (
    <div className="home-focus-body">
      <button
        type="button"
        className="link-button home-focus-back"
        onClick={onBack}
      >
        <ChevronLeft aria-hidden="true" />
        {t("home.drawer.queue")}
      </button>
      {entry.kind === "deal" ? (
        <DealFocus entry={entry} onOpenTask={onOpenTask} />
      ) : (
        <OtherFocus entry={entry} onOpenTask={onOpenTask} />
      )}
    </div>
  );
}

function DealFocus({
  entry,
  onOpenTask,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "deal" }>;
  onOpenTask: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const words = { t, locale, zone, now };
  const { deal } = entry;
  const amount = amountOf(deal, locale);
  const source = sourceText(deal, words);
  const cited = deal.source.ref
    ? subjectHref({ subject: deal.source.ref })
    : undefined;
  const held = heldText(deal, words);
  const due = dueText(deal, words);
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">
          <span className="home-chip" data-mark={deal.state}>
            {stateWord(deal.state, t)}
          </span>
          {deal.company?.name}
          {deal.new_since_brief && (
            <span className="home-row-new">{t("home.row.new")}</span>
          )}
        </span>
        {due && (
          <span data-urgent={isUrgent(deal, now) ? "" : undefined}>{due}</span>
        )}
      </div>
      <div className="home-focus-title">
        <Heading size="large" as="h2">
          {deal.name}
        </Heading>
        {amount?.kind === "amount" && (
          <span className="home-focus-amount t-num">{amount.text}</span>
        )}
      </div>
      <p className="home-focus-say">{deal.sentence.text}</p>
      {source && (
        <p className="home-focus-source t-caption">
          {cited ? <AppLink href={cited}>{source}</AppLink> : source}
        </p>
      )}
      {colleagueNotes(deal, words).map((note) => (
        <p key={note.text} className="home-focus-source t-caption">
          {note.text}
        </p>
      ))}
      <div className="home-focus-go">
        <DealAction
          row={deal}
          className="home-main"
          onOpen={() => undefined}
          onOpenTask={onOpenTask}
        />
        {held && <p className="home-row-held">{held}</p>}
      </div>
    </>
  );
}

function OtherFocus({
  entry,
  onOpenTask,
}: Readonly<{
  entry: Extract<QueueEntry, { kind: "other" }>;
  onOpenTask: (id: string) => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const now = useNow(60_000);
  const { item } = entry;
  const due = useWhen()(item, now);
  const decides = item.source === "approval" && item.actions.includes("decide");
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">{t(kindWord(item))}</span>
        {due && <span data-urgent={item.overdue ? "" : undefined}>{due}</span>}
      </div>
      <div className="home-focus-title">
        <Heading size="large" as="h2">
          {itemTitle(item, t, locale)}
        </Heading>
      </div>
      {(item.detail ?? item.why?.text) && (
        <p className="home-focus-say">{item.detail ?? item.why?.text}</p>
      )}
      <div className="home-focus-go">
        {decides ? (
          <AppLink
            className="btn btn-primary home-main"
            href={approvalHref(item.id)}
          >
            {t("home.other.review")}
          </AppLink>
        ) : item.source === "task" ? (
          <Button
            variant="primary"
            className="home-main"
            onClick={() => onOpenTask(item.id)}
          >
            {t("home.other.open")}
          </Button>
        ) : null}
      </div>
    </>
  );
}

type Words = Parameters<typeof whenText>[2];

/** The title and the time of the next commitment. */
function commitmentWords(
  next: Commitment,
  words: Words,
  whenOther: (item: WorklistItem, now: number) => string | undefined,
): Readonly<{ title: string; when: string }> {
  const { deal, item } = next;
  if (deal) {
    const due = deal.due;
    return {
      title: deal.name,
      when: due ? whenText(due.at, due.has_time, words) : "",
    };
  }
  if (!item) return { title: "", when: "" };
  return {
    title: itemTitle(item, words.t, words.locale),
    when: whenOther(item, words.now) ?? "",
  };
}

/** An empty queue says what comes next, and says "all clear" only when every source answered. */
export function HomeNothingDue({
  next,
  answered,
}: Readonly<{ next: Commitment | undefined; answered: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const whenOther = useWhen();
  const words = next
    ? commitmentWords(next, { t, locale, zone, now }, whenOther)
    : null;
  return (
    <div className="home-focus-empty">
      <Heading size="large" as="h2">
        {answered && !next
          ? t("home.drawer.allClear")
          : t("home.drawer.nothingNow")}
      </Heading>
      {words && (
        <p className="home-focus-say">{t("home.drawer.next", words)}</p>
      )}
      {!answered && (
        <p className="home-focus-say">{t("home.sentence.unread")}</p>
      )}
    </div>
  );
}
