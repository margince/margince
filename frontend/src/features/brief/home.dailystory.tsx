// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { dealTool } from "../../components/homedealaction";
import { AppLink } from "../../design-system/applink";
import { SheetStory } from "../../design-system/sheetstory";
import { calendarDaysUntil } from "../../format/daysuntil";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { approvalHref } from "../../lib/approvalhref";
import {
  actionText,
  amountOf,
  dealHref,
  dueText,
  heldText,
  lateText,
  ownerText,
  type RowWords,
  readersOwn,
  sourceParts,
  sourceText,
  stateWord,
  whenText,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useMailsOut } from "../../lib/mailsending";
import { useRecordFocusCard } from "../../lib/recordfocuscard";
import { useViewerZone } from "../../lib/viewerzone";
import { itemTitle } from "../../lib/worklistcopy";
import { openWithTool } from "../../lib/worklistrouting";
import { openQueue } from "./brief.queue";
import { taskFocusOf } from "./home.detail";
import { dealQueueKey } from "./home.glance";
import { kindWord } from "./home.kind";
import { isFullRow } from "./home.model";
import { rowKey, useWhen } from "./home.otherdue";
import type { QueueEntry } from "./home.queue";
import { sheetWords } from "./home.sheetwords";
import { useFresh } from "./home.since";
import { leadTool, leadVerb } from "./homeleadaction";
import {
  type HomeLeadRow,
  leadDueText,
  leadMark,
  leadSentence,
  leadSourceText,
  replyOverdue,
} from "./homeleadrow";

type WorklistItem = components["schemas"]["WorklistItem"];

/** Where a story stands: the lead and its seconds in the centre, a brief in a side section. */
export type StorySize = "lead" | "secondary" | "brief";

type Parts = Omit<Parameters<typeof SheetStory>[0], "size" | "body">;

function useWords(): RowWords {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  return { t, locale, zone, now };
}

const joined = (...parts: readonly (string | null | undefined)[]) =>
  parts.filter(Boolean).join(" · ") || undefined;

/** A kicker's words, parted by a middle dot; a record's name keeps its own direction. */
function kickerOf(
  word: string | undefined,
  name?: string | null,
  rest?: string,
): ReactNode {
  if (!name) return joined(word, rest);
  return (
    <>
      {word && `${word} · `}
      <bdi>{name}</bdi>
      {rest && ` · ${rest}`}
    </>
  );
}

/** "New" on a story whose record changed since the reader last looked. */
function useNews(key: string): string | undefined {
  const t = useT();
  return useFresh(key) ? t("home.since.new") : undefined;
}

/** A lead whose attempt is due says when, not "Scheduled": it needs the reader today. */
function leadKickerWord(row: HomeLeadRow, words: RowWords): string {
  const mark = leadMark(row);
  const at = row.next_attempt?.at;
  if (row.state !== "attempt_due" || !at) return stateWord(mark, words.t);
  const days = calendarDaysUntil(at, words.zone, new Date(words.now));
  if (days < 0) return words.t("home.lead.kicker.overdue");
  if (days === 0) return words.t("home.lead.kicker.dueToday");
  return stateWord(mark, words.t);
}

/** A story at its size. Only the lead carries the record's readings, and a brief keeps to its kicker, headline, deck and dateline. */
function Story({
  size,
  readings,
  parts,
}: Readonly<{ size: StorySize; readings?: ReactNode; parts: Parts }>) {
  if (size === "lead") {
    return <SheetStory size="lead" body={readings} {...parts} />;
  }
  if (size === "secondary") {
    return <SheetStory size="secondary" {...parts} />;
  }
  return (
    <SheetStory size="brief" {...parts} byline={undefined} action={undefined} />
  );
}

/** The closing verb: its label, and the pointer that says it leads on. */
function Verb({
  label,
  title,
  onPress,
  href,
}: Readonly<{
  label: string;
  title: string;
  onPress?: () => void;
  href?: string;
}>) {
  const t = useT();
  const named = t("home.row.verbFor", { verb: label, title });
  const words = `${label} ▸`;
  if (href !== undefined) {
    return (
      <AppLink className="quiet-link" href={href} aria-label={named}>
        {words}
      </AppLink>
    );
  }
  return (
    <button
      type="button"
      className="quiet-link"
      aria-label={named}
      onClick={onPress}
    >
      {words}
    </button>
  );
}

/** The record's readings under the lead, as one paragraph; its history stays in the drawer. */
function Readings({
  kind,
  id,
}: Readonly<{ kind: "deal" | "lead" | "contact"; id: string }>) {
  const focus = useRecordFocusCard();
  return focus?.({ kind, id, part: "prose" }) ?? null;
}

/**
 * An overdue task's words end in " · N days late"; only that phrase takes the
 * danger ink, so it is set apart from the date before it.
 */
function lateSplit(
  due: string | undefined,
  overdue: boolean,
  late: string,
): Readonly<{ when?: string; late?: string }> {
  if (!overdue) return { when: due };
  const cut = due?.lastIndexOf(" · ") ?? -1;
  if (!due || cut < 0) return { when: due, late };
  return { when: due.slice(0, cut), late: due.slice(cut + 3) };
}

/** Who and what the deal's sentence came from; a party that has a page links to it. */
function DealSource({
  row,
  words,
  onOpenActivity,
}: Readonly<{
  row: HomeDealRow;
  words: RowWords;
  onOpenActivity: (id: string) => void;
}>) {
  const parts = sourceParts(row, words);
  if (!parts) return sourceText(row, words) ?? null;
  const { activity, href, party } = parts;
  return (
    <>
      {href && <AppLink href={href}>{party}</AppLink>}
      {!href && activity && (
        <button
          type="button"
          className="link-button"
          onClick={() => onOpenActivity(activity)}
        >
          {party}
        </button>
      )}
      {!href && !activity && party}
      {parts.rest && ` · ${parts.rest}`}
    </>
  );
}

/** The seller's own due and how late it is; Margince's own next look stays in the drawer. */
function dealDue(row: HomeDealRow, words: RowWords) {
  const { due } = row;
  if (!due) return {};
  if (!isFullRow(row.state)) {
    return { when: whenText(due.at, due.has_time, words) };
  }
  if (due.owner === "margince") return {};
  return {
    when: dueText(row, words),
    late: due.window_passed ? undefined : lateText(due.at, due.has_time, words),
  };
}

export function DealStory({
  row,
  size,
  finished,
  selected,
  onOpenActivity,
}: Readonly<{
  row: HomeDealRow;
  size: StorySize;
  finished?: boolean;
  selected?: boolean;
  onOpenActivity: (id: string) => void;
}>) {
  const words = useWords();
  const { t, locale } = words;
  const mails = useMailsOut();
  const amount = amountOf(row, locale);
  const money =
    amount?.kind === "masked" ? t("home.amount.masked") : amount?.text;
  const due = dealDue(row, words);
  // A row the drawer's queue leaves out (no permitted channel, or a colleague's
  // deal on the reader's account) opens its page.
  const queued =
    !isFullRow(row.state) ||
    (readersOwn(row) && (row.counts_for_today || !row.action));
  const show = () => openQueue(dealQueueKey(row));
  const current = selected ? ({ "aria-current": "true" } as const) : {};
  const name = <bdi>{sheetWords(row.name)}</bdi>;
  const headline = queued ? (
    <button type="button" onClick={show} {...current}>
      {name}
    </button>
  ) : (
    <AppLink href={dealHref(row)} {...current}>
      {name}
    </AppLink>
  );
  const news = useNews(`deal:${row.id}`);
  const verb = actionText(row, t);
  const checking = mails.get(row.id) === "checking";
  const held = checking
    ? t("compose.checkingSent")
    : readersOwn(row)
      ? heldText(row, words)
      : undefined;
  const press =
    verb && queued && !checking ? (
      <Verb
        label={verb}
        title={row.name}
        onPress={() => openWithTool(show, dealTool(row))}
      />
    ) : undefined;
  return (
    <Story
      size={size}
      readings={<Readings kind="deal" id={row.id} />}
      parts={{
        finished,
        mark: row.state,
        news,
        kicker: kickerOf(
          stateWord(row.state, t),
          row.company?.name,
          ownerText(row, t),
        ),
        headline,
        deck: row.sentence.text,
        byline: (
          <span>
            <DealSource
              row={row}
              words={words}
              onOpenActivity={onOpenActivity}
            />
          </span>
        ),
        dateline: joined(due.when, money),
        late: due.late,
        action:
          press || held ? (
            <>
              {press}
              {held && <span className="home-daily-held">{held}</span>}
            </>
          ) : undefined,
      }}
    />
  );
}

export function LeadStory({
  row,
  size,
  finished,
}: Readonly<{
  row: HomeLeadRow;
  size: StorySize;
  finished?: boolean;
}>) {
  const words = useWords();
  const { t, now } = words;
  const mark = leadMark(row);
  const show = () => openQueue(`lead:${row.id}`);
  const due = leadDueText(row, words);
  const overdue = replyOverdue(row, now);
  const news = useNews(`lead:${row.id}`);
  return (
    <Story
      size={size}
      readings={<Readings kind="lead" id={row.id} />}
      parts={{
        finished,
        mark,
        news,
        kicker: kickerOf(
          leadKickerWord(row, words),
          row.company,
          row.unassigned ? t("home.lead.unassigned") : undefined,
        ),
        headline: (
          <button type="button" onClick={show}>
            <bdi>{sheetWords(row.name)}</bdi>
          </button>
        ),
        deck: leadSentence(row, t),
        byline: leadSourceText(row, t),
        dateline: overdue ? undefined : due,
        late: overdue ? due : undefined,
        action: (
          <Verb
            label={leadVerb(row, t)}
            title={row.name}
            onPress={() => openWithTool(show, leadTool(row))}
          />
        ),
      }}
    />
  );
}

export function OtherStory({
  item,
  size,
  finished,
}: Readonly<{
  item: WorklistItem;
  size: StorySize;
  finished?: boolean;
}>) {
  const words = useWords();
  const { t, locale, now } = words;
  const record = taskFocusOf(item);
  const due = lateSplit(
    useWhen()(item, now),
    !!item.overdue,
    t("home.due.late"),
  );
  // The kicker names the record, so the headline does not name it again.
  const title = itemTitle(
    item,
    t,
    locale,
    !!record?.label && record.label === item.subject?.label,
  );
  const show = () => openQueue(rowKey(item));
  const decides = item.source === "approval" && item.actions.includes("decide");
  const news = useNews(rowKey(item));
  return (
    <Story
      size={size}
      readings={record && <Readings kind={record.kind} id={record.id} />}
      parts={{
        finished,
        news,
        kicker: kickerOf(t(kindWord(item)), record?.label),
        headline: (
          <button type="button" onClick={show}>
            <bdi>{sheetWords(title)}</bdi>
          </button>
        ),
        deck: item.detail ?? item.why?.text,
        dateline: due.when,
        late: due.late,
        action: decides ? (
          <Verb
            label={t("home.other.review")}
            title={title}
            href={approvalHref(item.id)}
          />
        ) : (
          <Verb label={t("home.other.open")} title={title} onPress={show} />
        ),
      }}
    />
  );
}

/** One entry of the Worklist's queue as a story of the front page. */
export function QueueStory({
  entry,
  size,
  finished,
  selected,
  onOpenActivity,
}: Readonly<{
  entry: QueueEntry;
  size: StorySize;
  finished?: boolean;
  /** The deal a mailed link points at. */
  selected?: boolean;
  onOpenActivity: (id: string) => void;
}>) {
  if (entry.kind === "deal") {
    return (
      <DealStory
        row={entry.deal}
        size={size}
        finished={finished}
        selected={selected}
        onOpenActivity={onOpenActivity}
      />
    );
  }
  if (entry.kind === "lead") {
    return <LeadStory row={entry.lead} size={size} finished={finished} />;
  }
  return <OtherStory item={entry.item} size={size} finished={finished} />;
}
