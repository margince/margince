// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Sparkles } from "lucide-react";
import { createContext, type ReactNode, useContext, useState } from "react";
import { AssignButton } from "../../components/assigncolleague";
import { LeadSpam } from "../../components/leadspam";
import { ActionGlyph } from "../../design-system/actionicons";
import { AppLink } from "../../design-system/applink";
import { Button, OverflowMenu } from "../../design-system/atoms";
import { faceClass } from "../../design-system/button";
import { ErrorLine } from "../../design-system/errorline";
import { MenuGroup } from "../../design-system/overflowmenu";
import {
  atRegionVolume,
  QuietVerbs,
  useQuietVerbs,
} from "../../design-system/verbvolume";
import { useT } from "../../i18n";
import { useCurrentMove } from "../../lib/currentmove";
import { opensElsewhere } from "../../lib/linkclick";
import { type Departure, fromHere } from "../../lib/navigatefrom";
import { parseHash } from "../../lib/router";
import { panelFor, salesActions } from "../../lib/salesactions";
import { parseParams } from "../../lib/urlstate";
import { useFoldedViewport } from "../../lib/viewport";
import {
  moveHref,
  moveLabel,
  moveOpensComposer,
  subjectHref,
} from "../../lib/worklistcopy";
import { type RoutedVerb, routedVerbs } from "./worklist.destinations";
import {
  DoneVerb,
  HandBackLines,
  PutDownLines,
  useRowPutDown,
} from "./worklist.dispositions";
import { ReassignForm } from "./worklist.manager";
import { PinLine } from "./worklist.pinline";
import type { WorklistItem } from "./worklist.queries";
import { replyIsTheMove, taskConversation } from "./worklist.reply";
import { TakeVerb } from "./worklist.take";

/** A surface that draws rows as calm cards keeps one line of verbs on each,
 *  as a framed card does: the lane's equal verbs fold into the menu. */
export const FoldsEqualVerbs = createContext(false);

// A calm card folds like a framed one.
function useFoldsEquals(
  item: WorklistItem,
  equals: ReactNode,
  framed: boolean | undefined,
): boolean {
  const calmCards = useContext(FoldsEqualVerbs);
  return foldsEquals(item, equals, framed === true || calmCards);
}

/** Every verb a row carries: Done, the lane's answer, then the row's menu. */
export function RowActs({
  item,
  title,
  href,
  owner,
  allowPin = true,
  primary,
  equals,
  onReview,
  onOpenEmail,
  context,
  verbs,
  menu,
  framed,
  titled,
}: Readonly<{
  item: WorklistItem;
  /** The row's name, which names its menu among every other row's. */
  title: string;
  href: string | undefined;
  /** Whose queue this row is on, which the hand-off moves work away from. */
  owner: string;
  allowPin?: boolean;
  /** The lane's one call to action, drawn last before the menu. */
  primary?: ReactNode;
  /** The lane's verbs of equal weight, drawn before Done. None is the row's
   *  answer: a promoted "Held" would call a cancelled meeting held. */
  equals?: ReactNode;
  /** Where a grouped row is reviewed, on the surface that has a filter. */
  onReview?: () => void;
  onOpenEmail?: (id: string) => void;
  /** The way into what the row is about, where the surface has one; first. */
  context?: ReactNode;
  /** The surface's own verbs, after the answer on a card. */
  verbs?: ReactNode;
  /** Lines the surface puts first in the menu, such as other ways to call. */
  menu?: ReactNode;
  /** A card around this row already names and links its record. */
  framed?: boolean;
  /** The row's title already links the record the row is about. */
  titled?: boolean;
}>) {
  const t = useT();
  const folded = useDoneFolded(framed);
  const [handingOff, setHandingOff] = useState(false);
  const reviews = item.batch !== undefined && onReview !== undefined;
  const routed = reviews ? [] : routedVerbs(item, href);
  // A row with no answer of its own is answered on the page a verb reaches, so
  // that verb stands on the line. An Open only reaches the record.
  const lead =
    primary === undefined && routed[0]?.action !== "open"
      ? routed[0]
      : undefined;
  // The other ways to the record are withheld wherever the row already links
  // it: two controls opening one page ask for the same choice twice.
  const linked = framed || titled;
  const ways = routed.filter(
    (way) => way !== lead && !(linked && way.destination === href),
  );
  const pins = allowPin && !item.batch;
  const handsOff = handsOffTask(item);
  // One write for Done and the menu's lines, so the two cannot write twice.
  const write = useRowPutDown(item);
  const putsDown = write.offered.some(
    (disposition) => folded || disposition !== "handled",
  );
  const answer = (
    <RowAnswer
      item={item}
      lead={lead}
      primary={primary}
      href={href}
      onOpenEmail={onOpenEmail}
      framed={framed}
    />
  );
  // A card keeps one line of verbs: its answer, Done and the way on. The
  // lane's equal verbs and the take are folded into the menu there.
  const folds = useFoldsEquals(item, equals, framed);
  const equalVerbs = (
    <>
      {equals}
      <TakeVerb item={item} />
    </>
  );
  const others = (
    <>
      {reviews && onReview && <BatchVerb onReview={onReview} />}
      {!folds && equalVerbs}
      <DoneVerb write={write} kept={framed} />
    </>
  );
  // A card is read top to bottom and finished on its answer. So the answer and
  // the card's own step lead, then the way into why. Down the queue the answer
  // stands last, at one x on every row.
  return (
    <div className="worklist-row-acts">
      {spamFor(item)}
      {framed ? (
        <>
          {answer}
          {assignFor(item, title)}
          {verbs}
          {context}
          {others}
        </>
      ) : (
        <>
          {context}
          {verbs}
          {others}
          {answer}
          {assignFor(item, title)}
        </>
      )}
      {[menu, ways.length > 0, pins, handsOff, putsDown, folds].some(
        Boolean,
      ) && (
        <OverflowMenu label={t("worklist.rowMenu", { title })} glyphs="action">
          <MenuGroup>
            {menu}
            {folds && equals}
          </MenuGroup>
          <MenuGroup>
            <PutDownLines write={write} kept={framed} />
          </MenuGroup>
          <MenuGroup>
            {ways.map(({ action, destination }) => (
              <AppLink
                key={action}
                className={NAVIGATING_VERB}
                href={destination}
              >
                <ActionGlyph action="open" />
                {VERB_LABEL[action](t)}
              </AppLink>
            ))}
          </MenuGroup>
          <MenuGroup>
            {folds && <TakeVerb item={item} />}
            {pins && <PinLine item={item} />}
            {handsOff && (
              <HandOffLine item={item} onHandOff={() => setHandingOff(true)} />
            )}
          </MenuGroup>
          <MenuGroup>
            <HandBackLines write={write} />
          </MenuGroup>
        </OverflowMenu>
      )}
      {/* An open form is the panel in hand, so its confirm keeps the fill. */}
      {handingOff && (
        <QuietVerbs quiet={false}>
          <ReassignForm
            item={item}
            owner={owner}
            onClose={() => setHandingOff(false)}
          />
        </QuietVerbs>
      )}
    </div>
  );
}

// A card wraps its verbs, so Done keeps its place on the line below the fold.
function useDoneFolded(framed: boolean | undefined): boolean {
  return useFoldedViewport() && framed !== true;
}

// Only a task carries an assignee, and a group row names no single activity.
// The server withholds Done from a task the reader may not change, and the
// hand-off's write would be refused there the same way.
function handsOffTask(item: WorklistItem): boolean {
  return (
    item.source === "task" && !item.batch && item.actions.includes("complete")
  );
}

/** The menu line that opens the hand-off form, in the words of what it moves. */
function HandOffLine({
  item,
  onHandOff,
}: Readonly<{ item: WorklistItem; onHandOff: () => void }>) {
  const t = useT();
  return (
    <Button action="changeOwner" variant="ghost" onClick={onHandOff}>
      {t(
        item.kind === "website_inquiry"
          ? "inquiry.assignment.assign"
          : salesActions.coordinate.label,
      )}
    </Button>
  );
}

/** Whether a card folds the lane's equal verbs and the take into its menu. */
function foldsEquals(
  item: WorklistItem,
  equals: ReactNode,
  framed: boolean | undefined,
): boolean {
  if (framed !== true) return false;
  return equals !== undefined || item.actions.includes("take");
}

/** The row's answer: the prepared move, the verb a page reaches, the lane's. */
function RowAnswer({
  item,
  lead,
  primary,
  href,
  onOpenEmail,
  framed,
}: Readonly<{
  item: WorklistItem;
  lead: RoutedVerb | undefined;
  primary?: ReactNode;
  href: string | undefined;
  onOpenEmail?: (id: string) => void;
  framed?: boolean;
}>) {
  const t = useT();
  const quiet = useQuietVerbs();
  return (
    <>
      {!item.batch && (
        <PreparedMove item={item} onOpenEmail={onOpenEmail} framed={framed} />
      )}
      {lead && (
        <AppLink className={NAVIGATING_VERB} href={lead.destination}>
          {VERB_LABEL[lead.action](t)}
        </AppLink>
      )}
      {item.source === "brief_item" &&
        !primary &&
        !moveHref(item) &&
        subjectHref(item) && (
          <AppLink className={reviewVerb(quiet)} href={subjectHref(item)}>
            {t("deal.openDeal")}
          </AppLink>
        )}
      {primary}
      {handedLead(item) && href && (
        <AppLink className={reviewVerb(false)} href={href}>
          {t("notifications.action.openLead")}
        </AppLink>
      )}
    </>
  );
}

// The way into a group.
//
// It narrows the queue to decisions rather than opening a screen of its own:
// that screen is its own piece of work, and a row whose only verb led nowhere
// would be worse than the pile it replaced.
//
// A button, not a link. The dials live in this screen's state today, so an
// address carrying `?filter=decisions` would be read by nobody and the control
// would do nothing — which is the defect it exists to avoid. Moving them into
// the URL is the right shape and is its own change.
function BatchVerb({ onReview }: Readonly<{ onReview: () => void }>) {
  const t = useT();
  return <Button onClick={onReview}>{t("worklist.verb.review_batch")}</Button>;
}

// The step the product already worked out, offered where the reader stands.
//
// Indigo only where the press makes the model write. That is the composer,
// which drafts on arrival, and the meeting brief, assembled on open. Where the
// row's answer is this reply, that control already carries the move.
function PreparedMove({
  item,
  onOpenEmail,
  framed,
}: Readonly<{
  item: WorklistItem;
  onOpenEmail?: (id: string) => void;
  framed?: boolean;
}>) {
  const t = useT();
  const quiet = useQuietVerbs();
  const check = useCurrentMove<
    { activityId: string } | { href: string; from: Departure }
  >((target) => {
    if ("activityId" in target) {
      onOpenEmail?.(target.activityId);
    } else {
      target.from.navigate(parseHash(target.href), parseParams(target.href));
    }
  });
  if (!panelFor(item) || taskConversation(item) || replyIsTheMove(item)) {
    return null;
  }
  if (item.move?.task_id && item.move.blocker)
    return (
      <Button
        variant="ghost"
        reason={item.move.blocked_reason ?? t("worklist.ask.task_unchecked")}
      >
        {moveLabel(item, t)}
      </Button>
    );
  const replyActivity =
    item.move?.action === "draft_reply" ? item.move.activity_id : undefined;
  if (replyActivity && onOpenEmail && item.subject?.type !== "contact") {
    return (
      <>
        <Button
          variant="ghost"
          reason={item.move?.blocked_reason}
          pending={check.isPending}
          onClick={() =>
            check.mutate({
              receipt: item.move?.recommendation,
              operand: { activityId: replyActivity },
            })
          }
        >
          {t("worklist.verb.draft_reply")}
        </Button>
        <ErrorLine error={check.error} />
      </>
    );
  }
  const move = moveHref(item);
  if (!move) {
    return null;
  }
  // A refused verb is no link: it is drawn as the button it would be, with why.
  const refused = item.move?.blocked_reason;
  if (refused !== undefined) {
    return (
      <Button variant="ghost" reason={refused}>
        {moveLabel(item, t)}
      </Button>
    );
  }
  // Home's card keeps its one indigo verb for the drafting move, so the
  // meeting brief stands there plain, and still leads as the card's answer.
  const plainBrief =
    framed === true && item.move?.action === "open_meeting_brief";
  const modelWrites =
    moveOpensComposer(item) ||
    (item.move?.action === "open_meeting_brief" && !plainBrief);
  return (
    <>
      <AppLink
        className={moveFace(modelWrites, plainBrief, quiet)}
        href={move}
        aria-busy={check.isPending}
        aria-disabled={check.isPending}
        onClick={(event) => {
          const receipt = item.move?.recommendation;
          if (!receipt || opensElsewhere(event)) return;
          event.preventDefault();
          if (check.isPending) return;
          check.mutate({ receipt, operand: { href: move, from: fromHere() } });
        }}
      >
        {modelWrites && <Sparkles aria-hidden="true" />}
        {moveLabel(item, t)}
      </AppLink>
      <ErrorLine error={check.error} />
    </>
  );
}

// A verb that NAVIGATES, wearing the same face as the verbs that act.
//
// It stays an anchor, because that is what it is: middle-click, copy-link and
// the browser's own status bar are the whole difference between a link and a
// button, and a reader who wants the record in a second tab is a reader this
// row is for. What changes is the chrome. Drawn as link text among the verbs,
// "Draft the reply" — the most-pressed control on a waiting row — read as a
// caption beside them, and the row had two visual grammars for one question.
//
// The atom's own classes rather than a face of this screen's. `Button` renders
// a `<button>` and takes no `href`, so there is no component to reach for.
// The alternative is a second spelling of the ghost button in worklist.css.
// `features/settings/client.tsx` reaches the same conclusion the same way.
const NAVIGATING_VERB = "btn btn-ghost";
// The move the product worked out, as an anchor in the agent's own chrome. It
// takes the face `Button` draws for `ai` at the region's volume: filled in the
// card in hand, outlined in a list.
function preparedVerb(quiet: boolean): string {
  return `btn ${faceClass(atRegionVolume("ai", quiet))}`;
}
function moveFace(
  modelWrites: boolean,
  plainBrief: boolean,
  quiet: boolean,
): string {
  if (modelWrites) return preparedVerb(quiet);
  return plainBrief ? `${NAVIGATING_VERB} worklist-answer` : NAVIGATING_VERB;
}
// Reviewing the deal is what a brief item asks, so it is the card's filled
// verb and outlined down the queue.
function reviewVerb(quiet: boolean): string {
  return `btn ${faceClass(atRegionVolume("primary", quiet))}`;
}

// What each routable verb is called. Spelled as a map of functions rather than
// a composed key, so a verb the contract adds without copy here does not
// compile — which is the only way this cannot reach a reader as a raw word.
const VERB_LABEL: Record<
  WorklistItem["actions"][number],
  (t: ReturnType<typeof useT>) => string
> = {
  decide: (t) => t(salesActions.decide.label),
  merge: (t) => t("worklist.verb.merge"),
  open: (t) => t("worklist.verb.open"),
  complete: (t) => t("worklist.verb.complete"),
  snooze: (t) => t("worklist.verb.snooze"),
  acknowledge: (t) => t("worklist.verb.acknowledge"),
  // The briefing queue's three verbs. Named here because the map is total over
  // the contract's actions — they route nowhere from this page yet, so
  // VERB_DESTINATION does not carry them and no control is drawn.
  act: (t) => t("worklist.verb.open"),
  dismiss: (t) => t("worklist.verb.open"),
  set_aside: (t) => t("worklist.verb.open"),
  // Named for the same reason: the map is total. `retry` is drawn by
  // AutomationRetry, which acts in place, so VERB_DESTINATION routes it
  // nowhere and this label is never the one a reader sees.
  retry: (t) => t("worklist.verb.retry"),
  // Domain review owns the inline controls; these labels keep the contract map total.
  reopen: (t) => t("worklist.domainReview.retry"),
  keep: (t) => t("worklist.verb.keep"),
  keep_as_vendor: (t) => t("worklist.verb.keepAsVendor"),
  discard: (t) => t("worklist.verb.discard"),
  // The composer's own word, not a second one: ChannelReplyAction draws the
  // button this labels, and two spellings of one act would read as two acts.
  reply: (t) => t("compose.reply"),
  take: (t) => t("worklist.take.action"),
  cancel: (t) => t("worklist.verb.meetingCanceled"),
  // The record history's own word. `undo` is drawn in place by ReceiptUndo, so
  // this label is never the one a reader sees: the map is total.
  undo: (t) => t("history.undo.action"),
  send_again: (t) => t("worklist.verb.sendAgain"),
  // HeldConversationAnswers draws these in place, from the task's own answers.
  share: (t) => t("task.held.share"),
  keep_private: (t) => t("task.held.keepPrivate"),
  not_about_deal: (t) => t("task.held.notThisDeal"),
};

// A website lead has two answers, in the order its mail gives them: open it,
// or hand it to a colleague. The first keeps its fill down the queue, because a
// customer waits behind it.
function handedLead(item: WorklistItem): string | undefined {
  return item.source === "lead_response" && item.subject?.type === "lead"
    ? item.subject.id
    : undefined;
}

function assignFor(item: WorklistItem, title: string) {
  const lead = handedLead(item);
  return lead ? <AssignButton type="lead" id={lead} name={title} /> : null;
}

function spamFor(item: WorklistItem) {
  return item.source === "lead_response" && item.subject?.type === "lead" ? (
    <LeadSpam id={item.subject.id} />
  ) : null;
}
