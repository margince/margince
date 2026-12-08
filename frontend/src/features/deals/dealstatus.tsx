import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import type { ReactNode } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Badge, Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import {
  FocusCard,
  FocusCardSkeleton,
  type FocusEvidence,
  type FocusMore,
  type FocusStep,
} from "../../design-system/focuscard";
import { Panel, PanelBody } from "../../design-system/panel";
import { activityDay } from "../../format/activitywhen";
import { formatDayMonth } from "../../format/format";
import { ACTIVITY_KIND_LABEL } from "../../design-system/timelineentry";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { unwrap } from "../../lib/problem";
import { setAsideSnooze, useSetAsideWords } from "../../lib/setasidewords";
import { useViewerZone } from "../../lib/viewerzone";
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
  useSetAside,
  WrittenBy,
} from "../records/record360";
import { moveWords } from "./deal360/dealfocusmap";
import type { DealStandingHead } from "./deal360/dealhowitstands";
import { dealVerdictTone, verdictSourceCount } from "./deal360/dealstanding";
import { ReminderDone, reminderToComplete } from "./dealmoveverb";
import { useDealSignals } from "./dealsignals";
import "./dealstatus.css";

// The deal page's reading, read before a call. The Focus card heads with the
// call the server reached and its first line of reasoning, with its receipts,
// then the one move the status card names, with the verb that performs it.
// The brief is drawn in the board's drawer only. It says what has happened and
// what the buyer wants, in prose with its sources, the rest behind a fold.
//
// The read writes nothing a user can see: the server caches the card per
// reader, and a changed deal is rewritten before the read answers. The click
// performs the move through the verb the card names, so nothing here
// re-implements a write or skips its gates.

type DealStatusCard = components["schemas"]["DealStatusCard"];
type DealStatusCardSection = components["schemas"]["DealStatusCardSection"];
type MoveBasis = components["schemas"]["DealNextBestActionEvidence"];
type DealRef = Readonly<{ id: string; name: string; stalled?: boolean }>;

// The verdict words the server may send. A word this build does not know
// renders as itself: a fifth arriving from a newer server is still a call the
// card must show.
const VERDICT_LABELS: Record<string, MessageKey> = {
  live: "deal360.verdict.live",
  drifting: "deal360.verdict.drifting",
  blocked: "deal360.verdict.blocked",
  cold: "deal360.verdict.cold",
};

// The card's read, shared. Deal360 draws the briefing from it and the email
// box takes `reply_to` out of the same entry, so the two cannot end up
// disagreeing about whether there is a message waiting for an answer — and the
// box costs no second request.
//
// `live` is false for an archived deal, whose status the server refuses.
export function useDealStatusCard(dealId: string, live: boolean) {
  const t = useT();
  return useQuery({
    queryKey: ["deal-status", dealId],
    enabled: live,
    queryFn: async () => {
      return unwrap(
        await api.GET("/deals/{id}/status", {
          params: { path: { id: dealId }, query: { facts_only: true } },
        }),
        t,
      );
    },
  });
}

/** The deal card's move as the Focus card takes it: the step with its verbs,
 *  a statement in place of a verb this reader may not take, the records the
 *  step cites, and what it rests on. */
export type DealMoveFocus = Readonly<{
  step?: FocusStep;
  statement?: string;
  about: readonly (string | null | undefined)[];
  evidence?: FocusEvidence;
}>;

/**
 * The deal's reading as a Focus card: its call and the move the card names.
 * The record page holds the card's place with its skeleton while the read is
 * pending, so no call shows before the real one; an unreadable read says so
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
  const move = useDealMoveFocus(deal.id, card, viewOnly, onOpenEmail);
  // `story` is required on the wire, so a loaded card without one is not the
  // shape the contract promises; saying so beats a verdict nobody reached.
  const head = card
    ? cardHead(card, deal, t, onOpenEmail)
    : unreadHead(
        deal,
        t,
        status.isSuccess ? t("deal360.unreadable") : undefined,
      );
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

/** The head of the Focus card when no card is on hand: the archived deal, a
 *  read in flight or one that failed. Nothing model-written is claimed. */
export function unreadHead(
  deal: Pick<DealRef, "stalled">,
  t: Translator,
  sentence?: string,
): DealStandingHead {
  return {
    verdict: deal.stalled
      ? { word: t("deal.stalledBadge"), tone: "warning", sentence }
      : { word: t("standing.notAssessed"), tone: "neutral", sentence },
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
    // The indigo pill claims a model wrote the call; the structured fallback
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
  return (
    // What has happened and where that leaves things, in prose with its
    // sources. The blocker, the buyer and the rest of the reasoning sit behind
    // a fold, every word still cited.
    <Panel
      title={t("deal360.brief")}
      // A machine's reading in every state it can be in, so the tint rides
      // the panel. Which writer answered is sourcing, and sits in the foot
      // beside the verb that has it written again.
      tone="ai"
      titleAction={<Badge tone="ai">{t("co.assistant.aiTag")}</Badge>}
      footer={
        <div className="deal360-foot">
          <WrittenBy by={card.generated_by} />
          <Button variant="aiQuiet" pending={rewriting} onClick={onRewrite}>
            <RefreshCw aria-hidden />
            {t("deal360.rewrite")}
          </Button>
        </div>
      }
    >
      <SignalStrip signals={coverage.signals} />
      <Section
        section={card.story}
        onOpenRecord={openCitation}
        onOpenEmail={onOpenEmail}
        lead
      />
      {folded ? (
        <details className="deal360-fold">
          <summary>{t("deal360.readFull")}</summary>
          <Section
            heading={t("deal360.blocker")}
            section={card.blocker}
            onOpenRecord={openCitation}
            onOpenEmail={onOpenEmail}
            tone="warning"
          />
          <Section
            heading={t("deal360.buyer")}
            section={card.buyer}
            onOpenRecord={openCitation}
            onOpenEmail={onOpenEmail}
          />
          {/* Its first line is already the verdict's sentence. */}
          <Section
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
}>) {
  if (!hasSentences(section)) {
    return null;
  }
  return (
    <PanelBody>
      {heading ? (
        <p className={tone === "warning" ? "deal360-warning" : undefined}>
          {heading}
        </p>
      ) : null}
      <SentenceList
        sentences={section.sentences}
        onOpenRecord={onOpenRecord}
        onOpenEmail={onOpenEmail}
        leadWithJudgement={lead}
      />
    </PanelBody>
  );
}

// verdictLabel names a standing for a reader. A word this build does not know
// renders as itself rather than vanishing: the reader has learned four, and a
// fifth arriving from a newer server is still a call the card must show.
function verdictLabel(
  standing: string,
  t: (key: MessageKey) => string,
): string {
  const key = Object.hasOwn(VERDICT_LABELS, standing)
    ? VERDICT_LABELS[standing]
    : undefined;
  return key ? t(key) : standing;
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
  const words = moveWords(move.reason);
  return {
    step: {
      key: move.fingerprint ?? "deal-move",
      // The deal's ladder already weighs its requests, so its move keeps
      // the slot over what just came in.
      kind: "urgent",
      title: words.title,
      sub: words.why,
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

// The cited row in its own words: a message's channel, its far side, its date
// and its text. The rule's `text` is the server's sentence about the row, not
// the row's words, so it is never the quote.
function basisWords(
  basis: MoveBasis,
  {
    t,
    locale,
    zone,
  }: Readonly<{ t: Translator; locale: Locale; zone: string }>,
): Pick<FocusEvidence, "head" | "quote"> {
  const mail = basis.email_summary;
  const day = basis.occurred_at
    ? activityDay(
        basis.occurred_at,
        basis.occurred_precision,
        locale,
        zone,
        formatDayMonth,
      )
    : undefined;
  const who = mail?.counterparty?.trim();
  const side =
    who && mail?.direction === "outbound"
      ? t("timeline.sentTo", { who })
      : who && mail?.direction === "inbound"
        ? t("timeline.receivedFrom", { who })
        : who;
  return {
    head: [mail && t(labelFor(ACTIVITY_KIND_LABEL, "email")), side, day]
      .filter(Boolean)
      .join(" · "),
    quote: mail?.preview?.trim() || mail?.subject?.trim() || undefined,
  };
}

/** The verb the deal's step draws, none when the move has no control. One
 *  that only opens something is kept for a reader who may change nothing. */
function dealMoveVerbs(
  dealId: string,
  card: DealStatusCard,
  move: NonNullable<DealStatusCard["next"]>,
): Pick<FocusStep, "open" | "action"> {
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

// The deal card's "Not now": set aside for this reader until the card names a
// different move, with the Undo every record page's move carries.
function useDealMoveSetAside(dealId: string) {
  const t = useT();
  const client = useQueryClient();
  return useSetAside<string>({
    setAside: async (fingerprint) => {
      unwrap(
        await api.POST("/deals/{id}/move/dismiss", {
          params: { path: { id: dealId } },
          body: { fingerprint },
        }),
        t,
      );
    },
    restore: async (fingerprint) => {
      unwrap(
        await api.DELETE("/deals/{id}/move/dismiss", {
          params: { path: { id: dealId }, query: { fingerprint } },
        }),
        t,
      );
    },
    refresh: () =>
      client.invalidateQueries({ queryKey: ["deal-status", dealId] }),
    idOf: (fingerprint) => fingerprint,
  });
}
