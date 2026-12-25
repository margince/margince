// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { DealSay } from "../../components/dealsay";
import { DealSummary } from "../../components/dealsummary";
import { DealAction } from "../../components/homedealaction";
import { WhyFrame } from "../../components/whyframe";
import { AppLink } from "../../design-system/applink";
import { FactLine } from "../../design-system/factline";
import { Heading } from "../../design-system/heading";
import { formatElapsed, useNow } from "../../format/now";
import { type Translator, useLocale, useT } from "../../i18n";
import {
  actionText,
  amountOf,
  besideTheTask,
  colleagueNotes,
  dealHref,
  dealStateWord,
  dealWords,
  displayState,
  dueText,
  heldText,
  isUrgent,
  type RowWords,
  readersOwn,
  sourceFacts,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { subjectHref } from "../../lib/worklistcopy";
import { adviceChangeLine, useAdviceChange } from "./home.advicechange";
import { checkLabel } from "./home.check";
import { DealTasks, SentenceMadeBy } from "./home.detail";
import { HomeDial } from "./home.dial";
import { DraftStart, SoftSignalLine } from "./home.draftstart";
import { HomeTaskPane } from "./home.focus";
import { HomeForecast } from "./home.forecast";
import { NotRight } from "./home.notright";
import { PrivateCheck } from "./home.privatecheck";
import type { QueueEntry } from "./home.queue";
import { DealClocks } from "./homedealclocks";

/** Why the deal is listed; the frame goes too when there is nothing to say. */
function DealEvidence({
  deal,
  words,
  task,
}: Readonly<{
  deal: HomeDealRow;
  words: RowWords;
  /** The task the step below draws with its own title, so it is not said here. */
  task: string | undefined;
}>) {
  const cites = task !== undefined && deal.source.ref?.id === task;
  const row = cites ? besideTheTask(deal) : deal;
  const say = row ? dealWords(row, words.t) : {};
  const facts = sourceFacts(deal, words);
  const source = facts.length > 0 && <FactLine facts={facts} />;
  const cited = deal.source.ref
    ? subjectHref({ subject: deal.source.ref })
    : undefined;
  const age = sourceAge(deal, words);
  if (!say.said && !say.plain && !say.quote && !source && !age) return null;
  return (
    <WhyFrame plain>
      <DealSay
        words={say}
        meta={
          (source || age) && (
            <>
              {source && (
                <div>
                  {cited ? <AppLink href={cited}>{source}</AppLink> : source}
                </div>
              )}
              {age && <div>{age}</div>}
            </>
          )
        }
      />
    </WhyFrame>
  );
}

// A meeting's own time is when it starts, not when the evidence arrived.
// A booked meeting is dated by its booking; an unbooked one has no age.
function sourceAge(deal: HomeDealRow, words: RowWords): string | undefined {
  const { source } = deal;
  const meeting =
    source.kind === "meeting" || source.activity_kind === "meeting";
  const at = source.booked_at ?? (meeting ? undefined : source.at);
  if (!at || source.kind === "none") return undefined;
  const since = words.now - new Date(at).getTime();
  if (since < 0) return undefined;
  return words.t("home.focus.sourceAge", {
    age: formatElapsed(since, words.t, words.locale),
  });
}

type DealFocusProps = Readonly<{
  queue?: readonly QueueEntry[];
  entry: Extract<QueueEntry, { kind: "deal" }>;
  mailed: boolean;
  onDial: () => void;
  onOpenTask: (id: string) => void;
  onStartDraft?: (generate: boolean) => void;
}>;
/** The reader's own open task behind the deal, which the step draws in full. */
function ownTask(
  { deal, task: item, reviewAction }: DealFocusProps["entry"],
  viewer: string | undefined,
) {
  const action = deal.action;
  return reviewAction !== "check" &&
    action?.kind === "open_task" &&
    action.task_id &&
    !action.follow_up_move &&
    viewer &&
    item?.owner?.kind === "user" &&
    item.owner.id === viewer
    ? { id: action.task_id, item }
    : undefined;
}

function DealStep({
  queue,
  entry,
  mailed,
  onDial,
  onOpenTask,
  onStartDraft,
}: DealFocusProps) {
  const t = useT();
  const viewer = useViewerId();
  const { deal } = entry;
  if (mailed) return null;
  if (entry.reviewAction === "check")
    return <PrivateCheck row={deal} queue={queue} onOpenTask={onOpenTask} />;
  const task = ownTask(entry, viewer);
  if (task)
    return (
      <HomeTaskPane
        activityId={task.id}
        entry={{
          kind: "other",
          key: entry.key,
          item: task.item,
          at: entry.at,
        }}
      />
    );
  if (deal.action?.kind === "create_task" && readersOwn(deal))
    return (
      <div className="home-verbs">
        <DealTasks key={deal.id} row={deal} open={onOpenTask} />
      </div>
    );

  const draftStart =
    onStartDraft && mayAct(deal, "email", t) ? onStartDraft : undefined;
  const dialled =
    deal.action?.kind === "call" && deal.contact?.call.permitted
      ? deal.contact
      : undefined;
  if (draftStart) return <DraftStart deal={deal} onStart={draftStart} />;
  return (
    <div className="home-focus-call">
      <HomeDial
        phone={dialled?.phone}
        label={actionText(deal, t)}
        record={dialled && { entityType: "contact", entityId: dialled.id }}
        onDial={onDial}
        otherwise={
          <DealAction
            row={deal}
            className="home-main"
            onOpen={() => undefined}
            onOpenTask={onOpenTask}
            draftFilled
          />
        }
      />
    </div>
  );
}
function DealHelp({ entry, mailed }: DealFocusProps) {
  const t = useT();
  const { deal } = entry;
  const plans =
    !mailed &&
    entry.reviewAction !== "check" &&
    deal.action?.kind === "create_task" &&
    readersOwn(deal);
  const dismisses = Boolean(deal.recommendation_id) && !deal.not_right;
  return (
    <>
      {plans && <p className="t-caption">{t("home.focus.planHelp")}</p>}
      {dismisses && <p className="t-caption">{t("home.focus.notRightHelp")}</p>}
    </>
  );
}
export function DealFocus(props: DealFocusProps) {
  const { entry } = props;
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const viewer = useViewerId();
  const words = { t, locale, zone, now };
  const { deal } = entry;
  const amount = amountOf(deal, locale);
  const held =
    entry.reviewAction === "check" ? undefined : heldText(deal, words);
  const due = dueText(deal, words);
  const updated = useAdviceChange(deal);
  const updatedLine = updated
    ? adviceChangeLine(deal, t, locale, zone)
    : undefined;
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">
          <span className="home-chip" data-mark={displayState(deal)}>
            {entry.reviewAction === "check"
              ? checkLabel(deal, t)
              : dealStateWord(deal, t)}
          </span>
          {deal.company?.name}
          {deal.new_since_brief && (
            <span className="home-row-new">{t("home.row.new")}</span>
          )}
          {deal.unchanged_since_brief && (
            <span className="home-row-new">{t("home.row.unchanged")}</span>
          )}
        </span>
        {due && (
          <span data-urgent={isUrgent(deal, now) ? "" : undefined}>{due}</span>
        )}
      </div>
      <div className="home-focus-title">
        <Heading size="large" as="h2" tabIndex={-1}>
          <AppLink href={dealHref(deal)}>{deal.name}</AppLink>
        </Heading>
        {amount?.kind === "amount" && (
          <span className="home-focus-amount t-num">{amount.text}</span>
        )}
      </div>
      {updatedLine && (
        <p className="home-focus-source t-caption" role="status">
          {updatedLine}
        </p>
      )}
      <DealEvidence
        deal={deal}
        words={words}
        task={props.mailed ? undefined : ownTask(entry, viewer)?.id}
      />
      <DealSummary id={deal.id} />
      <HomeForecast row={deal} />
      {colleagueNotes(deal, words).map((note) => (
        <p key={note.text} className="home-focus-source t-caption">
          {note.text}
        </p>
      ))}
      <SoftSignalLine row={deal} />
      <div className="home-focus-go">
        <DealStep {...props} />
        <DealClocks row={deal} />
        {held && <p className="home-row-held">{held}</p>}
        <NotRight row={deal} />
        <DealHelp {...props} />
        <SentenceMadeBy row={deal} />
      </div>
    </>
  );
}

/** Whether the row asks this reader for the action, and it is drawn. */
export function mayAct(
  deal: HomeDealRow,
  kind: "call" | "email",
  t: Translator,
): boolean {
  return (
    deal.action?.kind === kind &&
    deal.reader_role !== "viewer" &&
    actionText(deal, t) !== undefined
  );
}
