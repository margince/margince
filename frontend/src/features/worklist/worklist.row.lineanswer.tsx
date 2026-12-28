// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Which of a lane's answers stands on the one-line row, and which are lines of
// its menu. The details drawers draw every answer of `rowAnswer` at once.

import { MeetingOutcome } from "../../components/meetingoutcome";
import { OverflowMenu } from "../../design-system/atoms";
import { useT } from "../../i18n";
import {
  guardedReply,
  useChannelReply,
  useHostedCompose,
} from "../../lib/channelreply";
import {
  BriefAct,
  type BriefAnswer,
  BriefSetAsides,
  useBriefAnswer,
  withFoldedBrief,
} from "./worklist.briefverbs";
import { answersChat, BusinessReplyVerb } from "./worklist.businessreply";
import { ContactCaseMembers, ContactCaseVerb } from "./worklist.contactcase";
import {
  DomainQuestionChoose,
  DomainQuestionConfirm,
  useLinksDomain,
} from "./worklist.domainquestion";
import { PlanDone, PlanOpen, useSettlesPlan } from "./worklist.plan";
import { type WorklistItem, worklistKey } from "./worklist.queries";
import { MeetingReadyVerb } from "./worklist.ready";
import {
  repliedMessage,
  replyIsTheMove,
  taskConversation,
} from "./worklist.reply";
import { type RowPlacement, rowAnswer } from "./worklist.row.answer";
import { moveState } from "./worklist.row.move";

/** The row's own answer first, the rest for its menu. */
export type LineAnswer = Pick<
  RowPlacement,
  "primary" | "equals" | "below" | "menu"
> &
  Readonly<{
    /** A draft the server refuses this reader now, shown with its reason. */
    refused?: RowPlacement["primary"];
  }>;

type Reader = Readonly<{
  brief: BriefAnswer;
  /** The prepared step, or a page the row leads to, already stands on the line. */
  led: boolean;
  replies: boolean;
  composes: boolean;
  linksDomain: boolean;
  settlesPlan: boolean;
}>;

/** A row's answers, for the reader who is looking at it. */
export function useLineAnswer(
  item: WorklistItem,
  opensEmail: boolean,
): LineAnswer {
  const brief = useBriefAnswer(item);
  const reader: Reader = {
    brief,
    led:
      moveState(item, opensEmail) === "ready" ||
      (item.source === "brief_item" && item.subject !== undefined),
    replies: useChannelReply() !== null,
    composes: useHostedCompose() !== null,
    linksDomain: useLinksDomain(),
    settlesPlan: useSettlesPlan(item),
  };
  return withFoldedBrief(laneAnswer(item, reader), item, brief);
}

// Why a manager is asked for stands on the row's second line, not at its button.
function bareMove(item: WorklistItem): WorklistItem {
  if (!item.move?.reason) return item;
  return { ...item, move: { ...item.move, reason: undefined } };
}

function laneAnswer(item: WorklistItem, reader: Reader): LineAnswer {
  const answer = rowAnswer(bareMove(item), reader.brief);
  if (reader.replies && answersChat(item))
    return {
      primary: <BusinessReplyVerb item={item} />,
      equals: answer.primary,
      menu: answer.menu,
    };
  return answer.drafts
    ? draftAnswer(item, answer, reader)
    : placedAnswer(item, answer, reader);
}

// The sources whose answers are more than one control, or not for the line.
function placedAnswer(
  item: WorklistItem,
  answer: RowPlacement,
  reader: Reader,
): LineAnswer {
  switch (item.source) {
    case "contact_case":
      return answer.below
        ? {
            primary: <ContactCaseVerb item={item} />,
            below: <ContactCaseMembers item={item} />,
          }
        : answer;
    case "meeting_outcome":
      return answer.equals ? { primary: <OutcomeMenu item={item} /> } : answer;
    case "domain_question":
      return answer.equals ? domainAnswer(item, answer, reader) : answer;
    // Each suggested address has its own button, so they stand under the row.
    case "recipient_suggestion":
      return { below: answer.equals };
    case "meeting":
      return reader.led || !answer.equals
        ? answer
        : { primary: <MeetingReadyVerb item={item} /> };
    case "relationship_decay":
      return nudgeAnswer(answer, reader);
    case "brief_item":
      return briefAnswer(item, answer, reader);
    case "weekly_commitment":
      return answer.primary ? planAnswer(item, reader) : answer;
    default:
      return answer;
  }
}

// Where a step to reach the contact leads, setting them aside waits in the menu.
function nudgeAnswer(answer: RowPlacement, { led }: Reader): LineAnswer {
  if (!led || !answer.primary) return answer;
  return {
    equals: (
      <>
        {answer.primary}
        {answer.equals}
      </>
    ),
  };
}

function planAnswer(item: WorklistItem, { settlesPlan }: Reader): LineAnswer {
  const plan = <PlanOpen item={item} />;
  return settlesPlan
    ? { primary: <PlanDone item={item} />, equals: plan }
    : { primary: plan };
}

function domainAnswer(
  item: WorklistItem,
  { menu }: RowPlacement,
  { linksDomain }: Reader,
): LineAnswer {
  if (!linksDomain) return { menu };
  const choose = <DomainQuestionChoose item={item} />;
  return item.domain_context?.suggested_company
    ? {
        primary: <DomainQuestionConfirm item={item} />,
        equals: choose,
        menu,
      }
    : { primary: choose, menu };
}

function briefAnswer(
  item: WorklistItem,
  answer: RowPlacement,
  { brief, led }: Reader,
): LineAnswer {
  if (led || answer.primary || !answer.equals || !brief.offered("act")) {
    return answer;
  }
  return {
    primary: <BriefAct item={item} brief={brief} />,
    equals: <BriefSetAsides item={item} brief={brief} />,
  };
}

// A draft leads only while this reader can write it. Else Done does, and a
// refused draft stays in the menu, where its reason reads as a line.
function draftAnswer(
  item: WorklistItem,
  { primary, equals, menu }: RowPlacement,
  reader: Reader,
): LineAnswer {
  const state = draftState(item, reader);
  // An invitation is answered yes, no or maybe, which takes more than one button.
  if (state === "ready" && item.email_summary?.calendar_invitation)
    return { primary: equals, below: primary, menu };
  if (state === "ready") return { primary, equals, menu };
  return {
    primary: equals,
    menu,
    refused: state === "refused" ? primary : undefined,
  };
}

type DraftState = "ready" | "refused" | undefined;

function draftState(
  item: WorklistItem,
  { replies, composes }: Reader,
): DraftState {
  if (item.source === "meeting_follow_up") {
    const known = item.contact ?? item.recipients?.[0];
    return composes && known ? "ready" : undefined;
  }
  if (!replies) return undefined;
  return taskConversation(item)
    ? conversationState(item.move)
    : messageState(item);
}

function conversationState(move: WorklistItem["move"]): DraftState {
  const writes = move?.intent === "reply" || move?.intent === "follow_up";
  return writes && guardedReply(move) && !move.blocked_reason
    ? "ready"
    : "refused";
}

function messageState(item: WorklistItem): DraftState {
  if (!repliedMessage(item)) return undefined;
  const prepared = replyIsTheMove(item);
  if (item.move?.task_id && !(prepared && guardedReply(item.move)))
    return undefined;
  return prepared && item.move?.blocked_reason ? "refused" : "ready";
}

// Four answers of equal weight, so the row asks its question and names none of
// them as the expected one.
function OutcomeMenu({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const asks = t("worklist.verb.meetingHowDidItGo");
  return (
    <OverflowMenu
      glyphs="action"
      face="button"
      text={asks}
      label={item.title ? `${asks} ${item.title}` : asks}
    >
      <MeetingOutcome
        inMenu
        id={item.id}
        version={item.version}
        title={item.title}
        invalidateKeys={[worklistKey]}
      />
    </OverflowMenu>
  );
}
