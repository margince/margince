// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Fragment, type ReactNode, useState } from "react";
import { MayBeDone } from "../../components/maybedone";
import { subjectChipped } from "../../components/taskmeta";
import { WorkText } from "../../components/worktext";
import { Button } from "../../design-system/atoms";
import { QuietVerbs } from "../../design-system/verbvolume";
import { WorkRow } from "../../design-system/workrow";
import { useLocale, useT } from "../../i18n";
import { useRecordHref } from "../../lib/recordhref";
import { useMe } from "../../lib/session";
import {
  briefSubjectLabel,
  itemTitle,
  readerTask,
  rowHref,
} from "../../lib/worklistcopy";
import { emailNamesRow } from "../../lib/worklistemailrow";
import { businessReplyTitle } from "./worklist.businessreply";
import { PutDownByThumb } from "./worklist.dispositions";
import { ReassignForm } from "./worklist.manager";
import { useRowSource } from "./worklist.noticesource";
import { type WorklistItem, worklistKey } from "./worklist.queries";
import { PromiseRecipients } from "./worklist.recipients";
import { useLineAnswer } from "./worklist.row.lineanswer";
import { useRowLine } from "./worklist.row.words";
import { useRowStep } from "./worklist.rowstep";
import { RowActs } from "./worklist.rowverbs";
import { useAssessmentLabel, VerdictLine } from "./worklist.verdict";
import "./worklist.row.css";

/** The marks of the companies a list names, by id. */
export type RowLogos = ReadonlyMap<
  string,
  Readonly<{ logoUrl?: string | null }>
>;

/**
 * One row of the full Worklist: who it is about, what to do, when, and the one
 * verb that moves it. What a decision needs and one line cannot hold stands
 * open under the row.
 */
export function WorklistRow({
  item,
  owner,
  allowPin = true,
  pick,
  logos,
  onReview,
  onOpenEmail,
}: Readonly<{
  item: WorklistItem;
  /** Whose queue this row is on, empty for the reader's own: whom a hand-off
   *  moves work away from. */
  owner: string;
  /** Whether the reader can keep this row on top of the list. */
  allowPin?: boolean;
  /** The checkbox that selects the row, where the list offers one. */
  pick?: ReactNode;
  logos?: RowLogos;
  /** Where a grouped row is reviewed. */
  onReview?: () => void;
  onOpenEmail?: (activityId: string) => void;
}>) {
  const [handingOff, setHandingOff] = useState(false);
  const [assessed, setAssessed] = useState(false);
  const listed = useRecordHref();
  const target = rowHref(item);
  const href = target && listed(target);
  const source = useRowSource(item);
  const mailId = item.email_summary?.activity_id;
  const openMail =
    onOpenEmail && mailId ? () => onOpenEmail(mailId) : undefined;
  const opensMail = emailNamesRow(item) ? openMail : undefined;
  // A group opens the list of its members, where each has details of its own.
  const open = item.batch && onReview ? onReview : (opensMail ?? source.open);
  const line = useRowLine(item, {
    allowPin,
    opensMail: opensMail !== undefined,
    unavailable: source.unavailable,
  });
  const title = useRowName(item);
  const answer = useLineAnswer(item, onOpenEmail !== undefined);
  const step = useRowStep(item);
  const content = [
    ...decisionContent(item, line.note),
    part("step", step.below),
    part("answer", answer.below),
    part("assessment", assessed && <VerdictLine verdict={item.verdict} />),
    part(
      "handoff",
      handingOff && (
        <QuietVerbs quiet={false}>
          <ReassignForm
            item={item}
            owner={owner}
            onClose={() => setHandingOff(false)}
          />
        </QuietVerbs>
      ),
    ),
  ].flat();
  return (
    <PutDownByThumb item={item}>
      {/* A row in a list has no filled verb; only the panel in hand has one. */}
      <QuietVerbs>
        <WorkRow
          mark={
            line.mark && {
              ...line.mark,
              logo: logos?.get(line.mark.identity)?.logoUrl,
            }
          }
          title={<WorkText item={item} text={line.who} />}
          detail={line.detail && <WorkText item={item} text={line.detail} />}
          time={line.time}
          pick={pick}
          onOpen={open}
          actions={
            <RowActs
              item={item}
              title={title}
              href={href}
              allowPin={allowPin}
              answer={answer}
              step={step}
              onReview={onReview}
              onOpenEmail={onOpenEmail}
              onHandOff={() => setHandingOff(true)}
              menu={rowOpens({
                verdict: item.verdict,
                assessed,
                onAssess: () => setAssessed((was) => !was),
                onMail: opensMail ? undefined : openMail,
                onDetails:
                  opensMail || !source.explained ? source.details : undefined,
              })}
            />
          }
        >
          {content.length > 0 && (
            <div className="worklist-row-open">{content}</div>
          )}
        </WorkRow>
      </QuietVerbs>
      {source.drawer}
    </PutDownByThumb>
  );
}

const part = (key: string, node: ReactNode): ReactNode[] =>
  node ? [<Fragment key={key}>{node}</Fragment>] : [];

// What a decision needs and one line cannot hold.
function decisionContent(
  item: WorklistItem,
  note: string | undefined,
): ReactNode[] {
  const said = note ?? item.business_reply?.preview;
  return [
    part("said", said && <p className="worklist-row-note">{said}</p>),
    part(
      "recipients",
      item.promise_recipients?.length && (
        <PromiseRecipients recipients={item.promise_recipients} />
      ),
    ),
    part(
      "kept",
      item.may_be_done && (
        <MayBeDone
          question={item.may_be_done}
          task={{
            id: item.id,
            version: item.version,
            canComplete: item.actions.includes("complete"),
          }}
          refresh={[worklistKey]}
        />
      ),
    ),
  ].flat();
}

// The lines that open what the row holds: the email a task came from, the details
// behind a message, and an earlier assessment.
function rowOpens({
  verdict,
  assessed,
  onAssess,
  onMail,
  onDetails,
}: Readonly<{
  verdict: WorklistItem["verdict"];
  assessed: boolean;
  onAssess: () => void;
  onMail: (() => void) | undefined;
  onDetails: (() => void) | undefined;
}>): ReactNode {
  if (!verdict && !onMail && !onDetails) return undefined;
  return (
    <>
      {onDetails && <DetailsLine onOpen={onDetails} />}
      {onMail && <MailLine onOpen={onMail} />}
      {verdict && (
        <AssessmentLine
          verdict={verdict}
          shown={assessed}
          onToggle={onAssess}
        />
      )}
    </>
  );
}

function DetailsLine({ onOpen }: Readonly<{ onOpen: () => void }>) {
  const t = useT();
  return (
    <Button action="viewDetails" aria-haspopup="dialog" onClick={onOpen}>
      {t("worklist.row.details")}
    </Button>
  );
}

function MailLine({ onOpen }: Readonly<{ onOpen: () => void }>) {
  const t = useT();
  return (
    <Button action="writeEmail" onClick={onOpen}>
      {t("worklist.pane.openEmail")}
    </Button>
  );
}

function AssessmentLine({
  verdict,
  shown,
  onToggle,
}: Readonly<{
  verdict: NonNullable<WorklistItem["verdict"]>;
  shown: boolean;
  onToggle: () => void;
}>) {
  const t = useT();
  const label = useAssessmentLabel(verdict);
  return (
    <Button action="fullHistory" onClick={onToggle}>
      {shown ? t("worklist.verdict.hide") : label}
    </Button>
  );
}

// The row's name in full, which tells its menu from every other row's.
function useRowName(item: WorklistItem): string {
  const t = useT();
  const { locale } = useLocale();
  const viewer = useMe(false).data?.user;
  const named = readerTask(businessReplyTitle(item, t), viewer, t);
  return itemTitle(
    named,
    t,
    locale,
    subjectChipped(named) && !briefSubjectLabel(named),
  );
}
