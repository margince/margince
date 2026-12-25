import { useMutation, useQueryClient } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import type { ReactNode } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ReviewConversation } from "../../components/tasknextsteps.review";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import {
  FocusCard,
  FocusCardSkeleton,
  type FocusEvidence,
  type FocusMore,
  type FocusStep,
} from "../../design-system/focuscard";
import { Panel, PanelBody } from "../../design-system/panel";
import { VoiceBlock } from "../../design-system/voiceblock";
import { useNow } from "../../format/now";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import { useCompanyZone } from "../../lib/companyzone";
import { unwrap } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { setAsideSnooze, useSetAsideWords } from "../../lib/setasidewords";
import { TASK_PARAM } from "../../lib/taskreminders";
import { useViewerZone } from "../../lib/viewerzone";
import { writtenByRule } from "../../lib/writtenby";
import {
  hasMoveControl,
  MoveButton,
  moveOnlyOpens,
} from "../records/movebutton";
import {
  Citations,
  openCitation,
  SentenceList,
  SignalStrip,
  WrittenBy,
} from "../records/record360";
import type { DealStandingHead } from "./deal360/dealhowitstands";
import { moveWords } from "./deal360/dealmovestep";
import { dealVerdictTone, verdictSourceCount } from "./deal360/dealstanding";
import { ReminderDone, reminderToComplete } from "./dealmoveverb";
import { useDealSignals } from "./dealsignals";
import { homeRowHead, homeRowMove } from "./dealstatus.homerow";
import { useDealMoveSetAside, useDealStatusCard } from "./dealstatus.queries";
import { basisWords, verdictLabel } from "./dealstatus.words";
import "./dealstatus.css";

// The deal page's reading, read before a call. The Focus card heads with the
// server's call and its first line of reasoning. Then comes the one move the
// card names, with the verb that performs it. The brief is drawn in the
// board's drawer only. The move runs through that verb, so nothing here
// writes on its own or skips a gate.

type DealStatusCard = components["schemas"]["DealStatusCard"];
type DealStatusCardSection = components["schemas"]["DealStatusCardSection"];
type DealRef = Readonly<{ id: string; name: string; stalled?: boolean }>;

/** The deal card's move as the Focus card takes it: the step with its verbs,
 *  a statement in place of a verb this reader may not take, the records the
 *  step cites, and what it rests on. */
export type DealMoveFocus = Readonly<{
  step?: FocusStep;
  // The task the step is, by the row that says who worded its title.
  taskId?: string;
  statement?: string;
  about: readonly (string | null | undefined)[];
  evidence?: FocusEvidence;
}>;

/**
 * The deal's reading as a Focus card: its call and the move the card names.
 * The page holds the card's place with its skeleton while the read is
 * pending, so no call shows before the real one. An unreadable read says so
 * in the card's own words.
 */
export function DealStatusCardPanel({
  deal,
  renderFocus,
  onOpenEmail,
  more,
  viewOnly = false,
}: Readonly<{
  deal: DealRef;
  // The card drawn by the page that holds the ladder's write path and the
  // deal's own reads. Absent, the call and the move alone, as the board's
  // drawer draws them, with the written brief under them.
  renderFocus?: (head: DealStandingHead, move: DealMoveFocus) => ReactNode;
  // Opens a cited message in the deal page's own email drawer.
  onOpenEmail?: (activityId: string) => void;
  // The other open tasks, beside the step's verbs.
  more?: FocusMore;
  // Whether this reader may not change the deal: its set-aside then says it
  // hides the move for them alone.
  viewOnly?: boolean;
}>) {
  const t = useT();
  const queryClient = useQueryClient();
  const status = useDealStatusCard(deal.id, true);
  const rewrite = useMutation({
    mutationKey: ["deal-status-refresh", deal.id],
    mutationFn: async () => {
      return unwrap(
        await api.GET("/deals/{id}/status", {
          params: { path: { id: deal.id }, query: { refresh: true } },
        }),
        t,
      );
    },
    onSuccess: (data) =>
      queryClient.setQueryData(["deal-status", deal.id], data),
  });
  const card = status.data?.story ? status.data : undefined;
  const cardMove = useDealMoveFocus(deal.id, card, viewOnly, onOpenEmail);
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const plural = usePlural();
  const companyZone = useCompanyZone();
  const rowWords = { t, plural, locale, zone, companyZone, now };
  // `story` is required on the wire, so a loaded card without one is not the
  // shape the contract promises; saying so beats a verdict nobody reached.
  const read = card
    ? cardHead(card, deal, t, onOpenEmail)
    : unreadHead(
        deal,
        t,
        status.isSuccess ? t("deal360.unreadable") : undefined,
      );
  // Home's row for this deal, in place of the card's own verdict line.
  const head = card?.home_row
    ? homeRowHead(card.home_row, read, rowWords)
    : read;
  // With Home's row the page holds one recommendation: its step is the row's
  // action, and the card's own move is not read.
  const move: DealMoveFocus & Readonly<{ failure?: Error | null }> =
    card?.home_row
      ? {
          ...homeRowMove(card.home_row, rowWords, openTaskOnHome),
          failure: cardMove.failure,
        }
      : cardMove;
  const focus = status.isPending ? (
    <FocusCardSkeleton />
  ) : (
    renderFocus?.(head, move)
  );
  return (
    <>
      {renderFocus ? (
        focus
      ) : (
        <CallAndMove head={head} move={move} more={more} />
      )}
      {move.failure && <ErrorLine error={move.failure} />}
      {status.isError && <ErrorLine error={status.error} />}
      {/* The record page says what the brief says through its Focus card and
          its cards; the board's drawer has neither, so only it reads the
          brief. */}
      {card && !renderFocus ? (
        <Briefing
          dealId={deal.id}
          card={card}
          onOpenEmail={onOpenEmail}
          onRewrite={() => rewrite.mutate()}
          rewriting={rewrite.isPending}
        />
      ) : null}
    </>
  );
}

// The call and the move without the deal page's signals and Details. A read
// with no instant of its own has no call to show, so it draws nothing.
function CallAndMove({
  head,
  move,
  more,
}: Readonly<{
  head: DealStandingHead;
  move: DealMoveFocus;
  more?: FocusMore;
}>) {
  if (!head.readAt) {
    return null;
  }
  return (
    <FocusCard
      status={{
        word: head.verdict.word,
        tone: head.verdict.tone,
        driver: head.verdict.sentence,
        typed: head.verdict.typed,
      }}
      modelSources={
        head.sources.by === "model" ? head.sources.count : undefined
      }
      receipts={head.receipts}
      receiptIds={head.receiptIds}
      steps={move.step ? [move.step] : []}
      statement={move.statement}
      evidence={move.evidence}
      more={more}
    />
  );
}

export function openTaskOnHome(taskId: string): void {
  navigate({ screen: "home" }, new Map([[TASK_PARAM, taskId]]));
}

/** The head of the Focus card when no card is on hand: the archived deal, a
 *  read in flight or one that failed. Nothing model-written is claimed. */
export function unreadHead(
  deal: Pick<DealRef, "stalled">,
  t: Translator,
  sentence?: string,
): DealStandingHead {
  return {
    verdict: {
      ...(deal.stalled
        ? { word: t("deal.stalledBadge"), tone: "warning" }
        : { word: t("standing.notAssessed"), tone: "neutral" }),
      sentence,
      // A read that did not load is a fault, not Margince's word.
      typed: Boolean(sentence),
    },
    sources: { by: "records" },
  };
}

function cardHead(
  card: DealStatusCard,
  deal: Pick<DealRef, "stalled">,
  t: Translator,
  onOpenEmail?: (activityId: string) => void,
): DealStandingHead {
  if (!card.verdict) {
    return { ...unreadHead(deal, t), readAt: card.generated_at };
  }
  // The records' own "live" call rests on the last activity, which the
  // Momentum row already dates, so the card says the newest word instead.
  const restatesMomentum =
    card.generated_by !== "model" && card.verdict.standing === "live";
  const [lead] = restatesMomentum ? [] : card.verdict.because.sentences;
  return {
    verdict: {
      word: verdictLabel(card.verdict.standing, t),
      tone: dealVerdictTone(card.verdict.standing),
      sentence: lead?.text,
    },
    // The lead line keeps its receipts: it is the sentence a reader is most
    // likely to challenge.
    receipts: lead ? (
      <Citations
        evidence={lead.evidence}
        onOpenRecord={openCitation}
        onOpenEmail={onOpenEmail}
      />
    ) : undefined,
    receiptIds: lead?.evidence.map((cited) => cited.entity_id),
    standing: card.verdict.standing,
    // The violet pill claims a model wrote the call; the structured fallback
    // wrote this one when it did not.
    sources:
      card.generated_by === "model"
        ? { by: "model", count: verdictSourceCount(card) }
        : { by: "records" },
    readAt: card.generated_at,
  };
}

function Briefing({
  dealId,
  card,
  onOpenEmail,
  onRewrite,
  rewriting,
}: Readonly<{
  dealId: string;
  card: DealStatusCard;
  // Opens a cited message in the deal page's email drawer; see `Citations`.
  onOpenEmail?: (activityId: string) => void;
  onRewrite: () => void;
  rewriting: boolean;
}>) {
  const t = useT();
  // The findings ride the coverage card's own query, so this costs no second
  // request and the two cannot disagree about what is wrong with the deal.
  const coverage = useDealSignals(dealId);
  const because = card.verdict?.because.sentences ?? [];
  const rest = because.length > 1 ? { sentences: because.slice(1) } : undefined;
  const folded = [card.blocker, card.buyer, rest].some(hasSentences);
  const ruled = writtenByRule(card.generated_by);
  // The first section's chip says it for the panel.
  const chipped = hasSentences(card.story);
  const folds = { quiet: ruled || chipped, natures: ruled };
  return (
    // What has happened and where that leaves things, in prose with its
    // sources. The blocker, the buyer and the rest of the reasoning sit behind
    // a fold, every word still cited.
    <Panel
      title={t("deal360.brief")}
      // Violet means a model wrote it. A rule is named in the foot instead,
      // beside the verb that asks for a new writing.
      tone={ruled ? undefined : "ai"}
      footer={
        <div className="deal360-foot">
          {/* The model's own text opens with a bubble that says so. */}
          <span>{ruled && <WrittenBy by={card.generated_by} />}</span>
          <Button variant="aiQuiet" pending={rewriting} onClick={onRewrite}>
            <RefreshCw aria-hidden />
            {t("deal360.rewrite")}
          </Button>
        </div>
      }
    >
      <SignalStrip signals={coverage.signals} />
      <Section
        quiet={ruled}
        natures={ruled}
        section={card.story}
        onOpenRecord={openCitation}
        onOpenEmail={onOpenEmail}
        lead
      />
      {folded ? (
        <details className="deal360-fold">
          <summary>{t("deal360.readFull")}</summary>
          <Section
            {...folds}
            heading={t("deal360.blocker")}
            section={card.blocker}
            onOpenRecord={openCitation}
            onOpenEmail={onOpenEmail}
            tone="warning"
          />
          <Section
            {...folds}
            heading={t("deal360.buyer")}
            section={card.buyer}
            onOpenRecord={openCitation}
            onOpenEmail={onOpenEmail}
          />
          {/* Its first line is already the verdict's sentence. */}
          <Section
            {...folds}
            section={rest}
            onOpenRecord={openCitation}
            onOpenEmail={onOpenEmail}
          />
        </details>
      ) : null}
    </Panel>
  );
}

function hasSentences(
  section: DealStatusCardSection | undefined,
): section is DealStatusCardSection {
  return section !== undefined && section.sentences.length > 0;
}

// Section renders one headed block, and renders NOTHING when the server sent
// none. An absent section means the records did not support saying anything —
// an empty "what is holding this up" would read as "nothing is".
function Section({
  heading,
  section,
  onOpenRecord,
  onOpenEmail,
  tone,
  lead,
  quiet,
  natures,
}: Readonly<{
  heading?: string;
  section: DealStatusCardSection | undefined;
  onOpenRecord: (entityType: string, entityId: string) => void;
  // Opens a cited message; see `Citations`.
  onOpenEmail?: (activityId: string) => void;
  tone?: "warning";
  // The brief's opening block leads with its judgement, the way every other
  // written reading on a record does.
  lead?: boolean;
  // A rule put the sentences together, or the panel already has its one chip.
  quiet: boolean;
  natures: boolean;
}>) {
  if (!hasSentences(section)) {
    return null;
  }
  return (
    <PanelBody>
      <VoiceBlock
        label={
          heading && (
            <p className={tone === "warning" ? "deal360-warning" : undefined}>
              {heading}
            </p>
          )
        }
      >
        <SentenceList
          kind="summary"
          quiet={quiet}
          natures={natures}
          sentences={section.sentences}
          onOpenRecord={onOpenRecord}
          onOpenEmail={onOpenEmail}
          leadWithJudgement={lead}
        />
      </VoiceBlock>
    </PanelBody>
  );
}

// The move the briefing names, as the Focus card's step. The reason is the
// ask, the first line of evidence is what it rests on, and the verb performs
// it. A move with no verb of its own can still be set aside. A move this
// reader may not take is a statement of why, never a refused verb.
function useDealMoveFocus(
  dealId: string,
  card: DealStatusCard | undefined,
  viewOnly: boolean,
  onOpenEmail?: (activityId: string) => void,
): DealMoveFocus & Readonly<{ failure?: Error | null }> {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const notNow = useDealMoveSetAside(dealId);
  const setAside = useSetAsideWords(viewOnly);
  const move = card?.next;
  if (!card || !move) {
    return { about: [], failure: notNow.failure };
  }
  // Only the message the buyer is owed an answer to opens in the email
  // drawer. A task or a meeting the move cites is not a message.
  const reviewSource =
    move.basis?.kind === "request_review" && move.basis.scope === "deal"
      ? move.basis.source_activity_id
      : undefined;
  const source =
    reviewSource ?? card.reply_to ?? card.our_reply?.request_activity_id;
  const message = move.evidence.some(
    (row) => row.activity_id && row.activity_id === source,
  )
    ? source
    : undefined;
  const snooze = move.fingerprint ? notNow.deferOf(move.fingerprint) : null;
  const [basis] = move.evidence;
  return {
    step: {
      key: move.fingerprint ?? "deal-move",
      // The deal's ladder already weighs its requests, so its move keeps
      // the slot over what just came in.
      kind: "urgent",
      ...moveWords(move.reason, move.recommendation?.rule, move.reason_by),
      ...(move.blocked_reason ? {} : dealMoveVerbs(dealId, card, move)),
      snooze: setAsideSnooze(snooze, setAside),
    },
    statement: move.blocked_reason,
    about: [source, ...move.evidence.map((row) => row.activity_id)],
    evidence: basis && {
      ...basisWords(basis, { t, locale, zone }),
      activityId: basis.activity_id ?? undefined,
      onOpen: message && onOpenEmail ? () => onOpenEmail(message) : undefined,
      openLabel: t("deal.standing.next.openMessage"),
    },
    failure: notNow.failure,
  };
}

/** The verb the deal's step draws, none when the move has no control. One
 *  that only opens something is kept for a reader who may change nothing. */
function dealMoveVerbs(
  dealId: string,
  card: DealStatusCard,
  move: NonNullable<DealStatusCard["next"]>,
): Pick<FocusStep, "open" | "action"> {
  if (move.follow_up_move)
    return {
      action: (
        <ReviewConversation
          dealId={dealId}
          move={move.follow_up_move}
          onOpenTask={openTaskOnHome}
          subject={move.task_subject}
        />
      ),
    };
  const reminder = reminderToComplete(card, move);
  if (reminder) {
    return {
      action: (
        <ReminderDone
          dealId={dealId}
          reminder={reminder}
          fallback={<MoveButton dealId={dealId} move={move} />}
        />
      ),
    };
  }
  if (!hasMoveControl(move)) {
    return {};
  }
  const verb = <MoveButton dealId={dealId} move={move} />;
  return moveOnlyOpens(move) ? { open: verb } : { action: verb };
}
