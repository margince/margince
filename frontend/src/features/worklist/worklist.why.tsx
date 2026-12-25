// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Why a row is on the list and what it asks, where its details open.
//
// A row says one current reason. Its details say what happened, every concrete
// fact behind it, what waiting costs and what to do. They leave out how the row
// ranks against the rest of the queue.

import type { ReactNode } from "react";
import { openCitation } from "../../components/citationroute";
import { type BriefSentence, SentenceList } from "../../components/citations";
import { useCanAddSuggestedContacts } from "../../components/conversationsuggestions";
import { Button } from "../../design-system/atoms";
import { Eyebrow } from "../../design-system/eyebrow";
import { formatActivityWhen } from "../../format/activitywhen";
import { floorFigure } from "../../format/figure";
import { formatNumber } from "../../format/format";
import { listFormat } from "../../format/formatters";
import {
  type Locale,
  type Translator,
  useLocale,
  usePlural,
  useT,
} from "../../i18n";
import { useSourceOpener } from "../../lib/opensource";
import { useViewerZone } from "../../lib/viewerzone";
import {
  factReasons,
  partyName,
  reasonText,
  saidByTheWhenLine,
} from "../../lib/worklistcopy";
import { codedDetail } from "../../lib/worklistreader";
import { quotesMessage } from "../../lib/worklistvoice";
import {
  explanationKind,
  storyParts,
  TaskExplanationSections,
  useTaskExplanation,
} from "./taskexplanation";
import { WebsiteInquiryFacts } from "./websiteinquiryfacts";
import { WhyFrame } from "./whyframe";
import { BatchReviewButton } from "./worklist.batchreview";
import { useBriefAnswer, withFoldedBrief } from "./worklist.briefverbs";
import { consequenceLine } from "./worklist.consequence";
import { namedMembers } from "./worklist.destinations";
import type { WorklistItem } from "./worklist.queries";
import { inlineDecision, rowAnswer } from "./worklist.row.answer";
import { saysOpen } from "./worklistask";
import {
  happenedLines,
  recordLines,
  todoLine,
  useHappenedClock,
} from "./worklisthappened";

import "./worklist.why.css";

export function WorklistWhy({
  item,
  answer = false,
  groundsShown = false,
  plain = false,
}: Readonly<{
  item: WorklistItem;
  // Draws the row's own verbs, for a drawer that covers the row it opened from.
  answer?: boolean;
  // The surface already reads the row's reason out, so it is not said twice.
  groundsShown?: boolean;
  // The pane's first section under its own heading, not a card inside it.
  plain?: boolean;
}>) {
  if (item.source === "task") {
    return <TaskWhy item={item} answer={answer} plain={plain} />;
  }
  if (item.batch) {
    return <BatchWhy item={item} plain={plain} />;
  }
  return (
    <RowWhy
      item={item}
      answer={answer}
      groundsShown={groundsShown}
      plain={plain}
    />
  );
}

// A group has no subject, detail or verbs of its own: it names a few members
// and leads to where they are answered.
function BatchWhy({
  item,
  plain,
}: Readonly<{ item: WorklistItem; plain: boolean }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const members = namedMembers(item);
  const { count = 0, at_least } = item.batch ?? {};
  const rest = count - members.length;
  return (
    <WhyFrame plain={plain}>
      <div className="worklist-why">
        {members.length > 0 && (
          <WhySection
            level={plain ? "h4" : "h3"}
            heading={t("worklist.why.batch_members")}
          >
            <Happened lines={members} />
            {rest > 0 && (
              <p>
                {plural("worklist.why.batch_more", rest, {
                  count: floorFigure(
                    formatNumber(rest, locale),
                    !!at_least,
                    rest,
                  ),
                })}
              </p>
            )}
          </WhySection>
        )}
        <div className="form-actions">
          <BatchReviewButton item={item} />
        </div>
      </div>
    </WhyFrame>
  );
}

// A task is explained from its own records, so no template speaks for it.
function taskRequest(
  item: WorklistItem,
  t: Translator,
  sentences: readonly BriefSentence[] | undefined,
) {
  if (!item.request_check) return null;
  return sentences?.length && item.request_check.state === "text_not_checked"
    ? t("worklist.ask.task_partial")
    : todoLine(item, t, false);
}

function TaskWhy({
  item,
  answer,
  plain,
}: Readonly<{ item: WorklistItem; answer: boolean; plain: boolean }>) {
  const t = useT();
  const clock = useHappenedClock();
  // Nothing else here dates the task, so its due reasons stay.
  const reasons = whyReasons(item, false, t, clock.locale, clock.zone);
  const open = saysOpen(item);
  const subLevel = plain ? "h4" : "h3";
  const explanation = useTaskExplanation(item.id);
  const request = taskRequest(item, t, explanation.data?.sentences);
  const records = recordLines(item, t, clock);
  return (
    <WhyFrame plain={plain}>
      <div className="worklist-why">
        {item.website_inquiry && (
          <WebsiteInquiryFacts facts={item.website_inquiry} />
        )}
        <TaskExplanationSections
          taskId={item.id}
          section={(heading, children) => (
            <WhySection level={subLevel} heading={heading}>
              {children}
            </WhySection>
          )}
          todo={
            (open || answer) && (
              <>
                {request && <p>{request}</p>}
                <OurLastReply item={item} />
                {answer && <RowVerbs item={item} />}
              </>
            )
          }
        />
        <WhyNow reasons={reasons} level={subLevel} />
        <Happened lines={records} />
      </div>
    </WhyFrame>
  );
}

/**
 * Home's fold under a task: what the story above it left unsaid, why it is
 * due now, and the request the reader checks for themselves.
 */
export function TaskWhyFolded({
  item,
  factsOnly,
}: Readonly<{ item: WorklistItem; factsOnly: boolean }>) {
  const t = useT();
  const clock = useHappenedClock();
  const explanation = useTaskExplanation(item.id);
  const openerFor = useSourceOpener();
  const { rest } = storyParts(explanation.data?.sentences ?? [], factsOnly);
  // The deadline stands over the task's words, so its due reasons go.
  const reasons = whyReasons(
    item,
    Boolean(item.due_at),
    t,
    clock.locale,
    clock.zone,
  );
  const request = taskRequest(item, t, explanation.data?.sentences);
  return (
    <div className="worklist-why">
      {item.website_inquiry && (
        <WebsiteInquiryFacts facts={item.website_inquiry} />
      )}
      {rest.length > 0 && (
        <SentenceList
          kind={explanationKind(rest)}
          sentences={rest}
          onOpenRecord={openCitation}
          natures={false}
          onOpenEmail={(id) => openerFor({ id, kind: "email" })?.()}
        />
      )}
      <WhyNow reasons={reasons} level="h3" />
      {saysOpen(item) && request && <p>{request}</p>}
      <OurLastReply item={item} />
    </div>
  );
}

function RowWhy({
  item,
  answer,
  groundsShown,
  plain,
}: Readonly<{
  item: WorklistItem;
  answer: boolean;
  groundsShown: boolean;
  plain: boolean;
}>) {
  return (
    <WhyFrame plain={plain}>
      <RowReasons item={item} groundsShown={groundsShown} plain={plain}>
        {answer && <RowVerbs item={item} />}
      </RowReasons>
    </WhyFrame>
  );
}

/** Home's fold under a row whose verbs already stand on the pane. */
export function RowWhyFolded({ item }: Readonly<{ item: WorklistItem }>) {
  return <RowReasons item={item} groundsShown={false} plain={false} />;
}

function RowReasons({
  item,
  groundsShown,
  plain,
  children,
}: Readonly<{
  item: WorklistItem;
  groundsShown: boolean;
  plain: boolean;
  /** The row's own verbs, after the reasons. */
  children?: ReactNode;
}>) {
  const t = useT();
  const clock = useHappenedClock();
  const reader = { canAddContacts: useCanAddSuggestedContacts() };
  const { lines: happened, told } = happenedLines(item, t, clock, groundsShown);
  const reasons = whyReasons(
    item,
    told && Boolean(item.due_at) && DATED_SOURCES.has(item.source),
    t,
    clock.locale,
    clock.zone,
  );
  // A row asking whether our later mail kept its promise has no ask to say.
  const open = saysOpen(item);
  const deadline = consequenceLine(item, t);
  const detail = codedDetail(item, t);
  const todo = open ? todoLine(item, t, told, reader) : null;
  // Plain, the title is an h3 of its own, so each part sits a level under it.
  const subLevel = plain ? "h4" : "h3";
  // The legal deadline reads with the event it belongs to, and stands alone
  // when the row has none.
  const sectioned = happened.length > 0 || Boolean(detail);
  const facts = deadline && sectioned ? [...happened, deadline] : happened;
  return (
    <div className="worklist-why">
      {!sectioned && deadline && <p>{deadline}</p>}
      {sectioned && (
        <WhySection level={subLevel} heading={t("worklist.why.happened")}>
          <Happened lines={facts} />
          {detail &&
            (quotesMessage(item) ? (
              <figure className="worklist-why-quote">
                <figcaption className="t-caption">
                  {t("worklist.why.detail")}
                </figcaption>
                <blockquote>{detail}</blockquote>
              </figure>
            ) : (
              <p>{detail}</p>
            ))}
        </WhySection>
      )}
      {item.website_inquiry && (
        <WebsiteInquiryFacts facts={item.website_inquiry} />
      )}
      <WhyNow reasons={reasons} level={subLevel} />
      {todo && <p>{todo}</p>}
      <OurLastReply item={item} />
      {children}
    </div>
  );
}

function Happened({ lines }: Readonly<{ lines: readonly string[] }>) {
  if (lines.length === 0) return null;
  return (
    <ul className="worklist-why-happened">
      {lines.map((line) => (
        <li key={line}>{line}</li>
      ))}
    </ul>
  );
}

function WhySection({
  heading,
  level,
  children,
}: Readonly<{ heading: string; level: "h3" | "h4"; children: ReactNode }>) {
  return (
    <section className="worklist-why-section">
      <Eyebrow as={level} size="xsmall">
        {heading}
      </Eyebrow>
      {children}
    </section>
  );
}

// The reply a reader can open to judge for themselves a request Margince
// cannot check.
function OurLastReply({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const openerFor = useSourceOpener();
  const reply = item.request_check?.our_last_reply;
  if (!reply) return null;
  const label = t("worklist.ask.task_unchecked_reply", {
    date: formatActivityWhen(
      reply.occurred_at,
      reply.occurred_precision,
      locale,
      zone,
    ),
  });
  const open = openerFor({ id: reply.activity_id, kind: "email" });
  return (
    <p>
      {open ? (
        <Button variant="link" onClick={open}>
          {label}
        </Button>
      ) : (
        label
      )}
    </p>
  );
}

// The same controls the row draws, so a drawer over the row answers it in place.
// A decision is answered here, not behind a second drawer. The card takes the
// place of the Decide button.
export function RowVerbs({ item }: Readonly<{ item: WorklistItem }>) {
  const brief = useBriefAnswer(item);
  const placed = withFoldedBrief(rowAnswer(item, brief), item, brief);
  const decision = inlineDecision(item);
  const primary = decision ? undefined : placed.primary;
  if (!decision && !primary && !placed.equals && !placed.below) {
    return null;
  }
  return (
    <>
      {decision}
      {(primary || placed.equals) && (
        <div className="form-actions">
          {placed.equals}
          {primary}
        </div>
      )}
      {placed.below}
    </>
  );
}

// The rows whose told event is their due day or start, which their "overdue",
// "due today" or "starting soon" reason only restates.
const DATED_SOURCES = new Set<WorklistItem["source"]>([
  "task",
  "weekly_commitment",
  "meeting",
]);

// A reason with no words in this language is left out, not drawn blank.
// So is one that restates a date already told.
// The reasons read as one plain line; a numbered list of two-word fragments
// read as codes.
function WhyNow({
  reasons,
  level,
}: Readonly<{ reasons: readonly string[]; level: "h3" | "h4" }>) {
  const t = useT();
  const { locale } = useLocale();
  if (reasons.length === 0) return null;
  const line = listFormat(locale, { type: "unit" }).format(reasons);
  return (
    <WhySection level={level} heading={t("worklist.why.now")}>
      <p>{line}</p>
    </WhySection>
  );
}

function whyReasons(
  item: WorklistItem,
  dated: boolean,
  t: Translator,
  locale: Locale,
  zone: string,
): string[] {
  // A reason said twice is read once, and the text is then its own key.
  const said = factReasons(item)
    .filter((reason) => !(dated && saidByTheWhenLine(reason.kind)))
    .map((reason) => reasonText(reason, t, locale, zone, partyName(item)))
    .filter((text): text is string => text !== null);
  return [...new Set(said)];
}
