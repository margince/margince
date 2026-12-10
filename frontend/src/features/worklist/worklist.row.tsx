// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useContext } from "react";
import { MayBeDone } from "../../components/maybedone";
import { subjectChipped } from "../../components/taskmeta";
import { TaskNextStepsPending } from "../../components/tasknextsteps";
import { Badge } from "../../design-system/atoms";
import { PanelRow } from "../../design-system/panel";
import { QuietVerbs } from "../../design-system/verbvolume";
import { useLocale, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { isUnprepared } from "../../lib/meetingreadiness";
import { useMe } from "../../lib/session";
import { askedReason, askSentence, saysOpen } from "../../lib/worklistask";
import {
  briefContextTitle,
  briefSubjectLabel,
  dealFactsText,
  itemTitle,
  partyName,
  phrasedReasons,
  readerTask,
  reasonText,
  rowHref,
  saysReadOnly,
  subjectHref,
  whenText,
} from "../../lib/worklistcopy";
import { emailNamesRow } from "../../lib/worklistemailrow";
import { conditionOf, eyebrowKeyFor } from "../../lib/worklisteyebrow";
import { cardLine, useHappenedClock } from "../../lib/worklisthappened";
import { useBriefAnswer, withFoldedBrief } from "./worklist.briefverbs";
import {
  BusinessReplyLine,
  businessReplyTitle,
} from "./worklist.businessreply";
import { DepartedOwnerCaption } from "./worklist.departedowner";
import {
  OneRowWrite,
  PutDownByThumb,
  useRowPutDown,
} from "./worklist.dispositions";
import { PromiseEmailLine, WaitingEmailLine } from "./worklist.emailtitle";
import { hostText } from "./worklist.meetingparties";
import { useRowSource } from "./worklist.noticesource";
import { lastTouch } from "./worklist.pane";
import { isPinned } from "./worklist.pinmark";
import { type WorklistItem, worklistKey } from "./worklist.queries";
import { noticeDetail, sharedResponsibility } from "./worklist.reader";
import { PromiseRecipients } from "./worklist.recipients";
import {
  aboutRecord,
  shapedReadings,
  touchOf,
  useListed,
} from "./worklist.row.captions";
import { CompactRowLine, type RowReadings } from "./worklist.row.compact";
import { FoldsEqualVerbs, RowActs } from "./worklist.rowverbs";
import "./worklist.row.css";
import { useViewerZone } from "../../lib/viewerzone";
import { PreparationNote } from "./worklist.ready";
import {
  type RowPlacement,
  RowProposal,
  rowAnswer,
} from "./worklist.row.answer";
import { Rank, RowLead, RowText, titleLinks } from "./worklist.row.cells";
import { RowTaskStep } from "./worklist.rowstep";

// Preserve server order while naming each group member once.
function namedMembers(item: WorklistItem): string[] {
  return [...new Set(item.batch?.sample ?? [])];
}

export { OneRowWrite };

/**
 * Done for a card that draws its own tick. Inside `OneRowWrite` it shares the
 * row's write, so the tick and the row's verbs cannot write twice.
 */
export function useRowDone(item: WorklistItem) {
  const write = useRowPutDown(item);
  return {
    offered: write.offered.includes("handled"),
    pending: write.writing?.disposition === "handled",
    done: () => write.put("handled"),
  };
}

/**
 * How much of the row is drawn, and what each density owes.
 *
 * A DISCRIMINATED PAIR rather than one optional `position`, because the rank is
 * required by the default density and refused by the compact one — a plain
 * optional would let a Worklist caller forget it and lose the digit silently,
 * which is the shape of failure a gate cannot see. This one the compiler sees.
 */
type RowDensity =
  | Readonly<{
      density?: undefined;
      /** Where this row sits in the day's order, drawn as the rank. */
      position: number;
    }>
  | Readonly<{
      /**
       * ONE LINE per row: no rank, the title carrying the link, the captions
       * beside it, and everything else one press away
       * (worklist.row.compact.tsx). For a surface that OPENS with a prefix of
       * the queue and goes on to something else.
       */
      density: "compact";
      /** Refused: the rank is a column this density does not draw. */
      position?: undefined;
    }>;

export function WorklistRow({
  item,
  position,
  density,
  owner,
  allowPin = true,
  selected,
  onSelect,
  onReview,
  onOpenEmail,
  context,
  verbs,
  menu,
  framed = false,
  quiet = false,
  answerPending = false,
  pick,
  titleEnd,
  underTitle,
  titleMarks = true,
  reason,
}: Readonly<{
  item: WorklistItem;
  /** The row's selection checkbox, drawn beside its rank where the list
   *  offers a bulk verb over the row. */
  pick?: ReactNode;
  /** The way into what this row is ABOUT, drawn among its verbs. The Brief
   *  has no pane beside its list, so its focus rows open a drawer instead. */
  context?: ReactNode;
  /** The surface's own verbs, drawn after the row's answer. */
  verbs?: ReactNode;
  /** Lines the surface adds at the top of the row's menu. */
  menu?: ReactNode;
  /** The card already holds a filled verb, so the row's own is outlined. */
  quiet?: boolean;
  /** Whether the answer fills is still being read, so its place is held. */
  answerPending?: boolean;
  /** Drawn at the end of the title line. */
  titleEnd?: ReactNode;
  /** Drawn under the title's own lines, so it follows them in reading order. */
  underTitle?: ReactNode;
  /** Whether the title line carries its marks; a title set as a headline
   *  leaves them to the chips under it. */
  titleMarks?: boolean;
  /** A framed card's written reason, drawn in place of the stock line. */
  reason?: ReactNode;
  /** A CARD around this row says whose it is, why it is here and where it
   *  stands, so the row withholds those captions and the verb that only
   *  reaches its record. The Brief's card is the only frame there is. */
  framed?: boolean;
  // Whose queue this row is on, empty for the reader's own. It names the
  // contact a reassignment moves work away from. On the reader's own queue
  // that is the reader, whom ReassignForm resolves, so empty is a real state.
  owner: string;
  /** Personal ordering is available on the queue, not the Focus projection. */
  allowPin?: boolean;
  // Whether the pane beside the queue is about this row.
  //
  // BOTH CALLBACKS ARE OPTIONAL, because one surface has no pane. The Brief
  // shows the head of this same queue on the page a rep opens first, and it has
  // no second column to open a row INTO — so passing a no-op would draw a rank
  // button that answers nothing, which is exactly the dead control the comment
  // on that button warns about. Absent means the affordance is not drawn and
  // the rank reads as the number it is.
  selected?: boolean;
  onSelect?: () => void;
  // Where a grouped row is reviewed. Also a filter change the Brief cannot
  // make: it shows a fixed cut and has no filter to move.
  onReview?: () => void;
  // Opens a waiting email. Unlike the pane above, this one is carried by every
  // surface that draws a waiting row, the Brief included: a drawer needs no
  // second column, only a dialog, and the row draws the whole message —
  // sender, subject, preview, access badge. A row that shows a reader the
  // message and refuses to open it teaches them the product does not work.
  // Optional only for a caller that draws no waiting row at all.
  onOpenEmail?: (activityId: string) => void;
}> &
  RowDensity) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  // The due day is the server's bucket, counted on the company's clock (B1),
  // so the day comparison and the due-day text read that clock.
  const companyZone = useCompanyZone();
  const marks = useTitleMarks(item, titleMarks);
  // Inside the drawer a row's record links carry the way back to it.
  const listed = useListed();
  const target = rowHref(item);
  const href = target && listed(target);
  // Open the activity itself without leaving the queue for its linked record.
  const source = useRowSource(item);
  const viewer = useMe(false).data?.user;
  // A queue row says who and when as Home's cards do: in the chip line.
  const chipped = density !== "compact" && !framed;
  const name = framedName(
    readerTask(businessReplyTitle(item, t), viewer, t),
    t,
    locale,
    framed,
    chipped,
  );
  const title = name.title;
  const facts = dealFactsText(item, t, locale, zone);
  const sample = namedMembers(item);
  // The clock this row is racing. A meeting said "starting shortly" whether it
  // began in four minutes or in fifty, and a task said "Overdue" without saying
  // by how long — on the two rows whose whole claim is a moment.
  const when = whenText(item, t, locale, zone, companyZone, new Date());
  // The supporting line, which every source sends as a sentence already.
  const sourceDetail = noticeDetail(item, viewer, t);
  const detail = sourceDetail === item.verdict?.line ? undefined : sourceDetail;
  // The badged reasons are drawn as badges above and left out here, so one
  // meeting does not report the same finding twice in two registers. The when
  // line takes `due_today` the same way when it is drawn: the moment names the
  // hour a rep is racing, and "due today" underneath it is that clock said
  // again in a coarser register.
  // A card's ask already states its leading reason as a sentence.
  const asked = askedReason(item, framed);
  // A row the reader may only read says so first: it is why no verb is drawn.
  const reasons = phrasedReasons(item, when !== null)
    .filter((reason) => reason.kind !== asked)
    .sort((a, b) => Number(saysReadOnly(b)) - Number(saysReadOnly(a)))
    .map((reason) => reasonText(reason, t, locale, zone, partyName(item)))
    .filter((phrase): phrase is string => phrase !== null);
  // The row says its one current reason; the rest are facts its Details lists.
  const said = [...new Set(reasons)]
    .filter((reason) => reason !== detail && reason !== item.verdict?.line)
    .slice(0, 1);
  // How this row NAMES ITSELF: the canonical email row when there is a message
  // AND somewhere to open it, the title line otherwise. Held as the opener
  // rather than as a flag, so the row cannot be drawn without one — a caller
  // with no drawer keeps the title instead of losing the row's name with it.
  const emailOpener = emailNamesRow(item) ? onOpenEmail : undefined;
  // WHICH RECORD THE ROW IS ABOUT, linked, on the one row that does not link
  // it: a waiting message names its sender as text, where every other title
  // names and links its record (`itemTitle`, `rowHref`). A FRAMED row names it
  // under the row itself (brief.focus.tsx) and withholds this — the frame, not
  // the verb order, because the drawer takes that order with no card around
  // its rows and this line is the only place those facts are said there.
  const about = chipped
    ? undefined
    : framedAbout(item, framed, emailOpener !== undefined, listed);
  const touch = lastTouch(touchOf(item, framed), t, locale, zone);
  const host = hostText(item, viewer?.id, t);
  const responsibility = sharedResponsibility(item, locale, t);
  const pinned = allowPin && isPinned(item);
  // Whether the title line has a mark to show: overdue, a meeting the reader
  // has not confirmed ready, or the reader's pin. They ride on the title line,
  // which is why it is drawn on a row that has no title of its own to draw.
  const badged = item.overdue === true || isUnprepared(item) || pinned;
  // One brief write per row, shared by Act and the two set-asides. The hook
  // registers a mutation and reads nothing, so every row may call it. Two
  // writes would carry two settled flags, and one item could be answered twice.
  const brief = useBriefAnswer(item);
  const answer = heldAnswer(
    withFoldedBrief(rowAnswer(item, brief, quiet), item, brief),
    answerPending,
  );
  const readings: RowReadings = shapedReadings(framed, {
    item,
    ...name,
    href,
    open: source.open,
    sourceUnavailable: source.unavailable,
    when: chipped ? null : when,
    facts,
    said,
    detail,
    sample,
    zone,
    about,
    host,
    touch,
    pinned,
  });
  return (
    <PanelRow
      // A CLASS and not a data attribute: `PanelRow` takes a className and
      // forwards nothing else, and reaching into that primitive to pass one
      // attribute through would make a screen the second author of the house
      // row.
      className={[
        "worklist-row",
        selected ? "worklist-row-selected" : "",
        density === "compact" ? "worklist-row-compact" : "",
      ]
        .filter(Boolean)
        .join(" ")}
    >
      {/* Below the fold the row itself answers the set-aside judgements, whose
          verbs do not fit beside the work at 390px. It wraps the row rather
          than the verbs because the row is what a thumb lands on; above the
          fold it draws its children and nothing else. */}
      <PutDownByThumb item={item}>
        {/* THE RANK IS WHAT THE DENSITY GIVES UP FIRST. It is a claim about
            order, and at one line per row the ordered list already carries
            that claim — so a digit per row spends a column saying again what
            the page says once. `position` is refused in compact rather than
            ignored: see RowDensity. */}
        <RowLead pick={pick}>
          {position !== undefined && (
            <Rank
              position={position}
              title={title}
              selected={selected}
              onSelect={onSelect}
            />
          )}
        </RowLead>
        {/* The one-line density keeps the kind as its lead; every other
            row names it in the chip line. */}
        {density === "compact" && <CompactKind item={item} />}
        <div className="worklist-row-text">
          {/* A waiting EMAIL names itself with the canonical row — the same one
            the timeline draws — so the queue shows the message rather than a
            sentence about it. Everything else keeps the title line it had, and
            the badges below stay on both: they say where the row sits in the
            day, which the email row does not answer. */}
          {emailOpener && <WaitingEmailLine item={item} onOpen={emailOpener} />}
          {/* Not drawn EMPTY. An email row is named by the message above, so
              its title line held nothing at all unless the day had a state to
              put on it — and an empty line still collects the text column's
              interval, which is a stranded gap between the message and the
              facts under it on every waiting row. */}
          {density === "compact" ? (
            // ONE LINE, off the same readings the default column prints. The
            // name is withheld where the message above already carries it.
            <CompactRowLine readings={readings} named={!emailOpener} />
          ) : (
            <RowText
              readings={readings}
              emailOpener={emailOpener}
              badged={badged}
              titleEnd={titleEnd}
              underTitle={underTitle}
              chipped={chipped}
              marks={marks}
            />
          )}
          <BusinessReplyLine item={item} href={href} density={density} />
          <PromiseEmailLine item={item} onOpen={onOpenEmail} />
          <RowAsk item={item} framed={framed} reason={reason} />
          <PreparationNote item={item} />
          {responsibility && <p className="t-caption">{responsibility}</p>}
          <DepartedOwnerCaption owner={item.owner} />
          <PromiseRecipients recipients={item.promise_recipients} />
          <MayBeDone
            question={item.may_be_done}
            task={{
              id: item.id,
              version: item.version,
              canComplete: item.actions.includes("complete"),
            }}
            refresh={[worklistKey]}
          />
        </div>
        {/* Every verb on one right-aligned line, the row's menu last. Under the
            work where the card has no column to spare for it, beside the work
            where it has, so the answer keeps one x down the whole queue.
            Outlined in a list; only the card in hand has a filled verb. */}
        <QuietVerbs quiet={!framed}>
          <RowActs
            allowPin={allowPin}
            onOpenEmail={onOpenEmail}
            item={item}
            title={title}
            href={href}
            owner={owner}
            primary={answer.primary}
            equals={answer.equals}
            onReview={onReview}
            context={context}
            verbs={rowVerbs(item, verbs, framed)}
            menu={joinedMenu(menu, answer.menu)}
            framed={framed}
            titled={titleLinks(emailOpener, href, source.open)}
          />
          {/* An answer that is not a VERB: a duplicate pair, whose two buttons
            each name the record they keep and cannot leave the list that names
            it. It stays a block under the row, where it has the width to show
            both sides. */}
          {answer.below}
        </QuietVerbs>
        {source.drawer}
      </PutDownByThumb>
    </PanelRow>
  );
}

// The frame names the row's records itself, so a framed row withholds them.
function framedAbout(
  item: WorklistItem,
  framed: boolean,
  named: boolean,
  listed: (href: string) => string,
) {
  return framed ? undefined : aboutRecord(item, named, listed);
}

/** The kind as the one-line row's lead, warm on the day's first band. */
function CompactKind({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const kind = conditionOf(item, t) ?? t(eyebrowKeyFor(item));
  return (
    <span className="worklist-row-kind" title={kind}>
      <Badge tone={item.band === "now" ? "warning" : undefined}>{kind}</Badge>
    </span>
  );
}

// A card brings its own step; a queue row offers the one its type asks for.
function rowVerbs(item: WorklistItem, verbs: ReactNode, framed: boolean) {
  if (framed || verbs !== undefined) return verbs;
  return <RowTaskStep item={item} />;
}

// A held answer keeps its place in the line, in no weight it may then lose.
function heldAnswer(answer: RowPlacement, held: boolean): RowPlacement {
  if (!held || !answer.primary) return answer;
  return { ...answer, primary: <TaskNextStepsPending /> };
}

// The surface's menu lines first, then the lane's rarer answers.
function joinedMenu(surface: ReactNode, lane: ReactNode): ReactNode {
  if (!lane) return surface;
  return (
    <>
      {surface}
      {lane}
    </>
  );
}

// On calm cards a task's due day is its one state. The chip line says it with
// the date, so the title does not say it again.
function useTitleMarks(item: WorklistItem, titleMarks: boolean): boolean {
  const calmCards = useContext(FoldsEqualVerbs);
  return titleMarks && !(calmCards && item.source === "task" && item.due_at);
}

function framedName(
  item: WorklistItem,
  t: Parameters<typeof itemTitle>[1],
  locale: Parameters<typeof itemTitle>[2],
  framed: boolean,
  chipped: boolean,
) {
  const subject = framed ? briefSubjectLabel(item) : undefined;
  // A chip names the subject on a chipped row, so the title need not. A brief
  // item's chip line withholds its subject, so its title keeps it.
  const subjectNamed = framed
    ? !!subjectHref(item) &&
      (!item.contact?.label || item.contact.id === item.subject?.id)
    : chipped && subjectChipped(item) && !briefSubjectLabel(item);
  return {
    title: subject ?? itemTitle(item, t, locale, subjectNamed),
    heading: subject !== undefined,
    supportingTitle: subject ? briefContextTitle(item) : undefined,
  };
}

// The card is read on its own, so it says what happened and what to do about
// it. A queue row leaves that to the details its reader opens.
function RowAsk({
  item,
  framed,
  reason,
}: Readonly<{ item: WorklistItem; framed: boolean; reason?: ReactNode }>) {
  const t = useT();
  const clock = useHappenedClock();
  if (!framed) return null;
  // A reminder Margince cannot check says so in place of its event. A row
  // asking whether it may be done has its question below, not the stock ask.
  const event = item.request_check ? null : cardLine(item, t, clock);
  const ask = saysOpen(item) ? askSentence(item, t) : null;
  const line = event ?? ask;
  return (
    <>
      {reason ?? (line && <p className="t-body worklist-row-ask">{line}</p>)}
      <RowProposal item={item} />
    </>
  );
}
