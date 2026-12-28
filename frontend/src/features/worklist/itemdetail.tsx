// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// A row's details in the order every pane of work keeps. The record comes first,
// then why now, and what they wrote or what is to decide. The verbs and the facts
// follow, then one fold for what none of these say.

import { type ReactNode, useState } from "react";
import { DealSay } from "../../components/dealsay";
import { linkedRecords } from "../../components/itemhead";
import { TheirMessage } from "../../components/theirmessage";
import { WorkDetailFold, WorkDetailNow } from "../../components/workdetail";
import { useT } from "../../i18n";
import { useSourceOpener } from "../../lib/opensource";
import { useRecordHref } from "../../lib/recordhref";
import {
  itemTitle,
  partyName,
  rowHref,
  subjectHref,
} from "../../lib/worklistcopy";
import { useWorkWords } from "../../lib/workrow";
import { DutyPane, PaneFacts, paneContactId } from "./worklist.pane";
import { ConversationPanel } from "./worklist.pane.conversation";
import type { WorklistItem } from "./worklist.queries";
import { inlineDecision } from "./worklist.row.answer";
import { useLineAnswer } from "./worklist.row.lineanswer";
import { opensMessage, type WhyNow } from "./worklist.row.words";
import { useRowStep } from "./worklist.rowstep";
import { DetailActs } from "./worklist.rowverbs";
import {
  BatchMembers,
  type FaceSays,
  RowReasons,
  useRowReasons,
} from "./worklist.why";
import { saysOpen } from "./worklistask";
import { adviceLine } from "./worklisthappened";

/** Why the row is listed: one line of facts, then the source's own sentence and what it asks. */
export function WhyNowSay({
  item,
  why: { facts, late, said },
}: Readonly<{ item: WorklistItem; why: WhyNow }>) {
  const t = useT();
  // A row asking whether our later mail kept its promise has no ask to say.
  const advice = saysOpen(item) ? adviceLine(item, t) : null;
  const line = <WorkDetailNow facts={facts} late={late} />;
  return (
    <>
      <DealSay words={said} label={facts.length > 0 && line} />
      {advice && <p className="worklist-detail-ask">{advice}</p>}
    </>
  );
}

/** The list row's verbs side by side, under the answers that take more than a button. */
export function RowDetailActs({ item }: Readonly<{ item: WorklistItem }>) {
  const { t, locale } = useWorkWords();
  const openerFor = useSourceOpener();
  const listed = useRecordHref();
  const answer = useLineAnswer(item, true);
  const step = useRowStep(item);
  const target = rowHref(item);
  // The decision's card answers it, so no button opens the same card.
  const decided = inlineDecision(item) !== undefined;
  return (
    <>
      {answer.below}
      {step.below}
      <DetailActs
        item={item}
        title={itemTitle(item, t, locale)}
        href={target && listed(target)}
        answer={decided ? {} : answer}
        step={step}
        onOpenEmail={(id) => openerFor({ id, kind: "email" })?.()}
        linked={linkedRecords(item).flatMap((record) => {
          const href = subjectHref({ subject: record });
          return href ? [listed(href)] : [];
        })}
      />
    </>
  );
}

/** Everything under the head and the line that says why now. */
export function ItemBody({
  item,
  acts,
  face,
}: Readonly<{
  item: WorklistItem;
  /** The verbs, as the pane's host offers them. */
  acts: ReactNode;
  /** What the host said above. */
  face: Pick<FaceSays, "now" | "waits">;
}>) {
  const contactId = paneContactId(item);
  if (item.source === "notice_case" && contactId)
    return (
      <>
        <DutyPane item={item} contactId={contactId} />
        {acts}
      </>
    );
  if (item.batch)
    return (
      <>
        <BatchMembers item={item} />
        {acts}
      </>
    );
  const mail = opensMessage(item) ? item.email_summary : undefined;
  return (
    <>
      {mail && (
        <TheirMessage
          id={mail.activity_id}
          name={partyName(item)}
          wrote={{ at: mail.occurred_at, precision: mail.occurred_precision }}
        />
      )}
      {inlineDecision(item)}
      {acts}
      <PaneFacts
        item={item}
        quiet={face.waits && item.source === "deal_at_risk"}
      />
      <ItemFold key={item.id} item={item} face={face} />
    </>
  );
}

function ItemFold({
  item,
  face,
}: Readonly<{ item: WorklistItem; face: Pick<FaceSays, "now" | "waits"> }>) {
  const facts = Boolean(
    paneContactId(item) || item.company || item.subject?.type === "deal",
  );
  const reasons = useRowReasons(item, { ...face, records: facts });
  const thread = item.email_summary?.activity_id;
  const [open, setOpen] = useState(false);
  if (!reasons && !thread) return null;
  return (
    <WorkDetailFold open={open} onToggle={setOpen}>
      {reasons}
      {/* A fold mounts what it holds, and a thread is read only once asked for. */}
      {open && thread && <ConversationPanel activityId={thread} />}
    </WorkDetailFold>
  );
}

/** What the row says of a meeting, over the meeting's own details. */
export function MeetingAbout({
  item,
  why,
  acts,
}: Readonly<{ item: WorklistItem; why: WhyNow; acts: ReactNode }>) {
  return (
    <section className="work-detail">
      <WhyNowSay item={item} why={why} />
      {acts}
      <RowReasons item={item} face={{ now: true }} />
    </section>
  );
}
