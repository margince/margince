// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Fragment, type ReactNode } from "react";
import { WorkDetailVerbs } from "../../components/workdetail";
import { Button, OverflowMenu } from "../../design-system/atoms";
import { MenuGroup } from "../../design-system/overflowmenu";
import { QuietVerbs } from "../../design-system/verbvolume";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { salesActions } from "../../lib/salesactions";
import { moveHref } from "../../lib/worklistcopy";
import { type RoutedVerb, routedVerbs } from "./worklist.destinations";
import {
  DoneVerb,
  HandBackLines,
  type PutDown,
  PutDownLines,
  useRowPutDown,
} from "./worklist.dispositions";
import { LeadMenu, waitingLead } from "./worklist.leadanswer";
import { PinLine } from "./worklist.pinline";
import type { WorklistItem } from "./worklist.queries";
import type { LineAnswer } from "./worklist.row.lineanswer";
import { moveState, PreparedMove } from "./worklist.row.move";
import { NativeChatLine, useRecordWays, WayLink } from "./worklist.row.ways";
import type { RowStep } from "./worklist.rowstep";
import { offersTake, TakeVerb } from "./worklist.take";

type Verb = Readonly<{ key: string; node: ReactNode }>;

type RowActsProps = Readonly<{
  item: WorklistItem;
  /** The row's name, which names its menu among every other row's. */
  title: string;
  /** The page the row leads to. */
  href: string | undefined;
  allowPin?: boolean;
  answer?: LineAnswer;
  step?: RowStep;
  /** Where a grouped row is reviewed, on the surface that has a filter. */
  onReview?: () => void;
  onOpenEmail?: (id: string) => void;
  /** Opens the form that hands a task to a colleague. */
  onHandOff?: () => void;
  /** What the row itself can open: its email, an earlier assessment. */
  menu?: ReactNode;
}>;

/**
 * A row's verbs: the one that moves the work, then a menu with every other.
 * The menu keeps the row to one line, and loses nothing that can be done now.
 */
export function RowActs(props: RowActsProps) {
  const { verbs, lead, ...rest } = useRowVerbs(props);
  return (
    <>
      {lead?.node}
      <RowMenu
        {...props}
        {...rest}
        rest={verbs.filter((each) => each !== lead)}
      />
    </>
  );
}

/**
 * The same verbs where a drawer has the room, side by side with the first one
 * filled. The menu keeps what puts the row down or looks into it.
 * `linked` are the addresses the head links already.
 */
export function DetailActs({
  linked,
  ...props
}: RowActsProps & Readonly<{ linked: readonly string[] }>) {
  const { item, href, answer = {}, step = {} } = props;
  const { verbs, routed, named, write } = useRowVerbs(props);
  const { records, pages } = useRowWays(item, {
    href,
    routed,
    step,
    named: [...named, ...linked],
  });
  const [first, ...others] = verbs;
  return (
    <WorkDetailVerbs>
      {first?.node}
      <QuietVerbs>
        {others.map(({ key, node }) => (
          <Fragment key={key}>{node}</Fragment>
        ))}
        {answer.equals}
        {records.map((way) => (
          <WayLink key={way.href} {...way} />
        ))}
        {pages}
        <RowMenu
          {...props}
          answer={{ menu: answer.menu }}
          rest={[]}
          routed={[]}
          href={undefined}
          named={records.map((way) => way.href).concat(linked)}
          write={write}
          allowPin={false}
        />
      </QuietVerbs>
    </WorkDetailVerbs>
  );
}

function useRowVerbs(props: RowActsProps) {
  const { item, href, answer = {}, step = {}, onReview, onOpenEmail } = props;
  const write = useRowPutDown(item);
  const review = item.batch && onReview;
  const move = moveState(item, onOpenEmail !== undefined);
  const prepared = <PreparedMove item={item} onOpenEmail={onOpenEmail} />;
  const routed = review ? [] : routedVerbs(item, href);
  // A row with no answer of its own is answered on the page a verb reaches. An
  // Open only reaches the record.
  const answered = answer.primary !== undefined || step.lead !== undefined;
  const routedLead =
    !answered && routed[0]?.action !== "open" ? routed[0] : undefined;
  // Answers that stand open under the row are its verbs; the line names no other.
  const answeredBelow =
    step.below !== undefined ||
    (answer.below !== undefined && answer.primary === undefined);
  const record = recordLead(item, href, answer);
  const verbs: Verb[] = [
    verb("review", review && <BatchVerb onReview={review} />),
    verb("step", step.lead),
    verb("move", move === "ready" && prepared),
    verb("answer", answer.primary),
    verb("routed", routedLead && <RoutedLink way={routedLead} />),
    verb("record", record),
    verb("take", offersTake(item) && <TakeVerb item={item} />),
    verb(
      "done",
      write.offered.includes("handled") && <DoneVerb write={write} />,
    ),
    verb("refusedMove", move === "refused" && prepared),
    verb("refusedDraft", answer.refused),
  ].flat();
  return {
    verbs,
    lead: answeredBelow ? undefined : verbs[0],
    routed,
    /** The addresses a verb of its own already leads to. */
    named: [routedLead?.destination, record ? href : undefined],
    write,
  };
}

/** The records and pages the row leads to, each once, past those `named`. */
function useRowWays(
  item: WorklistItem,
  {
    href,
    routed,
    step,
    named,
  }: Readonly<{
    href: string | undefined;
    routed: readonly RoutedVerb[];
    step: RowStep;
    named: readonly (string | undefined)[];
  }>,
) {
  const ways = useRecordWays(item);
  // A row can lead to a page that none of its verbs names.
  const led: RoutedVerb[] = href
    ? [...routed, { action: "open", destination: href }]
    : [...routed];
  const pages = led.filter(
    ({ destination }, at) =>
      !named.includes(destination) &&
      !ways.some((way) => way.href === destination) &&
      led.findIndex((way) => way.destination === destination) === at,
  );
  return {
    records: ways.filter(
      (way) => !named.includes(way.href) && !namedByStep(way, step),
    ),
    pages: pages.map((way) => (
      <RoutedLink
        key={way.action}
        way={way}
        label={item.business_reply && "worklist.businessReply.history"}
      />
    )),
  };
}

/** Every verb the line does not show: act, put down, look into, organise, hand back. */
function RowMenu({
  item,
  title,
  href,
  allowPin = true,
  answer = {},
  step = {},
  onHandOff,
  menu,
  rest,
  routed,
  named,
  write,
}: RowActsProps &
  Readonly<{
    rest: readonly Verb[];
    routed: readonly RoutedVerb[];
    named: readonly (string | undefined)[];
    write: PutDown;
  }>) {
  const t = useT();
  const { records, pages } = useRowWays(item, { href, routed, step, named });
  const handOff = handsOffTask(item) ? onHandOff : undefined;
  const pins = allowPin && !item.batch;
  const holds = [
    rest.length + records.length + pages.length > 0,
    answer.equals,
    answer.menu,
    step.menu,
    menu,
    waitingLead(item),
    pins,
    handOff,
    write.offered.some((disposition) => disposition !== "handled"),
  ].some(Boolean);
  if (!holds) return null;
  return (
    <OverflowMenu label={t("worklist.rowMenu", { title })} glyphs="action">
      <MenuGroup>
        {rest.map(({ key, node }) => (
          <Fragment key={key}>{node}</Fragment>
        ))}
        {answer.equals}
        {step.menu}
        {answer.menu}
        <LeadMenu item={item} title={title} />
      </MenuGroup>
      <MenuGroup>
        <PutDownLines write={write} />
      </MenuGroup>
      <MenuGroup>
        {menu}
        {records.map((way) => (
          <WayLink key={way.href} {...way} />
        ))}
        {pages}
        <NativeChatLine item={item} />
      </MenuGroup>
      <MenuGroup>
        {pins && <PinLine item={item} />}
        {handOff && <HandOffLine item={item} onHandOff={handOff} />}
      </MenuGroup>
      <MenuGroup>
        <HandBackLines write={write} />
      </MenuGroup>
    </OverflowMenu>
  );
}

const verb = (key: string, node: ReactNode): Verb[] =>
  node ? [{ key, node }] : [];

// A task's other ways end with its contact, which the row would name again.
const namedByStep = (
  { label }: Readonly<{ label: MessageKey }>,
  step: RowStep,
) => Boolean(step.menu) && label === "notifications.action.openContact";

// Opening the record, where that is what the row is for. That is a lead to answer,
// or a deal the brief asks the reader to look at.
function recordLead(
  item: WorklistItem,
  href: string | undefined,
  answer: LineAnswer,
): ReactNode {
  if (!href) return undefined;
  if (waitingLead(item))
    return <WayLink href={href} label="notifications.action.openLead" />;
  return item.source === "brief_item" && !answer.primary && !moveHref(item) ? (
    <WayLink href={href} label="deal.openDeal" />
  ) : undefined;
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
    <Button action="changeOwner" onClick={onHandOff}>
      {t(
        item.kind === "website_inquiry"
          ? "inquiry.assignment.assign"
          : salesActions.coordinate.label,
      )}
    </Button>
  );
}

// The way into a group. A button, not a link: it moves this list's own view.
function BatchVerb({ onReview }: Readonly<{ onReview: () => void }>) {
  const t = useT();
  return <Button onClick={onReview}>{t("worklist.verb.review_batch")}</Button>;
}

function RoutedLink({
  way: { action, destination },
  label,
}: Readonly<{ way: RoutedVerb; label?: MessageKey }>) {
  return <WayLink href={destination} label={label ?? VERB_LABEL[action]} />;
}

// What each routable verb is called. Total over the contract's actions, so a
// verb it adds without copy here does not compile.
const VERB_LABEL: Record<WorklistItem["actions"][number], MessageKey> = {
  decide: salesActions.decide.label,
  merge: "worklist.verb.merge",
  open: "worklist.verb.open",
  complete: "worklist.verb.complete",
  snooze: "worklist.verb.snooze",
  acknowledge: "worklist.verb.acknowledge",
  act: "worklist.verb.open",
  dismiss: "worklist.verb.open",
  set_aside: "worklist.verb.open",
  retry: "worklist.verb.retry",
  reopen: "worklist.domainReview.retry",
  keep: "worklist.verb.keep",
  keep_as_vendor: "worklist.verb.keepAsVendor",
  discard: "worklist.verb.discard",
  reply: "compose.reply",
  take: "worklist.take.action",
  cancel: "worklist.verb.meetingCanceled",
  undo: "history.undo.action",
  send_again: "worklist.verb.sendAgain",
  share: "task.held.share",
  keep_private: "task.held.keepPrivate",
  not_about_deal: "task.held.notThisDeal",
};
